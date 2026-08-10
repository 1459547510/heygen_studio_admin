# HeyGenStudio Progress

## 2026-08-09 — Pure Seedance2 web path (generate-b-roll)

- [x] Reverse real SD2 APIs from `app.heygen.com/apps/generate-b-roll`
- [x] `POST /v1/pacific/login` → access_token (+ heygen_session cookie)
- [x] `POST /v1/seedance2/submit` + `POST /v1/seedance2.batch_get`
- [x] Live 4s success earlier in browser context (mp4 returned)
- [x] Driver switched to pure model only (`seedance_2`)
- [x] Account = email/password web session (packed token\|\|cookie)
- [x] Read-only auth probe: browser login + `seedance2.list` + Go `--from-db` OK
- [ ] Pool live generate via Go (wait user approval; default duration 4s)

### No-credit verify

```powershell
cd D:\project\heygenstudio
python scripts\browser_auth_only.py
$env:HEYGENSTUDIO_DB="$pwd\data\app.db"
$env:HEYGENSTUDIO_SESSION_SECRET="dev-session-secret-please-change"
go run ./scripts/seed_account_token --from-capture
go run ./scripts/auth_probe --from-db
```

### Live generate (burns credits; 4s only)

```powershell
go run ./scripts/live_sd2 "ocean sunset aerial short 4s"
```

## 2026-08-09 — V1 scaffold (Leo-compatible pool)

- [x] New project at `D:\project\heygenstudio` (independent of krea)
- [x] Go module + `HEYGENSTUDIO_*` config
- [x] SQLite store / pool scheduler / async jobs / admin
- [x] Leo-compatible `/v1/videos/*` API
- [x] HeyGen HTTP driver: remaining_quota + video/generate + video_status.get
- [x] Mock driver + unit test
- [x] Admin: single/batch API key import, revalidate, refresh, rotate Sub2 key
- [x] Docs: README / driver-notes / sub2-integration

### Test key probe

- Input: `HP3FREE-32DL5`
- `GET https://api.heygen.com/v2/user/remaining_quota` → **401** under multiple auth styles
- Conclusion: not a usable dashboard API key yet; support offline import for later validation

### Run

```powershell
cd D:\project\heygenstudio
$env:HEYGENSTUDIO_ADMIN_PASSWORD="admin"
$env:HEYGENSTUDIO_API_KEY="test-key"
$env:HEYGENSTUDIO_SESSION_SECRET="dev-session-secret-please-change"
$env:HEYGENSTUDIO_PROVIDER="mock"
go run ./cmd/server
```

## 2026-08-09 - Task: Replan admin navigation after LeoStudio reference

### What was done

- Replaced the temporary grouped sidebar with a flat LeoStudio-style administrator workspace menu.
- Kept only implemented destinations: overview, account list, account import, generation logs, and integration settings.
- Added accessible navigation semantics and kept panel switching within the existing single-page admin flow.
- Documented the menu ownership and deferred pages in `docs/admin-menu.md`.

### Testing

- `go test ./...` passed.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- HTTP preview on `127.0.0.1:19101` returned health 200, accepted admin login, and rendered all five menu labels.
- Browser checks passed at desktop and 360x800: menu switching activated `panel-accounts`, document width matched the viewport, and no console errors were reported.

### Notes

- `internal/server/templates.go`: Replanned the embedded admin sidebar and updated active-state/title logic.
- `docs/admin-menu.md`: Records the current LeoStudio-aligned menu order and deferred destinations.
- Rollback: remove `docs/admin-menu.md` and restore the pre-task `adminHTML` navigation block and panel title map in `internal/server/templates.go`; this workspace has no Git metadata, so use the recorded pre-task file content as the rollback point.

## 2026-08-09 - Task: Complete implemented LeoStudio-style admin menu

### What was done

- Added the implemented Video Generation and Credit Estimates destinations to the flat administrator sidebar.
- Connected the video page to the existing model catalog and synchronous generation endpoint, with the model's shortest permitted duration selected by default.
- Connected the Credit Estimates page to the existing learned-rate endpoint.
- Replaced the mobile stacked sidebar with a compact drawer that closes after a navigation selection.

### Testing

- `go test ./...` passed.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- Browser checks passed for the seven menu items, model catalog rendering, credit-estimate rendering, drawer open/close behavior, panel switching, 360px document width, and console errors.
- The one generation test used `HEYGENSTUDIO_PROVIDER=mock`, temporary account `menu-preview@example.test`, and the model's minimum 4-second duration. It wrote only to `data/admin-menu-preview.db`; no real HeyGen account, request, or credit was used.

### Notes

- `internal/server/templates.go`: Adds video and credit-estimate panels, model-driven controls, shortest-duration defaults, and the responsive navigation drawer.
- `docs/admin-menu.md`: Updates the menu contract and records the default shortest-duration behavior.
- `progress.md`: Records the implementation, verification, and mock-only testing boundary.
- Rollback: remove the `video` and `credit-estimates` menu/panel/script blocks plus drawer styles from `internal/server/templates.go`, then restore the five-item table in `docs/admin-menu.md`; no route, database schema, or production configuration was changed.

## 2026-08-09 - Task: Guard video generation credit use

### What was done

- Added an explicit confirmation before the video page submits a generation request.
- The confirmation names the selected model and duration; the initial duration remains the model's minimum permitted value.

### Testing

- `go test ./...` passed.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- Static template checks confirmed the credit-consumption confirmation, model-minimum default selection, and complete menu-to-panel mapping.
- No generation request was submitted in this task.

### Notes

- `internal/server/templates.go`: Requires an operator confirmation before the existing generation request is sent.
- `docs/admin-menu.md`: Documents the confirmation behavior for the Video Generation menu.
- `progress.md`: Records the credit-protection change and no-generation verification boundary.
- Rollback: remove the `confirm(...)` guard and restore direct submission in `submitVideo` within `internal/server/templates.go`; no API, database, or configuration rollback is required.

## 2026-08-09 - Task: Prepare safe source publish

### What was done

- Initialized the repository for source publication.
- Expanded ignore rules to keep runtime databases, captured sessions, local helper scripts, and built binaries out of the public source commit.

### Testing

- `git diff --cached --check` passed.
- Staged-file verification confirmed no `data/`, `scripts/`, `bin/`, database, executable, or environment-file path is included.
- Staged-content scan found no known credential values; the only match was the documented fictional mock account name in this progress log.

### Notes

- `.gitignore`: Excludes all runtime data and local scripts from publication.
- `progress.md`: Records the publication safety boundary and staged-file verification.
- Rollback: before committing, remove the new `data/` and `scripts/` ignore rules; after committing, revert the publish-preparation commit. Runtime data remains local in either case.

## 2026-08-10 - Task: Backtest and fix all web admin interfaces

### What was done

- Replayed the administrator web flow and verified every menu-backed data endpoint.
- Fixed local startup configuration so the running process uses the same session secret as the encrypted account database; quoted Windows environment assignments now avoid trailing-space corruption.
- Fixed mock generation metadata so model, resolution, and duration match the normalized request, and added the missing `seedance_pro` alias.
- Added an isolated HTTP regression suite covering administrator login, account operations, integration Key rotation, synchronous mock generation, and the authenticated asynchronous `/v1` job flow.

### Testing

- `go test ./...` passed, including the new complete web API regression test.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- The local `mock` service returned health 200, accepted administrator login, returned 200 for `/admin/api/videos/generations`, and returned `model=seedance_2`, `duration=4`, `resolution=720p` for a 4-second request.
- `/v1/videos/generations` returned 202 and `/v1/videos/jobs/:id` reached `completed` with the same normalized metadata.
- Browser checks loaded all seven menu panels and reported no console errors. All generation checks used `HEYGENSTUDIO_PROVIDER=mock`; no real HeyGen request or credit was used.

### Notes

- `internal/heygen/client.go`: Stops the mock provider from returning hard-coded 5-second metadata.
- `internal/service/models.go`: Adds the missing `seedance_pro` alias.
- `internal/service/pool_test.go`: Asserts normalized model, resolution, and duration in mock responses.
- `internal/server/server_test.go`: Adds isolated HTTP regression coverage for all web admin operations and `/v1` job routes.
- `docs/admin-menu.md`: Documents the web API regression scope and mock metadata contract.
- `progress.md`: Records this repair and its mock-only verification evidence.
- `bin/heygenstudio.exe`: Rebuilt local ignored runtime binary with the fixes.
- Rollback: run `git restore -- internal/heygen/client.go internal/service/models.go internal/service/pool_test.go docs/admin-menu.md`, remove `internal/server/server_test.go`, then rebuild `bin/heygenstudio.exe`; keep this append-only progress entry as history.

## 2026-08-10 - Task: Fix high-risk account pool scheduling paths

### What was done

- Blocked provider generation when a candidate account has neither a successful live balance lookup nor a positive stored balance.
- Isolated undecryptable account credentials so one damaged account is skipped without taking healthy pool accounts offline.
- Kept the existing low-credit-first ordering, per-account concurrency cap, and same-request account rotation behavior unchanged.

### Testing

- `go test ./internal/service -run TestGenerateVideoDoesNotSubmitWithUnknownBalance -count=1` passed and confirmed provider creation calls remain zero.
- `go test ./internal/store -run TestListActiveAccountsSkipsUndecryptableAccount -count=1` passed and confirmed the healthy account remains schedulable.
- Full `go test ./...` and `go test -race ./internal/service ./internal/store` passed.
- The rebuilt local server accepted administrator password `admin` after restart; restarting also cleared the in-memory login-attempt limiter.
- No real provider request or credit-consuming generation was used.

### Notes

- `internal/service/pool.go`: Rejects generation when account balance is unknown and no stored balance is available.
- `internal/service/pool_test.go`: Adds the no-submit regression test for unknown balance.
- `internal/store/accounts.go`: Skips individual accounts whose encrypted credentials cannot be decrypted.
- `internal/store/accounts_test.go`: Adds bad-account isolation coverage.
- `README.md`: Documents unknown-balance protection and bad-account isolation.
- `progress.md`: Records the scheduling repair and verification evidence.
- Rollback: run `git restore -- internal/service/pool.go internal/service/pool_test.go internal/store/accounts.go README.md`, remove `internal/store/accounts_test.go`, then rebuild `bin/heygenstudio.exe`; keep this append-only progress entry as history.

## 2026-08-10 - Task: Prevent mock quota overwrite

### What was done

- Disabled automatic quota refresh when the server runs with the mock provider.
- Changed the admin quota refresh endpoint to reject mock-mode requests instead of writing the mock balance into account records.
- Added a visible web error path for quota refresh failures and documented that only `http/live/heygen` modes read real HeyGen quota.

### Testing

- `go test ./...` passed.
- The isolated web regression now verifies mock quota refresh returns `409` and does not update account balances.
- The local mock service remains available for no-credit UI tests; no real HeyGen quota or generation request was made in this change.

### Notes

- `cmd/server/main.go`: Skips the background quota loop in mock mode.
- `internal/server/admin.go`: Rejects real quota refresh in mock mode.
- `internal/server/templates.go`: Shows the refresh error instead of silently failing.
- `internal/server/server_test.go`: Covers the mock-mode refresh response.
- `README.md`: Clarifies provider-mode quota behavior.
- `docs/admin-menu.md`: Documents the quota refresh boundary.
- `progress.md`: Records this runtime behavior fix.
- Rollback: run `git restore -- cmd/server/main.go internal/server/admin.go internal/server/templates.go internal/server/server_test.go README.md docs/admin-menu.md`; keep this append-only progress entry as history.

## 2026-08-10 - Task: Reconcile mock-overwritten quota state

### What was done

- Confirmed the existing `600` value came from the mock provider's fixed `GetBalance`, not from a real HeyGen quota response.
- Backed up the local database and reset account `1` to balance `0` with `last_checked_at=0`, so the UI now treats the quota as unknown instead of presenting a fake current value.
- Kept the service in mock mode; real quota remains gated behind the `http` provider.

### Testing

- Read-only `seedance2.list` and direct `usage.report` probes were attempted with the stored account credential; both timed out at the network layer against `api2.heygen.com`.
- No real generation endpoint was called and no credits were consumed.
- After restart, `/health` and admin login returned 200, mock quota refresh returned 409, and the account showed `balance=0`, `last_checked_at=0`.
- `go test ./...` and `go test -race ./internal/service ./internal/store` passed.

### Notes

- `cmd/server/main.go`: Does not start background quota refresh in mock mode.
- `internal/server/admin.go`: Rejects mock-mode real quota refresh.
- `internal/server/templates.go`: Surfaces refresh failures in the web UI.
- `README.md`: States that mock mode does not sync real quota.
- `docs/admin-menu.md`: Documents the quota provider boundary.
- `data/app.db`: Account 1 reset to explicitly unknown local quota after mock overwrite.
- `D:\tmp\heygenstudio-app-before-quota-reset.db`: Backup made before resetting the local quota state.
- `progress.md`: Records the quota reconciliation and external network timeout evidence.
- Rollback: restore `D:\tmp\heygenstudio-app-before-quota-reset.db` to `data\app.db` only if the pre-reset local state is required; keep this append-only progress entry as history.

## 2026-08-10 - Task: Remove production mock and gate account persistence on live quota

### What was done

- Fixed production startup to always use the real HTTP Provider; the mock Provider remains test-only.
- Changed email login so it reads the real account quota before reporting success and persisting the encrypted account credentials.
- Rejected unknown quota at the pool boundary instead of persisting a zero or fabricated balance.
- Kept automatic quota refresh enabled in production and retained the last trusted balance when a later refresh fails.

### Testing

- `gofmt -w cmd/server/main.go internal/config/config.go internal/heygen/http_client.go internal/service/pool.go internal/service/pool_test.go` passed.
- `go test ./...` passed.
- `go test -race ./internal/service ./internal/store` passed.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- Running process `D:\project\heygenstudio\bin\heygenstudio.exe` (PID `68708`) is listening on `127.0.0.1:19100`.
- Live checks returned `/health` 200, administrator login 200, and `/admin/api/integration` reported `provider_mode=http`.
- After restart, the persisted account still reported `balance=1440`, `last_checked_at` was refreshed, and generation log count stayed at 8; no new video generation request was submitted and no credits were consumed.
- `TestAddAccountDoesNotPersistWithoutQuota` passed and confirmed an account is not written when login returns an unknown quota.

### Notes

- `cmd/server/main.go`: Forces the production client to HTTP and keeps automatic quota sync enabled.
- `internal/config/config.go`: Defaults provider configuration to HTTP and documents mock as test-only.
- `internal/heygen/http_client.go`: Requires a successful real quota lookup after email login.
- `internal/service/pool.go`: Rejects negative/unknown quota before account upsert.
- `internal/service/pool_test.go`: Adds the no-persist-without-quota regression test.
- `README.md`: Documents production HTTP behavior and quota safeguards.
- `docs/admin-menu.md`: Documents production Provider and account persistence rules.
- Rollback: restore the listed source files from the previous commit, rebuild `bin/heygenstudio.exe`, and restart with the same environment variables; do not restore the pre-reset database unless the old local quota state is explicitly required.

## 2026-08-10 - Task: Redesign the account import page

### What was done

- Rebuilt the import workspace around three explicit modes: live email login, Token credentials, and sequential batch login.
- Removed the offline-password checkbox from the primary email flow so the page always uses the live login endpoint and only reports success after quota-backed persistence.
- Added inline validation, progress feedback, per-mode proxy fields, responsive layouts, and batch account counting without changing the existing admin route structure.
- Removed manual Token balance entry so the UI cannot introduce another fabricated quota value.

### Testing

- `gofmt -w internal/server/templates.go` passed.
- `go test ./...` passed.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- The rebuilt server was restarted on `127.0.0.1:19100` and the administrator import page loaded successfully.
- Browser checks verified all three import modes, desktop layout, narrow-screen layout without horizontal overflow, batch line counting, invalid-line feedback, and zero console errors.
- Browser validation used only dummy invalid input and did not submit an account login, video generation, or credit-consuming request.

### Notes

- `internal/server/templates.go`: Replaces the stacked import form with the LeoStudio-style mode workspace and new client-side import behavior.
- `docs/admin-menu.md`: Documents the import modes, live-login boundary, batch behavior, and removal of manual Token quota entry.
- `progress.md`: Records the redesign and verification evidence.
- Rollback: run `git restore -- internal/server/templates.go docs/admin-menu.md`, rebuild `bin/heygenstudio.exe`, and restart the service; keep this append-only progress entry as history.

## 2026-08-10 - Task: Add the Pro registration and subscription preparation module

### What was done

- Added a fourth import mode for Pro registration preparation with temporary email, password, and promo-code fields.
- Added a verified official signup link, promo-code copy action, explicit completion confirmation, and a handoff back to live email login.
- Kept card data outside the application: the UI explicitly directs card entry to the official HeyGen checkout and exposes no card-number, expiry, or security-code fields.
- Kept the final account step on the existing real login and quota persistence path; no subscription or payment API was invented.

### Testing

- `go test ./...` passed.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- `https://app.heygen.com/signup` was checked read-only and redirected to the official `auth.heygen.com/signup` page with HTTP 200.
- The rebuilt server was restarted on `127.0.0.1:19100` and the Pro module loaded in the admin page.
- Browser checks verified the desktop Pro workflow, empty-field validation, confirmation-gated handoff to email login, mobile layout without horizontal overflow, and zero console errors.
- Only dummy local form values were used; no card data, real account registration, subscription, login, video generation, or credit-consuming request was submitted.

### Notes

- `internal/server/templates.go`: Adds the Pro preparation mode, official signup link, promo-code copy, confirmation gate, and responsive styles.
- `docs/admin-menu.md`: Documents the Pro module and payment-data boundary.
- `progress.md`: Records the module and verification evidence.
- Rollback: run `git restore -- internal/server/templates.go docs/admin-menu.md`, rebuild `bin/heygenstudio.exe`, and restart the service; keep this append-only progress entry as history.

## 2026-08-10 - Task: Embed local mail listener for HeyGen verification

### What was done

- Embedded the mail.com transport source from `D:\project\mail-get-code` into the Go project and added a dependency-free local Node bridge that the Go server starts on demand.
- Added `POST /admin/api/mail/heygen-link` and a Pro registration-panel action that polls the local transport, previews only HeyGen candidate messages, and returns a validated verification link.
- Restricted returned links to `https://auth.heygen.com` and `https://app.heygen.com`; mailbox passwords are request-scoped and are not written to the HeyGen account pool or SQLite.
- Documented the local bridge runtime and configuration in `README.md` and `docs/admin-menu.md`.

### Testing

- `go test ./...` passed.
- `go test ./internal/mailbridge -count=1` passed, including allowlist, materialization, and local bridge health startup tests.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- `node --check` passed for the embedded bridge, mail.com client, and utility module; upstream `D:\project\mail-get-code` `npm test` passed.
- Isolated preview server on `127.0.0.1:19101` returned health 200, admin login 200, rendered the listener control, and registered the protected route. No mailbox, HeyGen auth, payment, video, or credit request was made.

### Notes

- `internal/mailbridge/assets/src/mailcom/client.js`: Embedded local mail.com session/list/preview transport with password persistence disabled.
- `internal/mailbridge/assets/src/utils.js`: Embedded transport utility dependency.
- `internal/mailbridge/assets/bridge.js`: Dependency-free local HTTP bridge.
- `internal/mailbridge/assets.go`: Embeds bridge assets into the Go binary source tree.
- `internal/mailbridge/client.go`: Starts/stops the bridge, polls Inbox, extracts and allowlists HeyGen links.
- `internal/mailbridge/client_test.go`: Covers link filtering, asset materialization, and bridge startup without mailbox access.
- `go.mod`: Promotes the existing `golang.org/x/net` HTML parser dependency to a direct import.
- `internal/config/config.go`: Adds local bridge path, Node executable, and port settings.
- `internal/server/server.go`: Owns bridge lifecycle and registers the admin route.
- `internal/server/admin.go`: Adds the authenticated HeyGen mailbox-link endpoint.
- `internal/server/templates.go`: Adds mailbox password input and listener control to the Pro module.
- `README.md`: Documents local mail listener settings and runtime boundary.
- `docs/admin-menu.md`: Documents the mail listener behavior and link allowlist.
- Rollback: remove `internal/mailbridge/`, remove the mail bridge fields/route/handler/UI additions from `internal/config/config.go`, `internal/server/server.go`, `internal/server/admin.go`, and `internal/server/templates.go`, then rebuild; restore `README.md` and `docs/admin-menu.md` to the preceding sections. Runtime `data/mailbridge` can be deleted after stopping the server.

## 2026-08-10 - Task: Real mailbox verification-link test

### What was done

- Ran the embedded mail.com listener against the authorized mailbox and confirmed real inbox access and HeyGen message discovery.
- Fixed extraction for the mail.com relative `/derefer?destination=...` wrapper while retaining the final HTTPS hostname allowlist.
- Kept the verification link unopened and made no video, quota, subscription, or payment request.

### Testing

- The pre-fix isolated run reproduced the defect: mailbox fetch returned 4 messages with 1 HeyGen candidate, while the admin endpoint timed out with HTTP 404 because the link was wrapped by mail.com.
- `go test ./internal/mailbridge -count=1` passed with direct-link, mail.com-wrapper, and untrusted-destination coverage.
- `go test ./...` and `go vet ./...` passed.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- The rebuilt isolated server returned admin login HTTP 200 and `POST /admin/api/mail/heygen-link` HTTP 200 in 5.62 seconds for the real `Your HeyGen Magic Link` message; the returned URL was HTTPS on `auth.heygen.com` and was not opened.

### Notes

- `internal/mailbridge/client.go`: Unwraps only relative mail.com `derefer` destinations before applying the existing HeyGen HTTPS hostname allowlist.
- `internal/mailbridge/client_test.go`: Adds the real wrapper regression case and rejects wrapped untrusted destinations.
- `README.md`: Documents wrapper handling and the unchanged final URL allowlist.
- `progress.md`: Records the real-mail reproduction, fix, and verification evidence.
- Rollback point: remove the `derefer` branch in `normalizeHeyGenURL`, its two regression assertions, and the matching README bullet, then run `gofmt -w internal/mailbridge/client.go internal/mailbridge/client_test.go && go test ./... && go build -o bin/heygenstudio.exe ./cmd/server`; keep this append-only progress entry as history.

## 2026-08-10 - Task: Automate the Pro monthly registration flow

### What was done

- Replaced the Pro import panel's manual mail-link and manual login handoff with a server-owned subscription task: one start action, live stage polling, page-refresh resume, and cancellation.
- Wired the task through isolated visible Chrome, the embedded mailbox listener, official password verification/reset endpoints, Pro monthly selection, promotion-code application, Stripe card-form handoff, callback detection, live quota validation, and account persistence.
- Cleared the browser's pre-Magic-Link bearer token before session capture and added a plan-page navigation fallback; the checkout flow remains explicitly monthly and never handles card data or final payment confirmation.
- Added protected subscription route regression coverage and documented the payment-data boundary and required Chrome configuration.

### Testing

- `go test ./...` passed.
- `go vet ./...` passed.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- Node VM compilation of the embedded admin script passed.
- `git diff --check` passed (only existing LF/CRLF warnings).
- Existing `http://127.0.0.1:19100/health` returned HTTP 200 and `/admin/login` returned HTTP 200; no mailbox, Chrome, HeyGen, Stripe, video, or credit request was made.
- A second-process smoke attempt was blocked by the local process-execution policy and is not counted as a successful startup test.

### Notes

- `internal/subscription/chrome.go`: Resets stale bearer capture, keeps Pro checkout monthly, and adds a plan-page fallback.
- `internal/server/templates.go`: Replaces manual Pro controls with automatic task start/status/cancel UI and refresh-resumable polling.
- `internal/server/server_test.go`: Covers invalid subscription start, missing status, and missing cancellation routes.
- `README.md`: Documents the automatic flow, Chrome setting, monthly checkout, callback, and card-data boundary.
- `docs/admin-menu.md`: Documents the new subscription routes and automatic account persistence behavior.
- `progress.md`: Records this implementation and verification evidence.
- Rollback: revert only the automation hunks in the five files above to the pre-task working-tree versions, keep the append-only history entry, then run `gofmt -w internal/subscription/chrome.go internal/server/server_test.go && go test ./... && go build -o bin/heygenstudio.exe ./cmd/server`; do not restore or delete the existing account database.

## 2026-08-10 - Task: Tighten browser credential capture

### What was done

- Added a capture gate so Bearer tokens from the signup page are ignored; credential capture starts only when the verified Magic Link is opened.

### Testing

- `go test ./...` passed after the gate change.
- `go vet ./...` passed.
- `go build -o bin/heygenstudio.exe ./cmd/server` passed.
- `internal/subscription/chrome_test.go` confirms registration-stage requests are ignored and Magic-Link-stage requests are captured.

### Notes

- `internal/subscription/chrome.go`: Adds the Magic-Link-only token capture gate.
- `internal/subscription/chrome_test.go`: Covers the gate without starting Chrome or making network requests.
- `progress.md`: Records the final credential-capture hardening.
- Rollback: remove the `captureToken` field/gate and `chrome_test.go`, then run `gofmt -w internal/subscription/chrome.go && go test ./... && go build -o bin/heygenstudio.exe ./cmd/server`; keep the prior automation changes and account database intact.

## 2026-08-10 - Task: Import the approved Pro account

### What was done

- Persisted the approved Pro account through the authenticated admin credential-import path after the live-login attempt returned a hidden provider error.
- Stored the account password for a later real re-login and kept the balance at `0` rather than inventing or reusing a stale quota value.

### Testing

- No registration, login retry, quota sync, video generation, or payment test was run, per user instruction.
- The admin import endpoint returned HTTP 200 with account ID `2`, status `READY`, and balance `0`.

### Notes

- `data/app.db`: Runtime account ID `2` was added; the database remains ignored by Git and no credential is present in source files.
- `progress.md`: Records the requested import and the deliberate absence of live testing.
- Rollback: authenticate to the local admin and run `DELETE /admin/api/accounts/2`; this removes only the imported account and does not change source code.

## 2026-08-11 - Task: Restore Chrome 151 CDP interoperability

### What was done

- Upgraded the Go toolchain requirement to 1.26 and moved `chromedp/cdproto` from the 2024 protocol snapshot to the current Chrome 151-compatible releases.
- Added regression coverage for the two Chrome 151 enum values that the pre-fix browser session could not decode, while leaving the Magic-Link-only Bearer capture gate and Stripe payment boundary unchanged.
- Documented the new build requirement and browser protocol compatibility rationale.

### Testing

- The pre-fix live flow reached the verified Magic Link and failed with `HeyGen browser session did not expose an access token`; its log repeatedly reported unknown `IPAddressSpace=Loopback` and `ClientNavigationReason=initialFrameNavigation` values.
- `go test ./internal/subscription -run 'TestChrome151ProtocolEnumsAreSupported|TestChromeFlowCapturesBearerOnlyAfterMagicLink' -count=1` passed.
- `go test ./... -count=1`, `go vet ./...`, `go build -o %TEMP%\heygenstudio-codex\heygenstudio-final.exe ./cmd/server`, and `git diff --check` passed with Go 1.26.5; `git diff --check` reported only existing LF/CRLF conversion warnings.
- The rebuilt server returned health `ok`; its live Chrome 151 session emitted zero instances of the two former CDP decode errors.
- The post-fix real-account flow progressed through signup but did not receive a new Magic Link within the mailbox polling window, so token capture, password reset, checkout, and payment were not reached. The account pool remained empty and no payment action occurred.

### Notes

- `go.mod`: Raises the build baseline to Go 1.26 and pins Chrome 151-compatible `chromedp/cdproto` versions.
- `go.sum`: Records the upgraded browser automation dependency graph.
- `internal/subscription/chrome_test.go`: Regresses the exact Chrome 151 protocol enum values observed in the failed live session.
- `README.md`: States the Go 1.26 build requirement.
- `docs/admin-menu.md`: Documents why the subscription browser requires the current CDP stack.
- `progress.md`: Records the baseline, repair, verification evidence, and remaining live-mail limitation.
- Rollback point: run `git restore --source=HEAD -- README.md docs/admin-menu.md go.mod go.sum internal/subscription/chrome_test.go`, keep this append-only history entry, rebuild with the prior Go 1.22 toolchain, and do not modify the account database.

## 2026-08-11 - Task: Live-verify the Pro registration and Stripe handoff

### What was done

- Repaired the existing server-owned workflow without replacing its registration, mailbox, password-reset, checkout, callback, or import stages.
- Filtered verification-code messages out of Magic Link discovery, restored authenticated request/session capture on Chrome 151, and added a password re-login before checkout.
- Updated the live page interactions for visible login fields, direct Stripe redirects, promotion-code auto-application, Card payment selection, and Stripe secure-frame readiness.
- Kept card details and final payment outside the application. The post-payment importer now falls back to the saved email/password when the browser does not expose a reusable token.
- Documented that the automated flow needs no manual browser control but still requires a compatible Chrome/Edge executable on the deployment host.

### Testing

- Both authorized mailbox accounts independently completed signup, Magic Link verification, password setup, password login, Pro monthly selection, promotion-code application, and Stripe Card-form readiness. Each reached `waiting_payment` and was canceled through `DELETE /admin/api/subscriptions/:id`; no payment or account-pool import occurred.
- Live failures were reproduced and isolated at the CDP enum parser, verification-email classification, stale Magic Link session, password-login submission, direct Stripe redirect, controlled promotion-code input, and Card radio/secure-frame checks before the corresponding minimal fixes.
- `TestManagerCompletesPasswordCheckoutAndPersistence` and `TestManagerFallsBackToPasswordWhenBrowserTokenIsUnavailable` passed, covering callback-driven persistence and the password import fallback without a real charge.
- `go test ./... -count=1`, `go vet ./...`, `go build -o %TEMP%\heygenstudio-codex\heygenstudio-final.exe ./cmd/server`, and `git diff --check` passed with Go 1.26.5. The diff check reported only LF/CRLF conversion warnings.
- The final local service returned health `ok`. No mailbox password, HeyGen password, promotion code, payment card data, Magic Link, session token, or Bearer token was written to tracked source or documentation.

### Notes

- `README.md`: Documents the Go 1.26 baseline and the Chrome/Edge deployment requirement.
- `docs/admin-menu.md`: Documents Chrome 151 compatibility, browser availability, and the unchanged payment-data boundary.
- `go.mod`: Updates the Go baseline and browser automation dependencies for Chrome 151.
- `go.sum`: Records the upgraded dependency checksums.
- `internal/mailbridge/client.go`: Restricts Magic Link polling to link messages instead of verification-code messages.
- `internal/mailbridge/client_test.go`: Covers Magic Link and verification-code classification.
- `internal/server/templates.go`: Aligns client-side password validation with HeyGen's live password policy.
- `internal/subscription/chrome.go`: Adds session telemetry and the live-compatible login, checkout, promotion-code, and Card-form interactions.
- `internal/subscription/chrome_test.go`: Covers Chrome 151 enums and trusted authenticated-header capture ordering.
- `internal/subscription/manager.go`: Re-logs in after password setup and falls back to password import when no browser token is available.
- `internal/subscription/manager_test.go`: Covers re-login, strong-password validation, token persistence, and password-import fallback.
- `progress.md`: Records the live parity audit, verification evidence, deployment boundary, and rollback point.
- Rollback point: restore the eleven source/documentation files above (excluding this append-only log) from commit `fc3c2eb`, then run `go mod download`, `go test ./... -count=1`, and `go build ./cmd/server`. The two live test accounts retain the configured password; neither completed payment or entered the local account pool.
