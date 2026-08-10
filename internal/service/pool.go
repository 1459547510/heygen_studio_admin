package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/heygen-studio/heygenstudio/internal/heygen"
	"github.com/heygen-studio/heygenstudio/internal/store"
)

const (
	// VideoConcurrencyPerAccount caps concurrent pipelines per API key.
	VideoConcurrencyPerAccount = 2
	// AuthFailCooldown is applied after authentication failures.
	AuthFailCooldown = 5 * time.Minute
	// DepletedBalanceThreshold disables accounts below this balance.
	DepletedBalanceThreshold int64 = 5
	// CreditSafetyMarginPercent is added on top of estimates.
	CreditSafetyMarginPercent int64 = 5
	// DefaultBootstrapCredits used when no model anchor exists.
	DefaultBootstrapCredits int64 = 10
)

// VideoResponse is the Leo/Sub2 compatible success body.
type VideoResponse struct {
	Created  int64                 `json:"created"`
	Data     []VideoResponseItem   `json:"data"`
	Provider VideoResponseProvider `json:"provider"`
}

// VideoResponseItem is one playable video.
type VideoResponseItem struct {
	URL          string `json:"url"`
	MP4URL       string `json:"mp4_url"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
}

// VideoResponseProvider carries billing metadata.
type VideoResponseProvider struct {
	GenerationID     string  `json:"generation_id"`
	UsedAccountID    int64   `json:"used_account_id,omitempty"`
	CreditCost       int64   `json:"credit_cost,omitempty"`
	CreditsPerSecond float64 `json:"credits_per_second,omitempty"`
	Model            string  `json:"model"`
	Resolution       string  `json:"resolution"`
	Duration         int     `json:"duration"`
	AspectRatio      string  `json:"aspect_ratio,omitempty"`
}

// HeyGenPool orchestrates account selection and generation.
type HeyGenPool struct {
	store *store.Store
	api   heygen.Client

	slotMu       sync.Mutex
	slots        map[int64]int
	slotsChanged chan struct{}
}

// NewHeyGenPool wires store + provider client.
func NewHeyGenPool(st *store.Store, client heygen.Client) *HeyGenPool {
	return &HeyGenPool{
		store:        st,
		api:          client,
		slots:        make(map[int64]int),
		slotsChanged: make(chan struct{}),
	}
}

// VideoConcurrencyLimit scales with enabled accounts.
func (p *HeyGenPool) VideoConcurrencyLimit() int {
	if p == nil || p.store == nil {
		return 1
	}
	n, err := p.store.CountActiveAccounts()
	if err != nil || n < 1 {
		return 1
	}
	return n * VideoConcurrencyPerAccount
}

func (p *HeyGenPool) tryAcquireSlot(accountID int64) bool {
	if accountID <= 0 {
		return false
	}
	p.slotMu.Lock()
	defer p.slotMu.Unlock()
	if p.slots == nil {
		p.slots = make(map[int64]int)
	}
	if p.slots[accountID] >= VideoConcurrencyPerAccount {
		return false
	}
	p.slots[accountID]++
	return true
}

func (p *HeyGenPool) releaseSlot(accountID int64) {
	p.slotMu.Lock()
	defer p.slotMu.Unlock()
	if p.slots[accountID] <= 1 {
		delete(p.slots, accountID)
	} else {
		p.slots[accountID]--
	}
	if p.slotsChanged == nil {
		p.slotsChanged = make(chan struct{})
		return
	}
	close(p.slotsChanged)
	p.slotsChanged = make(chan struct{})
}

func (p *HeyGenPool) slotWaiter() <-chan struct{} {
	p.slotMu.Lock()
	defer p.slotMu.Unlock()
	if p.slotsChanged == nil {
		p.slotsChanged = make(chan struct{})
	}
	return p.slotsChanged
}

// GenerateVideo runs the full pipeline with rotation.
func (p *HeyGenPool) GenerateVideo(ctx context.Context, req VideoRequest) (*VideoResponse, error) {
	normalized, err := NormalizeVideoRequest(req)
	if err != nil {
		return nil, err
	}
	estimate := p.estimateCredits(normalized)

	failed := map[int64]struct{}{}
	var lastErr error
	deadline := time.Now().Add(16 * time.Minute)

	for time.Now().Before(deadline) {
		accounts, err := p.store.ListActiveAccountsByAvailableCredits()
		if err != nil {
			return nil, newPublicError(500, "account pool unavailable")
		}
		if len(accounts) == 0 {
			return nil, newPublicError(503, "no active accounts in pool")
		}

		sawBusy := false
		for _, acc := range accounts {
			if _, skip := failed[acc.ID]; skip {
				continue
			}
			// balance=0 usually means never refreshed, not depleted.
			if acc.Balance > 0 && acc.AvailableCredits < estimate {
				continue
			}
			if !p.tryAcquireSlot(acc.ID) {
				sawBusy = true
				continue
			}

			resp, genErr := p.generateOnAccount(ctx, acc, normalized, estimate)
			p.releaseSlot(acc.ID)
			if genErr == nil {
				return resp, nil
			}
			lastErr = genErr
			kind := classifyErr(genErr)
			switch kind {
			case heygen.KindInvalidRequest:
				return nil, mapProviderPublic(genErr, 400)
			case heygen.KindAuth:
				_ = p.store.SetAccountCooldown(acc.ID, time.Now().Add(AuthFailCooldown).Unix(), safeErr(genErr))
				failed[acc.ID] = struct{}{}
			case heygen.KindDepleted:
				_ = p.store.DisableAccount(acc.ID, store.StatusDepleted, "depleted", safeErr(genErr))
				failed[acc.ID] = struct{}{}
			case heygen.KindRateLimit, heygen.KindUnavailable, heygen.KindTimeout, heygen.KindUnknown:
				failed[acc.ID] = struct{}{}
			default:
				failed[acc.ID] = struct{}{}
			}
		}

		if sawBusy {
			select {
			case <-ctx.Done():
				return nil, newPublicError(504, "video generation canceled")
			case <-p.slotWaiter():
				continue
			case <-time.After(500 * time.Millisecond):
				continue
			}
		}

		if lastErr != nil {
			return nil, mapProviderPublic(lastErr, 503)
		}
		return nil, newPublicError(503, "no schedulable accounts with enough credits")
	}
	if lastErr != nil {
		return nil, mapProviderPublic(lastErr, 503)
	}
	return nil, newPublicError(503, "video generation timed out waiting for pool capacity")
}

func (p *HeyGenPool) generateOnAccount(ctx context.Context, acc store.Account, req VideoRequest, estimate int64) (*VideoResponse, error) {
	session, err := p.api.ResolveSession(ctx, acc.ID, acc.Label, acc.APIKey, acc.Password, acc.Proxy)
	if err != nil {
		return nil, err
	}
	// Persist refreshed packed credential (token||cookie) when driver rotated auth.
	if packed := heygen.PackTokenCookie(session.AccessToken, session.SessionCookie); packed != "" && packed != acc.APIKey {
		_ = p.store.UpdateAccountToken(acc.ID, packed, acc.Balance)
		acc.APIKey = packed
	}

	creditsKnown := false
	if bal, balErr := p.api.GetBalance(ctx, session); balErr == nil && bal >= 0 {
		_ = p.store.UpdateAccountBalance(acc.ID, bal)
		acc.Balance = bal
		creditsKnown = true
		if bal < DepletedBalanceThreshold {
			_ = p.store.DisableAccount(acc.ID, store.StatusDepleted, "low credits", "remaining quota below threshold")
			return nil, &heygen.ProviderError{Kind: heygen.KindDepleted, Message: "account quota depleted", Status: 402}
		}
	} else if acc.Balance <= 0 {
		return nil, &heygen.ProviderError{Kind: heygen.KindUnavailable, Message: "account balance unavailable", Status: 503}
	}

	var reservationID int64
	if creditsKnown || acc.Balance > 0 {
		var rerr error
		reservationID, rerr = p.store.TryReserveCredits(acc.ID, estimate, req.Model, req.Resolution)
		if rerr != nil {
			if errors.Is(rerr, store.ErrInsufficientCredits) {
				return nil, &heygen.ProviderError{Kind: heygen.KindDepleted, Message: "insufficient quota", Status: 402}
			}
			return nil, rerr
		}
	}

	balanceBefore := acc.Balance

	createReq := heygen.VideoCreateRequest{
		Prompt:      req.Prompt,
		Model:       req.Model,
		ImageURL:    req.ImageURL,
		EndFrameURL: req.EndFrameURL,
		Resolution:  req.Resolution,
		Duration:    req.Duration,
		AspectRatio: req.AspectRatio,
		Text:        req.Prompt,
	}

	generationID, _, err := p.api.CreateVideo(ctx, session, createReq)
	if err != nil {
		if reservationID > 0 {
			_ = p.store.ReleaseCreditReservation(reservationID)
		}
		_ = p.store.AddGenerationLog(store.GenerationLog{
			AccountID: acc.ID, Model: req.Model, Resolution: req.Resolution, Duration: req.Duration,
			Prompt: req.Prompt, Success: false, ErrorMessage: safeErr(err),
		})
		return nil, err
	}

	result, err := p.api.WaitVideo(ctx, session, generationID)
	if err != nil {
		if reservationID > 0 {
			_ = p.store.SettleCreditReservation(reservationID, generationID, 0)
		}
		_ = p.store.AddGenerationLog(store.GenerationLog{
			ProviderGeneration: generationID, AccountID: acc.ID, Model: req.Model,
			Resolution: req.Resolution, Duration: req.Duration, Prompt: req.Prompt,
			Success: false, ErrorMessage: safeErr(err),
		})
		return nil, err
	}

	cost := result.CreditCost
	if cost <= 0 {
		if bal, balErr := p.api.GetBalance(ctx, session); balErr == nil && bal >= 0 && balanceBefore > bal {
			cost = balanceBefore - bal
			_ = p.store.UpdateAccountBalance(acc.ID, bal)
		}
	} else if bal, balErr := p.api.GetBalance(ctx, session); balErr == nil && bal >= 0 {
		_ = p.store.UpdateAccountBalance(acc.ID, bal)
	} else if cost > 0 {
		newBal := balanceBefore - cost
		if newBal < 0 {
			newBal = 0
		}
		_ = p.store.UpdateAccountBalance(acc.ID, newBal)
	}

	if reservationID > 0 {
		_ = p.store.SettleCreditReservation(reservationID, generationID, cost)
	}
	if cost > 0 {
		_ = p.store.RecordCreditSample(generationID, req.Model, req.Resolution, req.Duration, cost)
	}
	_ = p.store.MarkAccountUsed(acc.ID)

	resolution := result.Resolution
	if resolution == "" {
		resolution = req.Resolution
	}
	duration := result.Duration
	if duration <= 0 {
		duration = req.Duration
	}
	model := result.Model
	if model == "" {
		model = req.Model
	}
	mp4 := strings.TrimSpace(result.MP4URL)
	if mp4 == "" || !isAbsoluteHTTP(mp4) {
		_ = p.store.AddGenerationLog(store.GenerationLog{
			ProviderGeneration: generationID, AccountID: acc.ID, Model: model,
			Resolution: resolution, Duration: duration, Prompt: req.Prompt,
			Success: false, ErrorMessage: "provider returned no downloadable video url",
		})
		return nil, newPublicError(502, "video provider returned no downloadable url")
	}

	cps := 0.0
	if duration > 0 && cost > 0 {
		cps = float64(cost) / float64(duration)
	}
	resp := &VideoResponse{
		Created: time.Now().Unix(),
		Data: []VideoResponseItem{{
			URL:          mp4,
			MP4URL:       mp4,
			ThumbnailURL: result.ThumbnailURL,
		}},
		Provider: VideoResponseProvider{
			GenerationID:     generationID,
			UsedAccountID:    acc.ID,
			CreditCost:       cost,
			CreditsPerSecond: cps,
			Model:            model,
			Resolution:       resolution,
			Duration:         duration,
			AspectRatio:      req.AspectRatio,
		},
	}
	_ = p.store.AddGenerationLog(store.GenerationLog{
		ProviderGeneration: generationID, AccountID: acc.ID, Model: model,
		Resolution: resolution, Duration: duration, Prompt: req.Prompt,
		MP4URL: mp4, CreditCost: cost, Success: true,
	})
	return resp, nil
}

func (p *HeyGenPool) estimateCredits(req VideoRequest) int64 {
	if est, _, err := p.store.EstimateCreditsFromDB(req.Model, req.Resolution, req.Duration); err == nil && est > 0 {
		return withMargin(est)
	}
	if m := LookupVideoModel(req.Model); m != nil {
		if rate, ok := m.BootstrapCreditsPerSecond[req.Resolution]; ok && rate > 0 {
			return withMargin(int64(math.Ceil(rate * float64(req.Duration))))
		}
	}
	return withMargin(DefaultBootstrapCredits)
}

func withMargin(credits int64) int64 {
	if credits <= 0 {
		credits = 1
	}
	return int64(math.Ceil(float64(credits) * (1 + float64(CreditSafetyMarginPercent)/100)))
}

func classifyErr(err error) heygen.ErrorKind {
	var pe *heygen.ProviderError
	if errors.As(err, &pe) && pe != nil {
		return pe.Kind
	}
	return heygen.KindUnknown
}

func mapProviderPublic(err error, fallbackStatus int) error {
	var pe *heygen.ProviderError
	if errors.As(err, &pe) && pe != nil {
		status := pe.Status
		if status < 400 {
			status = fallbackStatus
		}
		msg := pe.Message
		if msg == "" {
			msg = "video provider error"
		}
		if strings.Contains(strings.ToLower(msg), "api key") || strings.Contains(strings.ToLower(msg), "token") {
			msg = "video provider authentication failed"
		}
		return newPublicError(status, msg)
	}
	var pub *PublicError
	if errors.As(err, &pub) {
		return pub
	}
	log.Printf("pool error: %v", err)
	return newPublicError(fallbackStatus, "video provider unavailable")
}

func safeErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if len(msg) > 240 {
		msg = msg[:240]
	}
	return msg
}

func isAbsoluteHTTP(u string) bool {
	u = strings.TrimSpace(strings.ToLower(u))
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

// ImportAPIKey validates (best-effort) and stores a HeyGen API key.
func (p *HeyGenPool) ImportAPIKey(ctx context.Context, label, apiKey, proxy string, balance int64) (store.Account, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return store.Account{}, newPublicError(400, "api_key is required")
	}
	if bal, err := p.api.ValidateCredential(ctx, apiKey, proxy); err == nil && bal >= 0 {
		balance = bal
	} else if err != nil {
		// Still allow import for offline/batch fill, but surface last error later.
		log.Printf("import api key validate: %v", err)
	}
	if balance < 0 {
		balance = 0
	}
	return p.store.UpsertAccountByAPIKey(label, apiKey, proxy, balance)
}

// ImportCredentials stores email+password for web Seedance2 login.
func (p *HeyGenPool) ImportCredentials(email, password, proxy string, balance int64) (store.Account, error) {
	return p.store.ImportCredentials(email, password, proxy, balance)
}

// AddAccountWithPassword logs in and stores access token.
func (p *HeyGenPool) AddAccountWithPassword(ctx context.Context, email, password, proxy string) (store.Account, error) {
	token, bal, err := p.api.LoginEmail(ctx, email, password, proxy)
	if err != nil {
		return store.Account{}, err
	}
	if bal < 0 {
		return store.Account{}, &heygen.ProviderError{Kind: heygen.KindUnavailable, Message: "account quota unavailable after login", Status: 503}
	}
	return p.store.UpsertAccountByEmail(email, token, password, proxy, bal)
}

// AddAccountWithCredential validates and stores a browser-authenticated account.
func (p *HeyGenPool) AddAccountWithCredential(ctx context.Context, email, credential, password, proxy string) (store.Account, error) {
	credential = strings.TrimSpace(credential)
	if credential == "" {
		return store.Account{}, newPublicError(400, "credential is required")
	}
	bal, err := p.api.ValidateCredential(ctx, credential, proxy)
	if err != nil {
		return store.Account{}, err
	}
	if bal < 0 {
		return store.Account{}, &heygen.ProviderError{Kind: heygen.KindUnavailable, Message: "account quota unavailable after browser login", Status: 503}
	}
	return p.store.UpsertAccountByEmail(email, credential, password, proxy, bal)
}

// ReLoginAccount refreshes access token from stored password.
func (p *HeyGenPool) ReLoginAccount(ctx context.Context, id int64) (store.Account, error) {
	acc, err := p.store.GetAccount(id)
	if err != nil {
		return store.Account{}, err
	}
	pass := acc.Password
	if pass == "" {
		pass, err = p.store.GetAccountPassword(id)
		if err != nil || pass == "" {
			return store.Account{}, fmt.Errorf("no stored password for account")
		}
	}
	token, bal, err := p.api.LoginEmail(ctx, acc.Label, pass, acc.Proxy)
	if err != nil {
		return store.Account{}, err
	}
	if bal < 0 {
		bal = acc.Balance
	}
	if err := p.store.UpdateAccountToken(id, token, bal); err != nil {
		return store.Account{}, err
	}
	_ = p.store.SetAccountEnabled(id, true)
	return p.store.GetAccount(id)
}

// ImportAPIKeyOffline stores without live validation.
func (p *HeyGenPool) ImportAPIKeyOffline(label, apiKey, proxy string, balance int64) (store.Account, error) {
	return p.store.ImportAPIKey(label, apiKey, proxy, balance)
}

// RefreshAccountBalances refreshes balances for enabled accounts.
func (p *HeyGenPool) RefreshAccountBalances(ctx context.Context) (updated int, err error) {
	accounts, err := p.store.ListAccounts(false)
	if err != nil {
		return 0, err
	}
	for _, acc := range accounts {
		if !acc.Enabled {
			continue
		}
		session, sErr := p.api.ResolveSession(ctx, acc.ID, acc.Label, acc.APIKey, acc.Password, acc.Proxy)
		if sErr != nil {
			continue
		}
		bal, bErr := p.api.GetBalance(ctx, session)
		if bErr != nil || bal < 0 {
			// mark cooldown on auth failures
			if classifyErr(bErr) == heygen.KindAuth {
				_ = p.store.SetAccountCooldown(acc.ID, time.Now().Add(AuthFailCooldown).Unix(), safeErr(bErr))
			}
			continue
		}
		_ = p.store.UpdateAccountBalance(acc.ID, bal)
		if bal < DepletedBalanceThreshold {
			_ = p.store.DisableAccount(acc.ID, store.StatusDepleted, "low credits", "remaining quota below threshold")
		} else {
			_ = p.store.SetAccountEnabled(acc.ID, true)
		}
		updated++
	}
	return updated, nil
}

// RevalidateAccount re-checks one key's quota.
func (p *HeyGenPool) RevalidateAccount(ctx context.Context, id int64) (store.Account, error) {
	acc, err := p.store.GetAccount(id)
	if err != nil {
		return store.Account{}, err
	}
	session, err := p.api.ResolveSession(ctx, acc.ID, acc.Label, acc.APIKey, acc.Password, acc.Proxy)
	if err != nil {
		return store.Account{}, err
	}
	bal, err := p.api.GetBalance(ctx, session)
	if err != nil {
		return store.Account{}, err
	}
	if bal < 0 {
		return store.Account{}, fmt.Errorf("balance unavailable")
	}
	_ = p.store.UpdateAccountBalance(id, bal)
	if bal < DepletedBalanceThreshold {
		_ = p.store.DisableAccount(id, store.StatusDepleted, "low credits", "remaining quota below threshold")
	} else {
		_ = p.store.SetAccountEnabled(id, true)
	}
	return p.store.GetAccount(id)
}
