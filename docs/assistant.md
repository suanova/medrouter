# 智能助手（Help widget）

站内右下角的悬浮问答面板，只回答 MedRouter 自身的使用问题：怎么找模型、怎么启动工作区、对话页怎么用、限额是多少、账号怎么注册。问别的事情会被直接拒答。

## 为什么不是「给模型一堆工具」

cuberouter 的 account-assistant 是「模型 → 工具 → 模型」的循环：模型自己决定查哪些数据，靠 `Refused` 门禁兜底。MedRouter 没有 option 表、没有模型 relay，也不需要查业务数据——它的问题是「这个页面在哪、有什么限制」这类静态知识。所以这里换成一个更便宜、更可控的结构：

```
问题 → 领域门禁（domainTerms）→ 知识库检索 → 可选模型润色 → 回答 + 链接
```

三条硬规则：

1. **门禁在检索之前**。问题里没有 MedRouter 或站内功能词（模型 / 数据集 / 工作室 / 对话 / 账号 / 限额 / model / studio / deploy / finetune …），直接返回拒答，**不调用模型、不占模型调用预算**（但仍计入限流次数，否则越界提问可以无限刷）。
2. **链接只来自知识库**。模型只负责把 `BodyEN/BodyZH` 原文说得更自然，`Links` 永远取自命中的知识库条目，前端渲染成可点的 chip。模型没有机会编造 URL。
3. **模型是可选的**。`ASSISTANT_BASE_URL` + `ASSISTANT_MODEL` 都没配时，回答就是知识库原文（`source: "guide"`），零成本；配了但调用失败时降级为原文（`source: "fallback"`）。

## 内置问题

点 chip 时前端传 `topic_id`，服务端直接返回对应条目——不检索、不调模型、不计配额。

| topic | 中文问题 |
| --- | --- |
| `start` | 如何使用 MedRouter？ |
| `models-browse` | 怎么快速找到我需要的模型？ |
| `studio` | 工作室能做什么？ |
| `chat` | 对话页怎么用？ |
| `account` | 支持哪些注册和登录方式？ |
| `limits` | 有哪些使用限制？ |

知识库里另有 `model-detail`、`datasets`、`finetune`、`privacy` 四个条目，只能通过自由提问命中。

## 接口

两个接口都在公开组，未登录也能用——注册前问清楚怎么用，比拦住他更划算。

- `GET /assistant/status` → `{enabled, model, suggestions[]}`。`enabled=false` 时前端不渲染悬浮球。
- `POST /assistant/chat` → `{reply: {answer, links[], suggestions[], source}}`

请求体：

```json
{
  "topic_id": "",
  "message": "怎么启动一个推理服务？",
  "history": [{"role": "user", "content": "…"}, {"role": "assistant", "content": "…"}],
  "locale": "zh"
}
```

`topic_id` 非空时忽略 `message`（chip 直答）。`history` 只保留最近 6 轮，`message` 上限 1000 字符，回答截断到 1200 字符、最多 4 个链接。

`source` 取值：`guide`（知识库原文，含 chip 直答）、`model`（模型润色）、`fallback`（模型失败降级）、`refusal`（越界拒答）。

错误码：`429 ASSISTANT_RATE_LIMITED` / `ASSISTANT_DAILY_LIMIT`，`404 ASSISTANT_DISABLED`，`400 INVALID_REQUEST`。错误信息跟着请求语言走：body 里的 `locale` 优先，缺省时看 `Accept-Language`。

## 限额

| 项 | 默认值 | 环境变量 |
| --- | --- | --- |
| 登录用户每小时 | 20 | `ASSISTANT_HOURLY_LIMIT` |
| 登录用户每天 | 100 | `ASSISTANT_DAILY_LIMIT` |
| 游客每天（按 IP） | 5 | `ASSISTANT_GUEST_DAILY_LIMIT` |
| 全进程模型调用每天 | 2000 | `ASSISTANT_DAILY_MODEL_CALLS` |

前三个对「除 chip 直答以外的每个请求」计数——拒答也算，否则越界提问可以无限刷。最后一个只对真正打到模型的请求计数，是付费调用的总闸。

## 配置

**默认不用单独配 LLM**，助手复用对话页那套模型配置。启动时按下面的优先级解析（实现见 `internal/service/assistant_llm.go`），日志会打一行 `assistant: enabled, model=<来源>`：

| 优先级 | 来源 | 需要的配置 |
| --- | --- | --- |
| 1 | 自己的端点 | `ASSISTANT_BASE_URL` + `ASSISTANT_MODEL`（+ 可选 `ASSISTANT_API_KEY`） |
| 2 | 外部模型目录 | `DSH_EXTERNAL_MODELS_FILE` 的第一条（自带 baseURL / model / apiKey，不需要额外配置） |
| 3 | dsh 的 LLM 网关 | `DSH_LLM_BASE_URL`（Helm 里由 `dsh.llm.baseURL` 同时喂给两个 Pod）+ `ASSISTANT_MODEL` |
| — | 都没有 | 只答知识库原文，`/status` 的 `model` 为 `false` |

**不会**自动挑「某个正在跑的推理服务」：那是某个账号的工作区状态，拿它当全站助手的模型既不公平也会随工作区删除而失效。所以网关这条路必须显式给一个模型名。

其余变量：

| 变量 | 说明 |
| --- | --- |
| `ASSISTANT_ENABLED` | 留空时按「`ASSISTANT_BASE_URL` 与 `ASSISTANT_MODEL` 都非空」自动推导；想只靠共用配置开启，就显式设 `true` |
| `ASSISTANT_API_KEY` | 优先用外部模型目录条目里的 `apiKey`；生产放 Secret，Helm 里是 `secrets.ASSISTANT_API_KEY` |
| `ASSISTANT_TIMEOUT_SECONDS` | 默认 20 |
| `ASSISTANT_MAX_TOKENS` | 默认 700 |

最省事的两种配法：

```yaml
# A. 复用对话页的外部模型目录（DeepSeek / Qwen 等），一条都不用手写
assistant:
  enabled: true
dsh:
  externalModels:
    existingSecret: medrouter-dsh-models   # 里面的 models.json 自带 baseURL/apiKey

# B. 复用对话页的集群网关，只补一个模型名
assistant:
  enabled: true
  model: qwen2.5-7b-instruct
dsh:
  llm:
    baseURL: http://cubestack-ai-private.envoy-gateway-system.svc.cluster.local/v1

# C. 想给助手一个更便宜的模型，再显式覆盖
assistant:
  enabled: true
  baseURL: https://api.deepseek.com/v1
  model: deepseek-chat
secrets:
  ASSISTANT_API_KEY: sk-…
```

`ASSISTANT_API_KEY` 通过 `secretKeyRef` 注入并标了 `optional: true`，所以纯知识库模式（不配模型）不需要任何密钥。

## 扩展知识库

全部内容在 `internal/assistant/knowledge.go` 的 `topics` 里，一条 topic 长这样：

```go
{
  ID:       "models-browse",
  Keywords: []string{"搜索", "筛选", "search", "filter", "排序"},
  TitleEN:  "Browsing models",
  TitleZH:  "浏览模型",
  BodyEN:   "…",
  BodyZH:   "…",
  Links:    []Link{{Path: "/models?sort=updated", LabelEN: "Browse models", LabelZH: "浏览模型"}},
}
```

新增条目时注意三点：

- `Keywords` 里可以有英文多词（`"sign up"`），检索会把关键词也做同样的归一化（去空格标点转小写），所以 `signup` 和 `sign up` 等价。
- `Links.Path` 必须是站内真实路径，可以带 query。前端用 `<a href>` 走普通导航，因为带 query 的路径塞不进 TanStack Router 的类型化 `to`。
- 改完跑 `go test ./internal/assistant` —— 测试会检查越界问题不给知识库答案、内置问题一定带链接。

## 前端

`web/src/features/assistant/`：

- `assistant-launcher.tsx`：悬浮球。`/assistant/status` 返回 `enabled=false` 时整块不渲染，避免出现点了不能答的按钮。
- `assistant-panel.tsx`：面板。首屏给内置问题 chip，每条回答下面跟最多 3 个相关追问。
- `assistant-message.tsx`：气泡与链接 chip。
- `use-assistant.ts`：会话状态，负责拼 `history`（最近 6 轮）。
- `assistant.css`：全部样式，复用 `theme.css` 的语义 token，640px 以下变成全屏面板。

挂在 `routes/__root.tsx`，所以每个页面都有，包括登录页。