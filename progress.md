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
