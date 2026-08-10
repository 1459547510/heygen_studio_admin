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
