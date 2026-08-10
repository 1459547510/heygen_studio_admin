package subscription

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/heygen-studio/heygenstudio/internal/mailbridge"
	"github.com/heygen-studio/heygenstudio/internal/store"
)

const (
	StateQueued          = "queued"
	StateOpeningSignup   = "opening_signup"
	StateWaitingSignup   = "waiting_signup"
	StateCaptchaRequired = "captcha_required"
	StateWaitingMagic    = "waiting_magic_link"
	StateOpeningMagic    = "opening_magic_link"
	StateSettingPassword = "setting_password"
	StateOpeningCheckout = "opening_checkout"
	StateWaitingPayment  = "waiting_payment"
	StateSyncingAccount  = "syncing_account"
	StateCompleted       = "completed"
	StateFailed          = "failed"
	StateCanceled        = "canceled"
)

var (
	ErrMagicLinkExpired = errors.New("HeyGen magic link expired")
	ErrPaymentCanceled  = errors.New("Stripe checkout canceled")
)

type StartRequest struct {
	Email        string `json:"email"`
	MailPassword string `json:"mail_password"`
	Password     string `json:"password"`
	PromoCode    string `json:"promo_code"`
	Proxy        string `json:"proxy"`
}

type Status struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	State     string `json:"state"`
	Message   string `json:"message"`
	AccountID int64  `json:"account_id,omitempty"`
	Balance   int64  `json:"balance,omitempty"`
	StartedAt string `json:"started_at"`
	UpdatedAt string `json:"updated_at"`
}

type Mailbox interface {
	FindHeyGenLink(context.Context, string, string, time.Time) (mailbridge.LinkResult, error)
	FindHeyGenCode(context.Context, string, string, time.Time) (mailbridge.CodeResult, error)
}

type PasswordResetter interface {
	RequestPasswordReset(context.Context, string, string) error
	VerifyPasswordReset(context.Context, string, string, string) error
	UpdatePassword(context.Context, string, string, string, string) error
}

type AccountImporter interface {
	AddAccountWithCredential(context.Context, string, string, string, string) (store.Account, error)
	AddAccountWithPassword(context.Context, string, string, string) (store.Account, error)
}

type BrowserFactory interface {
	New(context.Context, string) (BrowserFlow, error)
}

type BrowserFlow interface {
	SubmitSignup(context.Context, string) error
	WaitSignupSent(context.Context, func(bool)) error
	OpenMagicLink(context.Context, string) (string, error)
	LoginWithPassword(context.Context, string, string) error
	OpenMonthlyCheckout(context.Context, string) error
	WaitPayment(context.Context) error
	Close() error
}

type Manager struct {
	mailbox  Mailbox
	password PasswordResetter
	accounts AccountImporter
	browsers BrowserFactory

	mu      sync.RWMutex
	flows   map[string]*flow
	byEmail map[string]string
	closed  bool
	timeout time.Duration
}

type flow struct {
	status Status
	cancel context.CancelFunc
}

func NewManager(mailbox Mailbox, password PasswordResetter, accounts AccountImporter, browsers BrowserFactory) *Manager {
	return &Manager{
		mailbox: mailbox, password: password, accounts: accounts, browsers: browsers,
		flows: make(map[string]*flow), byEmail: make(map[string]string), timeout: 45 * time.Minute,
	}
}

func (m *Manager) Start(req StartRequest) (Status, error) {
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Proxy = strings.TrimSpace(req.Proxy)
	req.PromoCode = strings.TrimSpace(req.PromoCode)
	if !validEmail(req.Email) {
		return Status{}, fmt.Errorf("valid registration email is required")
	}
	if strings.TrimSpace(req.MailPassword) == "" {
		return Status{}, fmt.Errorf("mail.com password is required")
	}
	if !validPassword(req.Password) {
		return Status{}, fmt.Errorf("HeyGen password must be at least 8 characters and contain uppercase, lowercase, digit, and special characters")
	}
	if req.PromoCode == "" {
		return Status{}, fmt.Errorf("promotion code is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Status{}, fmt.Errorf("subscription manager is closed")
	}
	if existingID := m.byEmail[req.Email]; existingID != "" {
		if existing := m.flows[existingID]; existing != nil && !terminal(existing.status.State) {
			return Status{}, fmt.Errorf("an active subscription flow already exists for this email")
		}
	}
	id, err := newID()
	if err != nil {
		return Status{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	ctx, cancel := context.WithTimeout(context.Background(), m.timeout)
	f := &flow{status: Status{
		ID: id, Email: req.Email, State: StateQueued, Message: "Automation queued",
		StartedAt: now, UpdatedAt: now,
	}, cancel: cancel}
	m.flows[id] = f
	m.byEmail[req.Email] = id
	go m.run(ctx, id, req)
	return f.status, nil
}

func (m *Manager) Get(id string) (Status, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	f := m.flows[strings.TrimSpace(id)]
	if f == nil {
		return Status{}, false
	}
	return f.status, true
}

func (m *Manager) Cancel(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.flows[strings.TrimSpace(id)]
	if f == nil || terminal(f.status.State) {
		return false
	}
	f.status.State = StateCanceled
	f.status.Message = "Automation canceled"
	f.status.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	f.cancel()
	return true
}

func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	for _, f := range m.flows {
		if !terminal(f.status.State) {
			f.cancel()
		}
	}
	return nil
}

func (m *Manager) run(ctx context.Context, id string, req StartRequest) {
	m.update(id, StateOpeningSignup, "Opening an isolated Chrome signup session", nil)
	browser, err := m.browsers.New(ctx, req.Proxy)
	if err != nil {
		m.fail(id, err)
		return
	}
	defer browser.Close()

	mailAfter := time.Now().Add(-10 * time.Second)
	if err := browser.SubmitSignup(ctx, req.Email); err != nil {
		m.fail(id, err)
		return
	}
	m.update(id, StateWaitingSignup, "Waiting for HeyGen to send the Magic Link", nil)
	if err := browser.WaitSignupSent(ctx, func(captcha bool) {
		if captcha {
			m.update(id, StateCaptchaRequired, "Complete the visible HeyGen human check; automation will continue", nil)
		}
	}); err != nil {
		m.fail(id, err)
		return
	}

	m.update(id, StateWaitingMagic, "Waiting for the latest HeyGen Magic Link", nil)
	link, err := m.mailbox.FindHeyGenLink(ctx, req.Email, req.MailPassword, mailAfter)
	if err != nil {
		m.fail(id, err)
		return
	}
	m.update(id, StateOpeningMagic, "Opening the verified Magic Link", nil)
	credential, err := browser.OpenMagicLink(ctx, link.URL)
	if errors.Is(err, ErrMagicLinkExpired) {
		m.update(id, StateWaitingMagic, "The previous Magic Link expired; waiting for HeyGen's replacement", nil)
		link, err = m.mailbox.FindHeyGenLink(ctx, req.Email, req.MailPassword, time.Now().Add(-time.Minute))
		if err == nil {
			credential, err = browser.OpenMagicLink(ctx, link.URL)
		}
	}
	if err != nil {
		m.fail(id, err)
		return
	}

	m.update(id, StateSettingPassword, "Setting the HeyGen password through the official verification-code flow", nil)
	codeAfter := time.Now().Add(-10 * time.Second)
	if err := m.password.RequestPasswordReset(ctx, req.Email, req.Proxy); err != nil {
		m.fail(id, err)
		return
	}
	code, err := m.mailbox.FindHeyGenCode(ctx, req.Email, req.MailPassword, codeAfter)
	if err != nil {
		m.fail(id, err)
		return
	}
	if err := m.password.VerifyPasswordReset(ctx, req.Email, code.Code, req.Proxy); err != nil {
		m.fail(id, err)
		return
	}
	if err := m.password.UpdatePassword(ctx, req.Email, code.Code, req.Password, req.Proxy); err != nil {
		m.fail(id, err)
		return
	}
	req.MailPassword = ""
	if err := browser.LoginWithPassword(ctx, req.Email, req.Password); err != nil {
		m.fail(id, err)
		return
	}

	m.update(id, StateOpeningCheckout, "Opening the Pro monthly Stripe checkout and applying the promotion code", nil)
	if err := browser.OpenMonthlyCheckout(ctx, req.PromoCode); err != nil {
		m.fail(id, err)
		return
	}
	req.PromoCode = ""
	m.update(id, StateWaitingPayment, "Monthly checkout is ready; complete the card payment in Stripe", nil)
	if err := browser.WaitPayment(ctx); err != nil {
		m.fail(id, err)
		return
	}

	m.update(id, StateSyncingAccount, "Payment confirmed; validating the live quota and saving the account", nil)
	var account store.Account
	var importErr error
	for attempt := 0; attempt < 10; attempt++ {
		if strings.TrimSpace(credential) == "" {
			account, importErr = m.accounts.AddAccountWithPassword(ctx, req.Email, req.Password, req.Proxy)
		} else {
			account, importErr = m.accounts.AddAccountWithCredential(ctx, req.Email, credential, req.Password, req.Proxy)
		}
		if importErr == nil {
			break
		}
		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			m.fail(id, ctx.Err())
			return
		case <-timer.C:
		}
	}
	if importErr != nil {
		m.fail(id, importErr)
		return
	}
	m.update(id, StateCompleted, "Pro subscription verified; account and live quota saved", &account)
}

func (m *Manager) update(id, state, message string, account *store.Account) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.flows[id]
	if f == nil || f.status.State == StateCanceled {
		return
	}
	f.status.State = state
	f.status.Message = message
	f.status.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if account != nil {
		f.status.AccountID = account.ID
		f.status.Balance = account.Balance
	}
}

func (m *Manager) fail(id string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.flows[id]
	if f == nil || f.status.State == StateCanceled {
		return
	}
	message := "Automation failed"
	if err != nil {
		message = strings.TrimSpace(err.Error())
		if len(message) > 300 {
			message = message[:300]
		}
	}
	if errors.Is(err, context.Canceled) && f.status.State == StateCanceled {
		return
	}
	f.status.State = StateFailed
	f.status.Message = message
	f.status.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
}

func validEmail(email string) bool {
	parts := strings.Split(email, "@")
	return len(parts) == 2 && parts[0] != "" && strings.Contains(parts[1], ".")
}

func validPassword(password string) bool {
	if len(password) < 8 {
		return false
	}
	var upper, lower, digit, special bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		case !unicode.IsSpace(r):
			special = true
		}
	}
	return upper && lower && digit && special
}

func terminal(state string) bool {
	return state == StateCompleted || state == StateFailed || state == StateCanceled
}

func newID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}
