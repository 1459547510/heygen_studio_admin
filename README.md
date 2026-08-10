# HeyGenStudio

HeyGen 号池中间层（**纯模型 Seedance 2**，网页 `generate-b-roll` 同款接口），对标 LeoStudio / KreaStudio，专供 **Sub2API** 对接。

- 内部：邮箱密码登录拿 `access_token`（可带 `heygen_session`）、额度预留、低额度优先、并发槽、异步队列
- 上游：`POST /v1/seedance2/submit` + `POST /v1/seedance2.batch_get`（`api2.heygen.com`）
- 对外：Leo 兼容 `/v1/videos/*`（Sub2 可用 `platform=leo`）
- 后台：邮箱密码导入/登录、启停、校验、生成日志

## 快速启动

```powershell
cd D:\project\heygenstudio

go mod tidy

$env:HEYGENSTUDIO_ADMIN_PASSWORD = "change-me-admin"
$env:HEYGENSTUDIO_API_KEY = "change-me-api-key"
$env:HEYGENSTUDIO_SESSION_SECRET = "change-me-long-random-secret"
$env:HEYGENSTUDIO_PROVIDER = "http"   # production is always HTTP; mock is test-only

go run ./cmd/server
```

- Health: `http://127.0.0.1:19100/health`
- Admin: `http://127.0.0.1:19100/admin`
- API Base（给 Sub2）: `http://127.0.0.1:19100/v1`

## 环境变量

| 变量 | 默认 | 说明 |
|------|------|------|
| `HEYGENSTUDIO_HOST` | `127.0.0.1` | 监听地址 |
| `HEYGENSTUDIO_PORT` | `19100` | 端口（避开 Leo 18000 / Krea 19000） |
| `HEYGENSTUDIO_DB` | `./data/app.db` | SQLite |
| `HEYGENSTUDIO_ADMIN_PASSWORD` | 必填 | 后台密码 |
| `HEYGENSTUDIO_API_KEY` | 必填 | Sub2 Bearer Key |
| `HEYGENSTUDIO_SESSION_SECRET` | 必填 | 会话签名 + 凭据加密 |
| `HEYGENSTUDIO_API_KEY_ENV_FILE` | 空 | 可热轮换 Key 文件 |
| `HEYGENSTUDIO_PROVIDER` | `http` | 生产启动固定走真实网页 Seedance2；mock 仅用于隔离测试 |

## Sub2API 对接

1. 分组平台选 `Leo`，开启视频生成
2. 创建账号：类型 `API Key`
3. Base URL：`http://127.0.0.1:19100/v1`
4. API Key：与 `HEYGENSTUDIO_API_KEY` 相同
5. 模型映射示例：

```text
seedance_2 -> seedance_2
sd2 -> seedance_2
```

6. 连接测试应请求 `/health` 成功

## 对外接口

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/health` | 探活（公开） |
| POST | `/v1/videos/generations` | 同步生成 |
| POST | `/v1/videos/generations` + `Prefer: respond-async` | 异步 202，`job_id` 为整数 |
| GET | `/v1/videos/jobs/:id` | 查任务 |
| DELETE | `/v1/videos/jobs/:id` | 取消 pending |
| GET | `/v1/models` | 模型列表 |

鉴权：`Authorization: Bearer <HEYGENSTUDIO_API_KEY>`

### 同步示例

```bash
curl -X POST "http://127.0.0.1:19100/v1/videos/generations" \
  -H "Authorization: Bearer $HEYGENSTUDIO_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"seedance_2","prompt":"cinematic ocean waves at sunset","resolution":"720p","duration":4}'
```

### 异步示例

```bash
curl -X POST "http://127.0.0.1:19100/v1/videos/generations" \
  -H "Authorization: Bearer $HEYGENSTUDIO_API_KEY" \
  -H "Prefer: respond-async" \
  -H "Content-Type: application/json" \
  -d '{"model":"seedance_2","prompt":"ocean sunset aerial","duration":4}'
```

## 调度策略

1. **参数预审**：非法分辨率/时长直接 400，不进号池
2. **额度预留**：`estimate * 1.05`，可用额度 = 余额 − 未结算预留
3. **低额度优先**：`ORDER BY available ASC, last_used ASC`
4. **每号并发**：默认 2
5. **失败分类**：400/422 不换号；401/403 冷却；额度不足标 DEPLETED 换号；429/5xx 换号
6. **未知额度保护**：实时额度不可用且没有可信本地余额时，不提交供应商生成请求
7. **坏账号隔离**：单个账号凭据无法解密时跳过该账号，不影响其他健康账号调度

## Provider

| 模式 | 用途 |
|------|------|
| `http` | 生产驱动：邮箱登录 → 读取真实额度 → `seedance2/submit` + `seedance2.batch_get`（默认 `seedance_2`，最短 4s） |

后台支持：

- 邮箱+密码导入并登录（网页号）
- 也支持离线存密码 / 存 access_token
- 校验（只读 `seedance2.list`，不扣积分）
- Sub2 接入 Key 轮换

## 目录

```
cmd/server          入口
internal/config     配置
internal/heygen     驱动（mock + http）
internal/service    调度 / 模型 / 队列
internal/store      SQLite
internal/server     Gin API + Admin
docs/               对接与驱动笔记
```

## 测试账号说明

你提供的 `HP3FREE-32DL5` 已对 `https://api.heygen.com` 做过探测：

- 端点 `GET /v2/user/remaining_quota` 存在
- 多种鉴权头均返回 **401**

因此它目前**不能**当作有效 `X-Api-Key` 使用，更像兑换码 / 未激活码 / 非 API Key 形态。
可先用 Admin「离线导入」把 key 放进号池，待拿到真实 dashboard API Key 后再「校验/同步额度」。

## 开发

构建需要 Go 1.26，以使用兼容 Chrome 151 协议事件的 `chromedp/cdproto` 版本。

```powershell
go test ./...
go build -o bin/heygenstudio.exe ./cmd/server
```

## Automated Pro subscription flow

The admin import page starts the complete registration workflow with `POST /admin/api/subscriptions` and polls `GET /admin/api/subscriptions/:id`.

- An isolated visible Chrome submits signup, waits for the bundled mail.com listener, opens the latest Magic Link, sets the HeyGen password through the official verification-code endpoints, and selects **Pro monthly** before opening Stripe.
- The promotion code is applied automatically. The flow stops at the Stripe card form; card number, expiry, CVC, and the final payment confirmation stay in Stripe and never enter this project.
- After HeyGen redirects to `/callback?callback=subscription`, the server validates the live quota and persists the account/session/password. `DELETE /admin/api/subscriptions/:id` cancels an active flow.
- Set `HEYGENSTUDIO_CHROME` when Chrome/Edge is not discoverable on `PATH`.
- The flow is server-driven and needs no manual browser control, but it is not browserless: the host must provide a compatible Chrome/Edge executable. A pure HTTP fallback is not implemented.

The embedded mailbox listener remains available to the protected `POST /admin/api/mail/heygen-link` endpoint for diagnostics, but the Pro flow uses it internally and no longer requires a manual link handoff.

- The mail.com transport is embedded under `internal/mailbridge/assets`; the application does not read `D:\project\mail-get-code` at runtime or require a separate mail service port.
- Node.js is used only as a local, dependency-free bridge for the embedded JavaScript transport. Configure `HEYGENSTUDIO_MAIL_NODE` if `node` is not on `PATH`.
- Runtime sessions are written below `HEYGENSTUDIO_MAIL_BRIDGE_ROOT` (default `data/mailbridge`) and mailbox passwords are not persisted by this integration.
- mail.com `/derefer` wrappers are unwrapped locally; the final URL must still be HTTPS on `auth.heygen.com` or `app.heygen.com`.
- Optional settings: `HEYGENSTUDIO_MAIL_BRIDGE_ROOT`, `HEYGENSTUDIO_MAIL_BRIDGE_PORT` (default `19150`), and `HEYGENSTUDIO_MAIL_NODE` (default `node`).
