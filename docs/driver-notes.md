# HeyGen 驱动笔记（纯模型 Seedance 2）

来源：`https://app.heygen.com/apps/generate-b-roll` 真实抓包 + 实测。

## 鉴权（网页号）

```http
POST https://api2.heygen.com/v1/pacific/login
Origin: https://auth.heygen.com
Content-Type: application/json

{
  "login_type": "email",
  "account": "user@example.com",
  "password": "...",
  "fingerprint": "heygenstudio"
}
```

成功 `code=100`，取：

- `data.access_token` → 后续 `Authorization: Bearer <access_token>`
- `data.session_token` / `Set-Cookie: heygen_session=...`（可选）

## 纯模型 SD2 提交

```http
POST https://api2.heygen.com/v1/seedance2/submit
Authorization: Bearer <access_token>
Origin: https://app.heygen.com
Referer: https://app.heygen.com/apps/generate-b-roll
Content-Type: application/json

{
  "prompt": "cinematic ocean waves at sunset, golden hour, aerial drone shot",
  "duration": 5,
  "aspect_ratio": "16:9",
  "resolution": "720p"
}
```

成功：

```json
{
  "code": 100,
  "data": { "video_id": "3315c0d0e2814a6c96c6e7eeea70f930" }
}
```

## 轮询

```http
POST https://api2.heygen.com/v1/seedance2.batch_get
Authorization: Bearer <access_token>

{ "video_ids": ["3315c0d0e2814a6c96c6e7eeea70f930"] }
```

或：

```http
GET https://api2.heygen.com/v1/seedance2.list
```

字段：

- `status`: `processing` → `completed` / `failed`
- `video_url`: 完成后的 mp4
- `duration` / `resolution` / `ratio`

实测完成样例：

```text
status=completed
video_url=https://resource2.heygen.ai/tmp/seedance2_output/....mp4
```

## 号池策略

- 账号形态：**邮箱 + 密码**（网页号），不是 Developer X-Api-Key
- 调度时 `LoginEmail` 刷新 `access_token` 并落库
- 对外 model 默认 `seedance_2`（别名：`sd2` / `seedance-2` / `seedance_pro`）
- **只走纯模型**，不做 Avatar / Video Agent 包装

## 实现位置

| 文件 | 作用 |
|------|------|
| `internal/heygen/http_client.go` | pacific login + seedance2 submit/batch_get |
| `internal/service/pool.go` | 号池 / 预留 / 换号 |
| `internal/service/models.go` | seedance_2 模型目录 |

## 实测账号

`AppleHamiltonhvv@mail.com` 已成功：

1. login → access_token
2. submit → video_id
3. batch_get/list → completed + mp4 url
