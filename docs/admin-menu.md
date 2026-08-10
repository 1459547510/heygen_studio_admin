# 后台菜单规划

后台侧栏按 LeoStudio 管理端的扁平工作区结构排列，入口只对应当前已经实现的页面：

| 顺序 | 菜单 | 页面面板 | 作用 |
| --- | --- | --- | --- |
| 1 | 总览 | `overview` | 查看号池健康度、运行任务数和总额度 |
| 2 | 账号列表 | `accounts` | 查看、刷新、校验、启停和删除账号 |
| 3 | 导入账号 | `import` | 导入邮箱密码、Token 或批量账号 |
| 4 | 视频生成 | `video` | 按服务端模型目录提交同步视频生成，默认选用该模型允许的最短时长，提交前会明确确认额度消耗 |
| 5 | 日志列表 | `logs` | 查看最近生成记录和失败信息 |
| 6 | 积分估算 | `credit-estimates` | 查看已记录的模型、分辨率、每秒积分与样本数 |
| 7 | 集成设置 | `integration` | 查看 Sub2 接入地址、运行模式和轮换 Key |

菜单仍在单页后台内切换面板，不改变任何 `/admin/api/*` 接口。登录设置暂不加入导航，因为当前服务没有可用的动态配置接口。

## Local mail listener

- The Pro registration panel starts the protected `POST /admin/api/subscriptions` workflow and polls `GET /admin/api/subscriptions/:id`; the server uses the mailbox listener internally to obtain the latest HeyGen link.
- The workflow is fixed to Pro monthly, applies the supplied promotion code, and stops at the Stripe card form. `DELETE /admin/api/subscriptions/:id` cancels an active flow.
- After Stripe returns `/callback?callback=subscription`, the live quota is validated and the account/session/password are persisted. Card number, expiry, CVC, and final payment confirmation never pass through the admin API.
- The diagnostic `POST /admin/api/mail/heygen-link` endpoint remains protected, but the page no longer requires a manual link handoff or a second login.
- Runtime no longer reads `D:\project\mail-get-code`, starts a separate mail service, or requires npm packages; Go materializes the embedded transport and starts a local Node bridge on demand.
- 构建要求 Go 1.26；订阅浏览器使用与 Chrome 151 协议事件兼容的 `chromedp/cdproto`，避免认证请求事件因未知枚举值被丢弃。
- 该流程由服务端自动驱动，不依赖人工操作浏览器，但部署主机仍必须安装可执行的 Chrome/Edge；当前没有纯 HTTP 回退，不应在无浏览器主机上启用 Pro 自动开通。
- Link extraction accepts only `https://auth.heygen.com` and `https://app.heygen.com`. Mail HTML is not returned to the admin page.
- The mailbox password is used only for the current listener request. The bridge may persist a session cache, but it does not write the password to the HeyGen account pool or SQLite.

## Web 接口回归

- `go test ./internal/server ./internal/service` 使用临时数据库和 `mock` 提供商，不读取或修改本地正式账号数据。
- 回归覆盖管理员登录、各菜单数据接口、账号导入/刷新/校验/重登/启停/删除、Key 轮换、后台生成，以及 `/v1` 模型、异步生成、任务查询和取消接口。
- `mock` 生成结果按规范化请求回填模型、分辨率和时长；例如 4 秒请求必须返回 4 秒，`seedance_pro` 归一为 `seedance_2`。
- `mock` 模式不会自动或手动同步真实额度；账号页的同步按钮会提示切换到 `http` 模式后再读取 HeyGen 实时额度。

## 生产 Provider 与账号落库

- 生产启动固定使用真实 HTTP Provider；`mock` 仅供隔离测试，不会被正式服务选用。
- 邮箱登录只有在真实额度读取成功后才会返回成功；登录失败或额度未知时，不会持久化账号或写入假余额。
- 服务启动后自动读取已持久化账号的实时额度；读取失败时保留原有可信余额，不覆盖为 `600` 或其他默认值。
- 本地回归只使用临时数据库和 mock Provider，不调用真实视频生成接口。

## 导入账号页面

- 页面按 LeoStudio 工作区样式拆分为“邮箱登录”“Token 凭据”“批量账号”三种模式，避免把所有输入堆在同一表单。
- 邮箱登录直接调用 `/admin/api/accounts/login`，只有真实登录和额度读取成功后才显示保存成功。
- 批量账号在浏览器端校验 `邮箱----密码` 格式，并按顺序逐个调用真实登录接口，降低同时触发上游登录限制的风险。
- Token 模式不再允许手填初始额度；凭据以未知额度导入，真实额度只能通过账号同步更新。
- Pro 开通模式自动完成注册、Magic Link、密码设置、Pro 月付选择和优惠码应用，然后停在 Stripe 卡表单等待人工付款。
- 支付成功回调后，服务端自动读取真实额度并持久化账号；页面刷新会继续轮询当前任务，失败或取消后可重新启动。
