package subscription

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

type ChromeFactory struct {
	ExecPath string
}

func NewChromeFactory(execPath string) *ChromeFactory {
	return &ChromeFactory{ExecPath: strings.TrimSpace(execPath)}
}

func (f *ChromeFactory) New(parent context.Context, proxy string) (BrowserFlow, error) {
	execPath, err := findChrome(f.ExecPath)
	if err != nil {
		return nil, err
	}
	profile, err := os.MkdirTemp("", "heygenstudio-subscription-")
	if err != nil {
		return nil, fmt.Errorf("create Chrome profile: %w", err)
	}
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts,
		chromedp.ExecPath(execPath),
		chromedp.UserDataDir(profile),
		chromedp.Flag("headless", false),
		chromedp.Flag("hide-scrollbars", false),
		chromedp.Flag("mute-audio", true),
		chromedp.Flag("no-first-run", true),
		chromedp.Flag("no-default-browser-check", true),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.WindowSize(1280, 900),
	)
	if strings.TrimSpace(proxy) != "" {
		opts = append(opts, chromedp.ProxyServer(strings.TrimSpace(proxy)))
	}
	allocatorContext, allocatorCancel := chromedp.NewExecAllocator(parent, opts...)
	ctx, cancel := chromedp.NewContext(allocatorContext)
	flow := &chromeFlow{
		ctx: ctx, cancel: cancel, allocatorCancel: allocatorCancel, profile: profile,
	}
	chromedp.ListenTarget(ctx, flow.listen)
	if err := chromedp.Run(ctx,
		network.Enable(),
		page.Enable(),
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, err := page.AddScriptToEvaluateOnNewDocument(magicSessionBridgeScript()).Do(ctx)
			return err
		}),
		chromedp.Navigate("about:blank"),
	); err != nil {
		_ = flow.Close()
		return nil, fmt.Errorf("start Chrome: %w", err)
	}
	return flow, nil
}

type chromeFlow struct {
	ctx             context.Context
	cancel          context.CancelFunc
	allocatorCancel context.CancelFunc
	profile         string

	mu                  sync.RWMutex
	accessToken         string
	captureToken        bool
	trustedRequests     map[network.RequestID]struct{}
	pendingExtraInfo    map[network.RequestID]network.Headers
	magicVerifyID       network.RequestID
	magicVerifyStatus   int64
	magicVerifyHeaders  []string
	magicVerifyBodyKeys []string
	passwordLoginID     network.RequestID
	passwordLoginStatus int64
	paymentSucceeded    bool
	paymentCanceled     bool
	closed              bool
}

func (f *chromeFlow) listen(event any) {
	switch event := event.(type) {
	case *network.EventRequestWillBeSent:
		f.observeRequest(event)
	case *network.EventRequestWillBeSentExtraInfo:
		f.observeExtraInfo(event)
	case *network.EventResponseReceived:
		f.observeResponse(event)
	case *network.EventLoadingFinished:
		f.observeLoadingFinished(event)
	case *page.EventFrameNavigated:
		if event.Frame.ParentID != "" {
			return
		}
		location, err := url.Parse(event.Frame.URL)
		if err != nil || !strings.EqualFold(location.Hostname(), "app.heygen.com") || location.Path != "/callback" {
			return
		}
		query := location.Query()
		if query.Get("callback") != "subscription" {
			return
		}
		f.mu.Lock()
		if strings.EqualFold(query.Get("canceled"), "true") {
			f.paymentCanceled = true
		} else {
			f.paymentSucceeded = true
		}
		f.mu.Unlock()
	}
}

func (f *chromeFlow) observeRequest(event *network.EventRequestWillBeSent) {
	if event.Request == nil {
		return
	}
	location, err := url.Parse(event.Request.URL)
	trusted := err == nil && strings.EqualFold(location.Hostname(), "api2.heygen.com")

	f.mu.Lock()
	if !f.captureToken {
		f.mu.Unlock()
		return
	}
	if !trusted {
		delete(f.pendingExtraInfo, event.RequestID)
		delete(f.trustedRequests, event.RequestID)
		f.mu.Unlock()
		return
	}
	if f.trustedRequests == nil {
		f.trustedRequests = make(map[network.RequestID]struct{})
	}
	f.trustedRequests[event.RequestID] = struct{}{}
	if isMagicVerifyURL(event.Request.URL) {
		f.magicVerifyID = event.RequestID
		f.magicVerifyStatus = 0
		f.magicVerifyHeaders = nil
		f.magicVerifyBodyKeys = nil
	}
	if isPasswordLoginURL(event.Request.URL) {
		f.passwordLoginID = event.RequestID
		f.passwordLoginStatus = 0
	}
	extraHeaders := f.pendingExtraInfo[event.RequestID]
	delete(f.pendingExtraInfo, event.RequestID)
	f.mu.Unlock()

	f.captureBearer(event.Request.Headers)
	f.captureBearer(extraHeaders)
}

func (f *chromeFlow) observeExtraInfo(event *network.EventRequestWillBeSentExtraInfo) {
	f.mu.Lock()
	if !f.captureToken {
		f.mu.Unlock()
		return
	}
	_, trusted := f.trustedRequests[event.RequestID]
	if !trusted {
		if f.pendingExtraInfo == nil {
			f.pendingExtraInfo = make(map[network.RequestID]network.Headers)
		}
		f.pendingExtraInfo[event.RequestID] = event.Headers
	}
	f.mu.Unlock()
	if trusted {
		f.captureBearer(event.Headers)
	}
}

func (f *chromeFlow) observeResponse(event *network.EventResponseReceived) {
	if event.Response == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.magicVerifyID != event.RequestID {
		if f.passwordLoginID == event.RequestID {
			f.passwordLoginStatus = event.Response.Status
		}
		return
	}
	f.magicVerifyStatus = event.Response.Status
	f.magicVerifyHeaders = f.magicVerifyHeaders[:0]
	for key := range event.Response.Headers {
		f.magicVerifyHeaders = append(f.magicVerifyHeaders, strings.ToLower(key))
	}
}

func (f *chromeFlow) observeLoadingFinished(event *network.EventLoadingFinished) {
	f.mu.RLock()
	match := f.magicVerifyID == event.RequestID
	f.mu.RUnlock()
	if !match {
		return
	}
	go f.captureMagicVerifyBody(event.RequestID)
}

func (f *chromeFlow) captureMagicVerifyBody(requestID network.RequestID) {
	body, err := network.GetResponseBody(requestID).Do(f.ctx)
	if err != nil {
		return
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(body, &envelope) != nil {
		return
	}
	keys := make([]string, 0, len(envelope))
	for key := range envelope {
		keys = append(keys, key)
	}
	if data, ok := envelope["data"]; ok {
		var fields map[string]json.RawMessage
		if json.Unmarshal(data, &fields) == nil {
			for key := range fields {
				keys = append(keys, "data."+key)
			}
		}
	}
	f.mu.Lock()
	if f.magicVerifyID == requestID {
		f.magicVerifyBodyKeys = keys
	}
	f.mu.Unlock()
}

func (f *chromeFlow) captureBearer(headers network.Headers) {
	for key, value := range headers {
		if !strings.EqualFold(key, "authorization") {
			continue
		}
		auth := strings.TrimSpace(fmt.Sprint(value))
		if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			continue
		}
		token := strings.TrimSpace(auth[len("Bearer "):])
		if token == "" {
			return
		}
		f.mu.Lock()
		if f.captureToken && f.accessToken == "" {
			f.accessToken = token
			f.captureToken = false
			clear(f.trustedRequests)
			clear(f.pendingExtraInfo)
		}
		f.mu.Unlock()
		return
	}
}

func (f *chromeFlow) SubmitSignup(ctx context.Context, email string) error {
	if err := chromedp.Run(f.ctx, chromedp.Navigate("https://auth.heygen.com/signup")); err != nil {
		return fmt.Errorf("open HeyGen signup: %w", err)
	}
	if err := f.wait(ctx, 30*time.Second, `Boolean(document.querySelector('input[type="email"]'))`); err != nil {
		var opened bool
		_ = chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
			const button=[...document.querySelectorAll('button')].find(item => /email/i.test(item.innerText || ''));
			if (!button) return false;
			button.click(); return true;
		})()`, &opened))
		if !opened {
			return fmt.Errorf("HeyGen signup email control not found")
		}
		if err := f.wait(ctx, 15*time.Second, `Boolean(document.querySelector('input[type="email"]'))`); err != nil {
			return err
		}
	}
	emailJSON, _ := json.Marshal(email)
	var filled bool
	fillScript := fmt.Sprintf(`(() => {
		const input=document.querySelector('input[type="email"]');
		if (!input) return false;
		const setter=Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set;
		setter.call(input,%s);
		input.dispatchEvent(new Event('input',{bubbles:true}));
		input.dispatchEvent(new Event('change',{bubbles:true}));
		return true;
	})()`, string(emailJSON))
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(fillScript, &filled)); err != nil || !filled {
		return fmt.Errorf("fill HeyGen signup email")
	}
	if err := f.wait(ctx, 10*time.Second, `(() => {
		const input=document.querySelector('input[type="email"]');
		const form=input && input.closest('form');
		const button=(form && form.querySelector('button[type="submit"]')) || [...document.querySelectorAll('button')].find(item => /continue|send|sign up/i.test(item.innerText || ''));
		return Boolean(button && !button.disabled);
	})()`); err != nil {
		return err
	}
	var submitted bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const input=document.querySelector('input[type="email"]');
		const form=input && input.closest('form');
		const button=(form && form.querySelector('button[type="submit"]')) || [...document.querySelectorAll('button')].find(item => /continue|send|sign up/i.test(item.innerText || ''));
		if (!button || button.disabled) return false;
		button.click(); return true;
	})()`, &submitted)); err != nil || !submitted {
		return fmt.Errorf("submit HeyGen signup email")
	}
	return nil
}

func (f *chromeFlow) WaitSignupSent(ctx context.Context, onCaptcha func(bool)) error {
	deadline := time.Now().Add(3 * time.Minute)
	captchaReported := false
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		var body string
		_ = chromedp.Run(f.ctx, chromedp.Evaluate(`document.body ? document.body.innerText : ''`, &body))
		lower := strings.ToLower(body)
		if strings.Contains(lower, "check your inbox") || strings.Contains(lower, "please check your inbox") || strings.Contains(lower, "success!") {
			return nil
		}
		captcha := strings.Contains(lower, "verify you are human") || strings.Contains(lower, "human verification") || strings.Contains(lower, "captcha")
		if captcha && !captchaReported {
			captchaReported = true
			if onCaptcha != nil {
				onCaptcha(true)
			}
		}
		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return fmt.Errorf("HeyGen did not confirm that the Magic Link was sent")
}

func (f *chromeFlow) OpenMagicLink(ctx context.Context, rawURL string) (string, error) {
	location, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || location.Scheme != "https" || (location.Hostname() != "auth.heygen.com" && location.Hostname() != "app.heygen.com") {
		return "", fmt.Errorf("untrusted HeyGen Magic Link")
	}
	f.mu.Lock()
	f.accessToken = ""
	f.captureToken = true
	clear(f.trustedRequests)
	clear(f.pendingExtraInfo)
	f.magicVerifyID = ""
	f.magicVerifyStatus = 0
	f.magicVerifyHeaders = nil
	f.magicVerifyBodyKeys = nil
	f.mu.Unlock()
	if err := chromedp.Run(f.ctx, chromedp.Navigate(location.String())); err != nil {
		return "", fmt.Errorf("open HeyGen Magic Link: %w", err)
	}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		var currentURL, body string
		_ = chromedp.Run(f.ctx,
			chromedp.Location(&currentURL),
			chromedp.Evaluate(`document.body ? document.body.innerText : ''`, &body),
		)
		lower := strings.ToLower(body)
		if strings.Contains(lower, "previous link expired") || strings.Contains(lower, "login link on the way") {
			return "", ErrMagicLinkExpired
		}
		current, _ := url.Parse(currentURL)
		if current != nil && strings.EqualFold(current.Hostname(), "app.heygen.com") &&
			(current.Path == "/onboarding" || current.Path == "/home") {
			f.mu.RLock()
			token := f.accessToken
			f.mu.RUnlock()
			sessionCookie := f.hasSessionCookie()
			bridgeApplied := f.sessionBridgeApplied()
			if token != "" || sessionCookie || bridgeApplied {
				if current.Path == "/onboarding" && !bridgeApplied && !sessionCookie {
					if err := chromedp.Run(f.ctx, chromedp.Navigate("https://app.heygen.com/home")); err != nil {
						return "", fmt.Errorf("open HeyGen home after Magic Link: %w", err)
					}
				}
				return token, nil
			}
		}
		timer := time.NewTimer(250 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	return "", fmt.Errorf("HeyGen Magic Link did not establish an app session (%s; %s)", f.magicVerifySummary(), f.pageControls())
}

func (f *chromeFlow) LoginWithPassword(ctx context.Context, email, password string) error {
	f.mu.Lock()
	f.captureToken = true
	f.accessToken = ""
	clear(f.trustedRequests)
	clear(f.pendingExtraInfo)
	f.passwordLoginID = ""
	f.passwordLoginStatus = 0
	f.mu.Unlock()
	var currentURL string
	_ = chromedp.Run(f.ctx, chromedp.Location(&currentURL))
	f.mu.RLock()
	hasToken := f.accessToken != ""
	f.mu.RUnlock()
	if current, _ := url.Parse(currentURL); current != nil && strings.EqualFold(current.Hostname(), "app.heygen.com") &&
		!f.pageHasLoginControls() && (f.hasSessionCookie() || hasToken) {
		return nil
	}
	_ = chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		document.cookie='heygen_is_login=; Domain=.heygen.com; Path=/; Max-Age=0';
		document.cookie='heygen_token=; Domain=.heygen.com; Path=/; Max-Age=0';
	})()`, nil))
	if err := chromedp.Run(f.ctx, chromedp.Navigate("https://auth.heygen.com/")); err != nil {
		return fmt.Errorf("open HeyGen login: %w", err)
	}
	visibleInput := `el => { const r=el.getBoundingClientRect(), s=getComputedStyle(el); return r.width > 0 && r.height > 0 && s.display !== 'none' && s.visibility !== 'hidden' && s.opacity !== '0' && s.pointerEvents !== 'none'; }`
	emailSelector := `input[type="email"],input[autocomplete="email"],input[autocomplete="username"],input[placeholder*="email" i]`
	if err := f.wait(ctx, 30*time.Second, `Boolean([...document.querySelectorAll('`+emailSelector+`')].find(el => (`+visibleInput+`)(el)) || [...document.querySelectorAll('button')].find(button => /use (email|password)/i.test((button.innerText || '').trim())))`); err != nil {
		return fmt.Errorf("HeyGen email login did not load: %w", err)
	}
	var modeSwitched bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const button=[...document.querySelectorAll('button')].find(item => /use password/i.test((item.innerText || '').trim()));
		if (!button) return false;
		button.click(); return true;
	})()`, &modeSwitched)); err != nil {
		return fmt.Errorf("open HeyGen email login form")
	}
	passwordForm := `Boolean(document.querySelector('input[type="password"]') && [...document.querySelectorAll('button')].some(button => /^(log in|sign in|continue)/i.test((button.innerText || '').trim())))`
	if err := f.wait(ctx, 30*time.Second, passwordForm); err != nil {
		return fmt.Errorf("HeyGen password login form did not load: %w (%s)", err, f.pageControls())
	}
	var fieldsMarked bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const visible=el => el.offsetParent !== null;
		const email=[...document.querySelectorAll('input[type="email"],input[autocomplete="email"],input[autocomplete="username"],input[placeholder*="email" i]')].find(visible);
		const password=[...document.querySelectorAll('input[type="password"]')].find(visible);
		if (!email || !password) return false;
		email.setAttribute('data-heygenstudio-login-email', 'true');
		password.setAttribute('data-heygenstudio-login-password', 'true');
		return true;
	})()`, &fieldsMarked)); err != nil || !fieldsMarked {
		return fmt.Errorf("HeyGen password login fields were not available (%s)", f.pageControls())
	}
	emailSelector = `input[data-heygenstudio-login-email="true"]`
	passwordSelector := `input[data-heygenstudio-login-password="true"]`
	if err := chromedp.Run(f.ctx,
		chromedp.Click(emailSelector, chromedp.ByQuery),
		chromedp.SendKeys(emailSelector, email, chromedp.ByQuery),
		chromedp.Click(passwordSelector, chromedp.ByQuery),
		chromedp.SendKeys(passwordSelector, password, chromedp.ByQuery),
	); err != nil {
		return fmt.Errorf("submit HeyGen password login: %w", err)
	}
	loginReady := `Boolean([...document.querySelectorAll('button')].find(button => button.offsetParent !== null && /^(log in|sign in|continue)$/i.test((button.innerText || '').trim()) && !button.disabled))`
	if err := f.wait(ctx, 10*time.Second, loginReady); err != nil {
		return fmt.Errorf("HeyGen password login button did not become ready: %w (%s)", err, f.pageControls())
	}
	var loginSubmitted bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const button=[...document.querySelectorAll('button')].find(item => item.offsetParent !== null && /^(log in|sign in|continue)$/i.test((item.innerText || '').trim()));
		if (!button || button.disabled) return false;
		button.click(); return true;
	})()`, &loginSubmitted)); err != nil || !loginSubmitted {
		return fmt.Errorf("submit HeyGen password login")
	}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		var currentURL string
		_ = chromedp.Run(f.ctx, chromedp.Location(&currentURL))
		current, _ := url.Parse(currentURL)
		if current != nil && strings.EqualFold(current.Hostname(), "app.heygen.com") {
			f.mu.RLock()
			token := f.accessToken
			f.mu.RUnlock()
			if token != "" || f.hasSessionCookie() || !f.pageHasLoginControls() {
				return nil
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("HeyGen password login did not establish an app session login_status=%d feedback=%q (%s)", f.passwordLoginHTTPStatus(), f.pageFeedback(), f.pageControls())
}

func (f *chromeFlow) OpenMonthlyCheckout(ctx context.Context, promoCode string) error {
	if err := f.wait(ctx, 45*time.Second, `Boolean([...document.querySelectorAll('button')].find(item => (item.innerText || '').trim() === 'Choose Pro'))`); err != nil {
		var openedPlans bool
		_ = chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
			const item=[...document.querySelectorAll('a,button')].find(node => /upgrade|pricing|subscription|billing|plans?/i.test((node.innerText || node.getAttribute('aria-label') || '').trim()));
			if (!item) return false;
			item.click(); return true;
		})()`, &openedPlans))
		if !openedPlans {
			return fmt.Errorf("HeyGen Pro plan did not load: %w", err)
		}
		if retryErr := f.wait(ctx, 30*time.Second, `Boolean([...document.querySelectorAll('button')].find(item => (item.innerText || '').trim() === 'Choose Pro'))`); retryErr != nil {
			return fmt.Errorf("HeyGen Pro plan did not load: %w", retryErr)
		}
	}
	var toggled bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const button=[...document.querySelectorAll('button')].find(item => (item.innerText || '').trim() === 'Choose Pro');
		if (!button) return false;
		let card=button.parentElement;
		while (card && card !== document.body) {
			const toggle=card.querySelector('[role="switch"]');
			const text=card.innerText || '';
			if (toggle && /(^|\n)Pro(\n|$)/.test(text)) {
				if (toggle.getAttribute('aria-checked') === 'true') toggle.click();
				return true;
			}
			card=card.parentElement;
		}
		return false;
	})()`, &toggled)); err != nil || !toggled {
		return fmt.Errorf("HeyGen Pro monthly switch not found")
	}
	if err := f.wait(ctx, 10*time.Second, `(() => {
		const button=[...document.querySelectorAll('button')].find(item => (item.innerText || '').trim() === 'Choose Pro');
		if (!button) return false;
		let card=button.parentElement;
		while (card && card !== document.body) {
			const toggle=card.querySelector('[role="switch"]');
			if (toggle && /(^|\n)Pro(\n|$)/.test(card.innerText || '')) return toggle.getAttribute('aria-checked') === 'false' && (card.innerText || '').includes('Monthly');
			card=card.parentElement;
		}
		return false;
	})()`); err != nil {
		return fmt.Errorf("HeyGen Pro plan did not switch to monthly: %w", err)
	}
	var chose bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const button=[...document.querySelectorAll('button')].find(item => (item.innerText || '').trim() === 'Choose Pro');
		if (!button || button.disabled) return false;
		button.click(); return true;
	})()`, &chose)); err != nil || !chose {
		return fmt.Errorf("choose HeyGen Pro monthly plan")
	}
	if err := f.wait(ctx, 20*time.Second, `location.hostname === 'checkout.stripe.com' || Boolean([...document.querySelectorAll('button')].find(item => /^(checkout|continue)$/i.test((item.innerText || '').trim()) && !item.disabled))`); err != nil {
		return fmt.Errorf("HeyGen monthly checkout confirmation did not appear: %w (%s)", err, f.pageControls())
	}
	var currentURL string
	_ = chromedp.Run(f.ctx, chromedp.Location(&currentURL))
	current, _ := url.Parse(currentURL)
	if current == nil || !strings.EqualFold(current.Hostname(), "checkout.stripe.com") {
		var checkout bool
		if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
			const button=[...document.querySelectorAll('button')].find(item => /^(checkout|continue)$/i.test((item.innerText || '').trim()));
			if (!button || button.disabled) return false;
			button.click(); return true;
		})()`, &checkout)); err != nil || !checkout {
			return fmt.Errorf("open HeyGen Stripe checkout")
		}
	}
	if err := f.wait(ctx, 30*time.Second, `location.hostname === 'checkout.stripe.com'`); err != nil {
		return fmt.Errorf("Stripe monthly checkout did not open: %w", err)
	}
	if err := f.wait(ctx, 20*time.Second, `Boolean([...document.querySelectorAll('input[name="promotionCode"]')].find(input => input.offsetParent !== null && !input.disabled && !input.readOnly))`); err != nil {
		return fmt.Errorf("Stripe promotion-code field did not load: %w", err)
	}
	var promoMarked bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const input=[...document.querySelectorAll('input[name="promotionCode"]')].find(item => item.offsetParent !== null && !item.disabled && !item.readOnly);
		if (!input) return false;
		input.setAttribute('data-heygenstudio-promotion-code', 'true');
		return true;
	})()`, &promoMarked)); err != nil || !promoMarked {
		return fmt.Errorf("Stripe promotion-code field was not available")
	}
	promoSelector := `input[data-heygenstudio-promotion-code="true"]`
	if err := chromedp.Run(f.ctx,
		chromedp.Click(promoSelector, chromedp.ByQuery),
		chromedp.SendKeys(promoSelector, promoCode, chromedp.ByQuery),
		chromedp.KeyEvent("\t"),
	); err != nil {
		return fmt.Errorf("fill Stripe promotion code: %w", err)
	}
	promoJSON, _ := json.Marshal(promoCode)
	promoConfirmed := fmt.Sprintf(`(() => {
		const body=document.body ? document.body.innerText : '';
		const input=document.querySelector('input[name="promotionCode"]');
		return body.includes(%s) || (!input && /discount|promotion|优惠/i.test(body));
	})()`, string(promoJSON))
	applyReady := `Boolean([...document.querySelectorAll('button')].find(item => /^(apply|应用)$/iu.test((item.innerText || '').trim()) && !item.disabled))`
	if err := f.wait(ctx, 10*time.Second, promoConfirmed+` || `+applyReady); err != nil {
		return fmt.Errorf("Stripe promotion code did not become ready: %w", err)
	}
	var confirmed bool
	_ = chromedp.Run(f.ctx, chromedp.Evaluate(promoConfirmed, &confirmed))
	if !confirmed {
		var applied bool
		if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
			const button=[...document.querySelectorAll('button')].find(item => /^(apply|应用)$/iu.test((item.innerText || '').trim()));
			if (!button || button.disabled) return false;
			button.click(); return true;
		})()`, &applied)); err != nil || !applied {
			return fmt.Errorf("apply Stripe promotion code")
		}
	}
	if err := f.wait(ctx, 15*time.Second, promoConfirmed); err != nil {
		return fmt.Errorf("Stripe did not confirm the promotion code")
	}
	var cardMarked bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const card=[...document.querySelectorAll('input[name="payment-method-accordion-item-title"][value="card"]')].find(item => item.offsetParent !== null);
		if (!card) return false;
		const target=(card.labels && card.labels[0]) || card.closest('label') || card.parentElement;
		if (!target) return false;
		target.setAttribute('data-heygenstudio-card-payment', 'true');
		return true;
	})()`, &cardMarked)); err != nil || !cardMarked {
		return fmt.Errorf("select Stripe card payment")
	}
	if err := chromedp.Run(f.ctx, chromedp.Click(`[data-heygenstudio-card-payment="true"]`, chromedp.ByQuery)); err != nil {
		return fmt.Errorf("select Stripe card payment: %w", err)
	}
	if err := f.wait(ctx, 10*time.Second, `(() => {
		const card=[...document.querySelectorAll('input[name="payment-method-accordion-item-title"][value="card"]')].find(item => item.offsetParent !== null);
		if (!card || (!card.checked && card.getAttribute('aria-checked') !== 'true')) return false;
		if (document.querySelector('input[name="cardNumber"]')) return true;
		return Boolean([...document.querySelectorAll('iframe')].find(frame => {
			if (frame.offsetParent === null) return false;
			const identity=[frame.title, frame.name, frame.src].filter(Boolean).join(' ');
			return /stripe|payment|card|secure/i.test(identity);
		}));
	})()`); err != nil {
		return fmt.Errorf("Stripe card form did not open: %w (%s)", err, f.cardFormSummary())
	}
	return nil
}

func (f *chromeFlow) WaitPayment(ctx context.Context) error {
	timer := time.NewTicker(500 * time.Millisecond)
	defer timer.Stop()
	for {
		f.mu.RLock()
		succeeded := f.paymentSucceeded
		canceled := f.paymentCanceled
		f.mu.RUnlock()
		if succeeded {
			return nil
		}
		if canceled {
			return ErrPaymentCanceled
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (f *chromeFlow) Close() error {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return nil
	}
	f.closed = true
	f.mu.Unlock()
	f.cancel()
	f.allocatorCancel()
	return os.RemoveAll(f.profile)
}

func (f *chromeFlow) wait(ctx context.Context, timeout time.Duration, expression string) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		var ready bool
		if err := chromedp.Run(f.ctx, chromedp.Evaluate(expression, &ready)); err == nil && ready {
			return nil
		}
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return fmt.Errorf("timed out waiting for page state")
}

func (f *chromeFlow) pageControls() string {
	var currentURL string
	var inputs []string
	var buttons []string
	_ = chromedp.Run(f.ctx,
		chromedp.Location(&currentURL),
		chromedp.Evaluate(`([...document.querySelectorAll('input')]
			.filter(input => input.offsetParent !== null)
			.map(input => [input.type, input.name, input.placeholder].filter(Boolean).join(':'))
			.filter(Boolean)
			.slice(0, 6))`, &inputs),
		chromedp.Evaluate(`([...document.querySelectorAll('button')]
			.filter(button => button.offsetParent !== null)
			.map(button => (button.innerText || button.getAttribute('aria-label') || '').trim())
			.filter(Boolean)
			.slice(0, 8))`, &buttons),
	)
	return fmt.Sprintf("inputs=%q buttons=%q url=%s", strings.Join(inputs, " | "), strings.Join(buttons, " | "), currentURL)
}

func (f *chromeFlow) cardFormSummary() string {
	var summary string
	_ = chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const radios=[...document.querySelectorAll('input[name="payment-method-accordion-item-title"]')]
			.filter(item => item.offsetParent !== null)
			.map(item => (item.value || '?')+':'+item.checked)
			.join('|');
		const frames=[...document.querySelectorAll('iframe')]
			.filter(frame => frame.offsetParent !== null)
			.map(frame => {
				let host='';
				try { host=new URL(frame.src).hostname; } catch (_) {}
				return [frame.title, frame.name, host].filter(Boolean).join(':');
			})
			.join('|');
		return 'radios='+radios+' frames='+frames;
	})()`, &summary))
	return summary
}

func (f *chromeFlow) pageHasLoginControls() bool {
	var login bool
	_ = chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const visible=el => { const r=el.getBoundingClientRect(), s=getComputedStyle(el); return r.width > 0 && r.height > 0 && s.display !== 'none' && s.visibility !== 'hidden' && s.opacity !== '0' && s.pointerEvents !== 'none'; };
		return [...document.querySelectorAll('button')].filter(visible).some(button => /sign in|use email|use sso|magic link|use password|log in/i.test((button.innerText || button.getAttribute('aria-label') || '').trim()));
	})()`, &login))
	return login
}

func (f *chromeFlow) pageFeedback() string {
	var feedback []string
	_ = chromedp.Run(f.ctx, chromedp.Evaluate(`([...document.querySelectorAll('[role="alert"],[class*="error" i]')]
		.map(node => (node.innerText || '').trim())
		.filter(Boolean)
		.slice(0, 4))`, &feedback))
	return strings.Join(feedback, " | ")
}

func (f *chromeFlow) hasSessionCookie() bool {
	cookies, err := network.GetCookies().WithURLs([]string{
		"https://app.heygen.com/",
		"https://api2.heygen.com/",
	}).Do(f.ctx)
	if err != nil {
		return false
	}
	for _, cookie := range cookies {
		if cookie != nil && cookie.Name == "heygen_token" && strings.TrimSpace(cookie.Value) != "" {
			return true
		}
	}
	return false
}

func (f *chromeFlow) magicVerifySummary() string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	hasSessionHeader := false
	hasSetCookie := false
	for _, header := range f.magicVerifyHeaders {
		hasSessionHeader = hasSessionHeader || header == "x-session-token"
		hasSetCookie = hasSetCookie || header == "set-cookie"
	}
	return fmt.Sprintf("verify_status=%d session_header=%t set_cookie=%t body_keys=%q", f.magicVerifyStatus, hasSessionHeader, hasSetCookie, strings.Join(f.magicVerifyBodyKeys, " | "))
}

func (f *chromeFlow) sessionBridgeApplied() bool {
	var applied bool
	_ = chromedp.Run(f.ctx, chromedp.Evaluate(`Boolean(window.__heygenMagicSessionApplied || (window.name || '').includes('heygen_magic_session_applied'))`, &applied))
	return applied
}

func isMagicVerifyURL(rawURL string) bool {
	location, err := url.Parse(rawURL)
	return err == nil && strings.EqualFold(location.Hostname(), "api2.heygen.com") &&
		location.Path == "/v1/pacific/account/magic_link/verify"
}

func isPasswordLoginURL(rawURL string) bool {
	location, err := url.Parse(rawURL)
	return err == nil && strings.EqualFold(location.Hostname(), "api2.heygen.com") && location.Path == "/v1/pacific/login"
}

func (f *chromeFlow) passwordLoginHTTPStatus() int64 {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.passwordLoginStatus
}

func magicSessionBridgeScript() string {
	return `(function(){
  const setSession = value => {
    try {
      const data = typeof value === 'string' ? JSON.parse(value) : value;
		const token = data && (data.session_token || data.access_token || (data.data && (data.data.session_token || data.data.access_token)));
		if (!token || typeof token !== 'string') return;
		window.__heygenMagicSessionApplied = true;
		window.name = 'heygen_magic_session_applied';
      document.cookie = 'heygen_token=' + encodeURIComponent(token) + '; Domain=.heygen.com; Path=/; Max-Age=31536000; Secure; SameSite=Lax';
      document.cookie = 'heygen_is_login=true; Domain=.heygen.com; Path=/; Max-Age=2592000; Secure; SameSite=Lax';
    } catch (_) {}
  };
  const originalFetch = window.fetch;
  window.fetch = function(input, init) {
    const request = originalFetch.call(this, input, init);
    request.then(response => {
      const url = typeof input === 'string' ? input : (input && input.url) || '';
      if (!/\/v1\/pacific\/account\/magic_link\/verify(?:\?|$)/.test(url)) return;
      response.clone().text().then(setSession).catch(() => {});
    }).catch(() => {});
    return request;
  };
  const originalOpen = XMLHttpRequest.prototype.open;
  const originalSend = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.open = function(method, url) {
    this.__heygenMagicURL = String(url || '');
    return originalOpen.apply(this, arguments);
  };
  XMLHttpRequest.prototype.send = function() {
    if (/\/v1\/pacific\/account\/magic_link\/verify(?:\?|$)/.test(this.__heygenMagicURL || '')) {
      this.addEventListener('load', () => setSession(this.responseText));
    }
    return originalSend.apply(this, arguments);
  };
})();`
}

func findChrome(configured string) (string, error) {
	if configured = strings.TrimSpace(configured); configured != "" {
		if info, err := os.Stat(configured); err == nil && !info.IsDir() {
			return configured, nil
		}
		return "", fmt.Errorf("configured Chrome executable not found")
	}
	for _, name := range []string{"chrome", "msedge", "chromium"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	if runtime.GOOS == "windows" {
		for _, path := range []string{
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		} {
			if info, err := os.Stat(filepath.Clean(path)); err == nil && !info.IsDir() {
				return path, nil
			}
		}
	}
	return "", fmt.Errorf("Chrome or Edge executable not found; set HEYGENSTUDIO_CHROME")
}
