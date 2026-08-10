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
		tokenReady: make(chan struct{}, 1),
	}
	chromedp.ListenTarget(ctx, flow.listen)
	if err := chromedp.Run(ctx, network.Enable(), page.Enable(), chromedp.Navigate("about:blank")); err != nil {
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
	tokenReady      chan struct{}

	mu               sync.RWMutex
	accessToken      string
	captureToken     bool
	paymentSucceeded bool
	paymentCanceled  bool
	closed           bool
}

func (f *chromeFlow) listen(event any) {
	switch event := event.(type) {
	case *network.EventRequestWillBeSent:
		if !strings.Contains(strings.ToLower(event.Request.URL), "api2.heygen.com/") {
			return
		}
		f.mu.RLock()
		captureToken := f.captureToken
		f.mu.RUnlock()
		if !captureToken {
			return
		}
		for key, value := range event.Request.Headers {
			if !strings.EqualFold(key, "authorization") {
				continue
			}
			auth := strings.TrimSpace(fmt.Sprint(value))
			if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
				continue
			}
			token := strings.TrimSpace(auth[len("Bearer "):])
			if token == "" {
				continue
			}
			f.mu.Lock()
			if f.accessToken == "" {
				f.accessToken = token
				select {
				case f.tokenReady <- struct{}{}:
				default:
				}
			}
			f.mu.Unlock()
			return
		}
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
	select {
	case <-f.tokenReady:
	default:
	}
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
			return f.waitForToken(ctx, 20*time.Second)
		}
		timer := time.NewTimer(250 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	return "", fmt.Errorf("HeyGen Magic Link did not establish an app session")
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
	if err := f.wait(ctx, 20*time.Second, `(() => {
		const body=document.body ? document.body.innerText : '';
		return body.includes('$49.00/month') && Boolean([...document.querySelectorAll('button')].find(item => (item.innerText || '').trim() === 'Checkout'));
	})()`); err != nil {
		return fmt.Errorf("HeyGen monthly checkout confirmation did not appear: %w", err)
	}
	var checkout bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const button=[...document.querySelectorAll('button')].find(item => (item.innerText || '').trim() === 'Checkout');
		if (!button || button.disabled) return false;
		button.click(); return true;
	})()`, &checkout)); err != nil || !checkout {
		return fmt.Errorf("open HeyGen Stripe checkout")
	}
	if err := f.wait(ctx, 30*time.Second, `location.hostname === 'checkout.stripe.com'`); err != nil {
		return fmt.Errorf("Stripe monthly checkout did not open: %w", err)
	}
	if err := f.wait(ctx, 20*time.Second, `Boolean(document.querySelector('input[name="promotionCode"]'))`); err != nil {
		return fmt.Errorf("Stripe promotion-code field did not load: %w", err)
	}
	if err := chromedp.Run(f.ctx, chromedp.SetValue(`input[name="promotionCode"]`, promoCode, chromedp.ByQuery)); err != nil {
		return fmt.Errorf("fill Stripe promotion code: %w", err)
	}
	if err := f.wait(ctx, 5*time.Second, `Boolean([...document.querySelectorAll('button')].find(item => /^(apply|应用)$/iu.test((item.innerText || '').trim())))`); err != nil {
		return fmt.Errorf("Stripe promotion-code apply button did not appear")
	}
	var applied bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const button=[...document.querySelectorAll('button')].find(item => /^(apply|应用)$/iu.test((item.innerText || '').trim()));
		if (!button || button.disabled) return false;
		button.click(); return true;
	})()`, &applied)); err != nil || !applied {
		return fmt.Errorf("apply Stripe promotion code")
	}
	promoJSON, _ := json.Marshal(promoCode)
	if err := f.wait(ctx, 15*time.Second, fmt.Sprintf(`(() => {
		const body=document.body ? document.body.innerText : '';
		const input=document.querySelector('input[name="promotionCode"]');
		return body.includes(%s) || (!input && /discount|promotion|优惠/i.test(body));
	})()`, string(promoJSON))); err != nil {
		return fmt.Errorf("Stripe did not confirm the promotion code")
	}
	var cardSelected bool
	if err := chromedp.Run(f.ctx, chromedp.Evaluate(`(() => {
		const card=document.querySelector('input[name="payment-method-accordion-item-title"][value="card"]');
		if (!card) return false;
		card.click(); return true;
	})()`, &cardSelected)); err != nil || !cardSelected {
		return fmt.Errorf("select Stripe card payment")
	}
	if err := f.wait(ctx, 10*time.Second, `Boolean(document.querySelector('input[name="cardNumber"]'))`); err != nil {
		return fmt.Errorf("Stripe card form did not open: %w", err)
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

func (f *chromeFlow) waitForToken(ctx context.Context, timeout time.Duration) (string, error) {
	f.mu.RLock()
	token := f.accessToken
	f.mu.RUnlock()
	if token != "" {
		return token, nil
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-timer.C:
		return "", fmt.Errorf("HeyGen browser session did not expose an access token")
	case <-f.tokenReady:
		f.mu.RLock()
		defer f.mu.RUnlock()
		if f.accessToken == "" {
			return "", fmt.Errorf("HeyGen browser session returned an empty access token")
		}
		return f.accessToken, nil
	}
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
