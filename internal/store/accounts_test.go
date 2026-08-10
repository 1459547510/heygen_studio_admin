package store

import (
	"path/filepath"
	"testing"
)

func TestListActiveAccountsSkipsUndecryptableAccount(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetCredentialKey("accounts-test-session-secret"); err != nil {
		t.Fatal(err)
	}

	healthy, err := st.ImportCredentials("healthy@example.test", "healthy-pass", "", 600)
	if err != nil {
		t.Fatal(err)
	}
	broken, err := st.ImportCredentials("broken@example.test", "broken-pass", "", 600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("UPDATE accounts SET password_ciphertext=? WHERE id=?", "not-valid-ciphertext", broken.ID); err != nil {
		t.Fatal(err)
	}

	accounts, err := st.ListActiveAccountsByAvailableCredits()
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].ID != healthy.ID {
		t.Fatalf("expected only healthy account, got %#v", accounts)
	}
}
