package subscription

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/heygen-studio/heygenstudio/internal/mailbridge"
	"github.com/heygen-studio/heygenstudio/internal/store"
)

func TestManagerCompletesPasswordCheckoutAndPersistence(t *testing.T) {
	browser := &fakeBrowser{credential: "browser-access-token"}
	password := &fakePassword{}
	accounts := &fakeAccounts{}
	manager := NewManager(
		fakeMailbox{}, password, accounts,
		fakeBrowserFactory{browser: browser},
	)
	defer manager.Close()

	status, err := manager.Start(StartRequest{
		Email: "user@mail.com", MailPassword: "mail-secret", Password: "Password9!", PromoCode: "THREEMONTHS",
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		status, _ = manager.Get(status.ID)
		if terminal(status.State) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.State != StateCompleted || status.AccountID != 42 || status.Balance != 1000 {
		t.Fatalf("unexpected final status: %+v", status)
	}
	if !password.requested || !password.verified || !password.updated {
		t.Fatalf("password flow incomplete: %+v", password)
	}
	if browser.email != "user@mail.com" || browser.magicURL == "" || browser.promo != "THREEMONTHS" || !browser.waitedPayment {
		t.Fatalf("browser flow incomplete: %+v", browser)
	}
	if !browser.loggedIn {
		t.Fatal("browser password login was not performed")
	}
	if accounts.credential != "browser-access-token" || accounts.password != "Password9!" {
		t.Fatalf("account persistence mismatch: %+v", accounts)
	}
}

func TestManagerFallsBackToPasswordWhenBrowserTokenIsUnavailable(t *testing.T) {
	accounts := &fakeAccounts{}
	manager := NewManager(
		fakeMailbox{}, &fakePassword{}, accounts,
		fakeBrowserFactory{browser: &fakeBrowser{}},
	)
	defer manager.Close()

	status, err := manager.Start(StartRequest{
		Email: "user@mail.com", MailPassword: "mail-secret", Password: "Password9!", PromoCode: "THREEMONTHS",
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		status, _ = manager.Get(status.ID)
		if terminal(status.State) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.State != StateCompleted {
		t.Fatalf("unexpected final status: %+v", status)
	}
	if !accounts.usedPasswordLogin || accounts.password != "Password9!" || accounts.credential != "" {
		t.Fatalf("password fallback mismatch: %+v", accounts)
	}
}

func TestManagerRequiresPromotionCode(t *testing.T) {
	manager := NewManager(fakeMailbox{}, &fakePassword{}, &fakeAccounts{}, fakeBrowserFactory{browser: &fakeBrowser{}})
	defer manager.Close()
	if _, err := manager.Start(StartRequest{Email: "user@mail.com", MailPassword: "mail", Password: "Password9!"}); err == nil {
		t.Fatal("expected missing promotion code error")
	}
}

func TestManagerRequiresStrongHeyGenPassword(t *testing.T) {
	for _, password := range []string{"short1!", "password1!", "PASSWORD1!", "Password!", "Password1"} {
		t.Run(password, func(t *testing.T) {
			manager := NewManager(fakeMailbox{}, &fakePassword{}, &fakeAccounts{}, fakeBrowserFactory{browser: &fakeBrowser{}})
			defer manager.Close()
			_, err := manager.Start(StartRequest{
				Email: "user@mail.com", MailPassword: "mail", Password: password, PromoCode: "THREEMONTHS",
			})
			if err == nil {
				t.Fatal("expected password validation error")
			}
		})
	}
}

type fakeMailbox struct{}

func (fakeMailbox) FindHeyGenLink(context.Context, string, string, time.Time) (mailbridge.LinkResult, error) {
	return mailbridge.LinkResult{URL: "https://auth.heygen.com/magic-web/token"}, nil
}

func (fakeMailbox) FindHeyGenCode(context.Context, string, string, time.Time) (mailbridge.CodeResult, error) {
	return mailbridge.CodeResult{Code: "482913"}, nil
}

type fakePassword struct {
	requested bool
	verified  bool
	updated   bool
}

func (f *fakePassword) RequestPasswordReset(context.Context, string, string) error {
	f.requested = true
	return nil
}

func (f *fakePassword) VerifyPasswordReset(context.Context, string, string, string) error {
	f.verified = true
	return nil
}

func (f *fakePassword) UpdatePassword(context.Context, string, string, string, string) error {
	f.updated = true
	return nil
}

type fakeAccounts struct {
	credential        string
	password          string
	usedPasswordLogin bool
}

func (f *fakeAccounts) AddAccountWithCredential(_ context.Context, _ string, credential, password, _ string) (store.Account, error) {
	f.credential = credential
	f.password = password
	return store.Account{ID: 42, Balance: 1000}, nil
}

func (f *fakeAccounts) AddAccountWithPassword(_ context.Context, _ string, password, _ string) (store.Account, error) {
	f.usedPasswordLogin = true
	f.password = password
	return store.Account{ID: 42, Balance: 1000}, nil
}

type fakeBrowserFactory struct {
	browser *fakeBrowser
}

func (f fakeBrowserFactory) New(context.Context, string) (BrowserFlow, error) {
	return f.browser, nil
}

type fakeBrowser struct {
	mu            sync.Mutex
	email         string
	magicURL      string
	credential    string
	promo         string
	loggedIn      bool
	waitedPayment bool
}

func (f *fakeBrowser) SubmitSignup(_ context.Context, email string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.email = email
	return nil
}

func (*fakeBrowser) WaitSignupSent(context.Context, func(bool)) error { return nil }

func (f *fakeBrowser) OpenMagicLink(_ context.Context, link string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.magicURL = link
	return f.credential, nil
}

func (f *fakeBrowser) LoginWithPassword(context.Context, string, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loggedIn = true
	return nil
}

func (f *fakeBrowser) OpenMonthlyCheckout(_ context.Context, promo string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.promo = promo
	return nil
}

func (f *fakeBrowser) WaitPayment(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waitedPayment = true
	return nil
}

func (*fakeBrowser) Close() error { return nil }
