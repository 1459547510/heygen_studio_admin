# Sub2API ↔ HeyGenStudio 对接

HeyGenStudio 对外契约对齐 LeoStudio，便于 Sub2 用现有 `platform=leo` 通道接入。

## 连接

| 项 | 值 |
|----|-----|
| Base URL | `http://127.0.0.1:19100/v1` |
| Health | `GET http://127.0.0.1:19100/health` |
| Auth | `Authorization: Bearer <HEYGENSTUDIO_API_KEY>` |

错误 Key 对 `/v1/*` 返回 `401`。

> `HEYGENSTUDIO_API_KEY` 是 **Sub2 → 本中间层** 的接入密钥。
> 它不是 HeyGen 网页账号密码，也不是号池里的 access_token。
> 后台「轮换 API Key」只轮换这个接入密钥（LeoStudio 同样有）。

## Sub2 需要的接口（已全部暴露）

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/health` | 探活（公开） |
| POST | `/v1/videos/generations` | 同步生成 |
| POST | `/v1/videos/generations` + `Prefer: respond-async` | 异步 202 |
| GET | `/v1/videos/jobs/:id` | 查任务 |
| DELETE | `/v1/videos/jobs/:id` | 取消 pending |
| GET | `/v1/models` | 模型列表 |

与 LeoStudio / KreaStudio 对齐。

## 请求体

```json
{
  "model": "seedance_2",
  "prompt": "cinematic ocean waves at sunset",
  "resolution": "720p",
  "duration": 4,
  "aspect_ratio": "16:9"
}
```

| 字段 | 说明 |
|------|------|
| `prompt` | 必填 |
| `model` | 默认 `seedance_2`（别名 `sd2` / `seedance-2`） |
| `resolution` | `720p` / `1080p` |
| `duration` | 4–15，默认 4（最短，省额度） |
| `aspect_ratio` | `16:9` / `9:16` / `1:1` |
| `image_url` | 可选首帧 |
| `end_frame_url` | 可选尾帧 |

## 成功响应

```json
{
  "created": 1710000000,
  "data": [
    { "url": "https://.../video.mp4", "mp4_url": "https://.../video.mp4" }
  ],
  "provider": {
    "generation_id": "...",
    "resolution": "720p",
    "duration": 4,
    "model": "seedance_2",
    "credit_cost": 0
  }
}
```

异步：

```json
{ "job_id": 42, "status": "pending", "status_url": "/v1/videos/jobs/42" }
```

`job_id` 为正整数。

## 错误与故障转移

| 状态 | Sub2 行为（Leo 规则） |
|------|----------------------|
| 400 / 422 | 不换号、不计费 |
| 401 / 403 / 429 / 5xx | 可换其他 Leo 账号 |
| 传输错误 | 按 Sub2 规则处理 |

## Sub2 配置清单

1. 分组：`platform = leo`，允许视频
2. 账号：类型 API Key
3. Base URL：`http://127.0.0.1:19100/v1`
4. API Key：与 `HEYGENSTUDIO_API_KEY` 相同
5. model_mapping：`seedance_2 -> seedance_2`
6. 连接测试：`/health` 200
