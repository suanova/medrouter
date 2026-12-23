# MedRouter

MedRouter 是一个面向 AI 模型的托管与分享平台（目标类似 Hugging Face / ModelScope）。当前版本包含：**账号体系完整闭环**、模型库与数据集库（数据来自 CubeStack 集群 CRD）、模型与数据集文件上传到 S3、文件浏览/预览/下载，以及 Studio 工作台与对话；评测与在线推理仍为只读目录展示。

## 当前功能

- 用户名 + 密码注册、登录、登出、当前用户
- 邮箱验证码注册（6 位数字、10 分钟有效、最多 5 次尝试、60 秒重发冷却、按 IP 限流）
- OAuth 登录：GitHub、Google、通用 OIDC（可选启用）
- 数据库会话：随机不透明令牌放在 HttpOnly Cookie，数据库只存 HMAC 哈希；支持滑动续期、会话吊销、`auth_version` 全量失效
- 完整账号界面（登录、注册、OAuth、仪表盘）与中英双语、亮/暗主题
- 模型库列表 `/models` 与详情 `/models/$name`：直接读取 CubeStack `ModelVersion` / `InferenceRuntimeProfile`，展示模型卡、存储摘要、兼容运行时与全部版本；集群不可用时优雅降级
- 数据集库列表 `/datasets` 与详情 `/datasets/$name`：读取 CubeStack `Dataset`，按语义名合并版本，展示格式、体积、记录数、版本与访问/去标识化/伦理等边界信息；与模型库独立降级
- 模型 / 数据集上传（配置 S3 后启用）：登录用户在 `/upload` 选择模型或数据集、private 或 public，浏览器通过预签名 URL 直传 S3（小文件单次 PUT，大文件按默认 8 MiB 分片、8 并发 Multipart，可断点续传），服务端不缓存文件内容；文件写入 `<S3_BUCKET>/models/...` 或 `.../datasets/...`，私有内容写入 `private/<userId>/`
- 数据集 / 模型文件浏览（配置 S3 后启用）：在详情页「文件」tab 读取 `Dataset.spec.storage.s3.uri` 或 `ModelVersion.spec.storage.s3.uri`，按目录分页浏览；浏览公开，下载需登录并由后端签发短期预签名 URL
- 工作室 `/studio`：模型与数据集目录的入口页，展示两个目录的最近更新与接入状态；普通用户每类（推理服务 / 开发环境 / 微调）最多一个工作区，换目标需先删除现有的；管理员不受此限制
- 对话 `/chat`：接入集群里的 DeepSeek Harness（dsh）智能体，模型下拉包含用户自己部署且运行中的推理服务，以及平台通过 Secret 配置的外部 OpenAI 兼容模型；支持多轮会话、模型切换、预设、附件上传与产物下载；镜像内置演示文稿/医学写作/临床试验技能；对话历史存在浏览器，工作区、会话归属与产物按用户隔离
- 首页内容暂留空，仅保留站点导航
- 生产模式由 Go 二进制内嵌前端静态资源，并支持部署在子路径（`BASE_PATH`）

## 技术栈

| 层 | 选型 |
|---|---|
| 后端 | Go 1.27、Gin、GORM、bcrypt、HMAC-SHA256、`net/smtp`、`golang.org/x/oauth2`、`coreos/go-oidc/v3` |
| 数据库 | SQLite（默认，纯 Go 驱动）或 PostgreSQL |
| 前端 | React 19、TypeScript、Rsbuild、TanStack Router / Query、Tailwind CSS v4、Zustand、react-hook-form + zod、i18next |
| 测试 | Go `testing` + `httptest`；Vitest + Testing Library |

## 目录结构

```
.
├── main.go                  # 服务入口、go:embed 前端产物
├── internal/
│   ├── config/              # 环境变量解析与校验
│   ├── common/              # 响应封装、加密、校验、内存限流
│   ├── model/               # GORM 模型、数据库初始化
│   ├── service/             # 会话 / 用户 / 验证码 / 邮件 / OAuth / 模型目录
│   ├── kube/                # 只读访问 Kubernetes API（CubeStack CRD）
│   ├── controller/          # HTTP 处理器
│   ├── middleware/          # 鉴权、同源校验、请求体限制
│   ├── router/              # 路由装配
│   └── webui/               # SPA 静态资源与 fallback
├── images/dsh/              # DSH 运行时镜像（dsh + dsh-api 插件 + Office 技能）
├── helm/medrouter-chart/     # Kubernetes Helm Chart
└── web/                     # Rsbuild 前端
```

## 快速开始（开发）

前置：Go 1.27+、[Bun](https://bun.sh/)。中国大陆网络可先配置 Go 代理。

```bash
cp .env.example .env
# 编辑 .env，至少确认 PUBLIC_ORIGIN 与前端实际地址一致（默认 http://localhost:5173）

# 首次运行需要先生成 web/dist（Go 通过 go:embed 内嵌它）
cd web && bun install && bun run build && cd ..

go run .
```

首次构建前端后，再启动前端开发服务器（热更新）：

```bash
cd web && bun run dev
```

打开 <http://localhost:5173>。开发模式下 `EMAIL_DEBUG_MODE=true`，注册验证码不会发邮件，而是打印在后端日志：

```
WARN [email-debug] verification email suppressed to=you@example.com purpose=register code=123456
```

> 后端默认监听 `:3000`，前端开发服务器监听 `:5173` 并把 `/api` 代理到后端。
> `PUBLIC_ORIGIN` 必须是**浏览器地址**（默认 `http://localhost:5173`），不是后端端口；否则 OAuth 状态 Cookie 与同源校验会失败。
> 如果 5173 被占用，Rsbuild 会改用其它端口，此时需同步修改 `PUBLIC_ORIGIN` 与 `PORT`/代理目标。

## 生产构建

```bash
make build          # 先构建 web/dist，再编译 bin/medrouter
```

运行前设置：

```bash
APP_ENV=production
PORT=3000
PUBLIC_ORIGIN=https://medrouter.example
SESSION_SECRET=$(openssl rand -base64 48)
SQL_DSN=postgres://user:pass@db:5432/medrouter?sslmode=disable   # 或留空使用 SQLite
SMS_VERIFICATION_ENABLED=true
USMS_PUBLIC_KEY=...              # 算丰云 AccessKey ID
USMS_PRIVATE_KEY=...             # 算丰云 AccessKey Secret
USMS_PROJECT_ID=...
USMS_TEMPLATE_ID=...
USMS_SIGNATURE=...

./bin/medrouter
```

生产环境启动时会拒绝以下配置：缺少 `SESSION_SECRET` 或长度不足 32、调试邮箱模式未显式放行、开启邮箱验证但未配置 SMTP。生产默认 `SESSION_COOKIE_SECURE=true`，需要 HTTPS。

部署在子路径（例如 `https://example.com/medrouter/`）时：

```bash
BASE_PATH=/medrouter
PUBLIC_ORIGIN=https://example.com
```

Go 会在 SPA HTML 中注入 `<base href="/medrouter/">` 和 `window.__BASE_PATH__`，API、Cookie Path 与 OAuth 回调都会自动带上前缀。API 独立前缀由 `API_PREFIX` 控制，默认 `/medrouter`，实际接口位于 `/medrouter/api`；服务端会同时注入 `window.__API_BASE__`，前端与 OAuth 回调随之切换。

## Kubernetes / Helm

`helm/medrouter-chart` 默认部署一套由 [CloudNativePG](https://cloudnative-pg.io/) 管理的高可用 PostgreSQL：Chart 内嵌 CloudNativePG operator 子 Chart，并渲染 `Cluster` CR（一主多从、流复制、自动故障切换、自签名 TLS）。MedRouter 本身仍是无状态单容器，可随 PostgreSQL 一起扩缩容。

可选的 DSH 智能体运行时（`dsh.enabled=true`）由同一个 Chart 部署：默认只调度到 master/control-plane、可渲染 HPA、与 MedRouter 共享一个 RWX 数据卷用于用户工作区和附件。见 [Chart README 的 DSH 章节](helm/medrouter-chart/README.md#dsh-智能体对话页)。

```bash
helm install medrouter ./helm/medrouter-chart \
  --namespace medrouter --create-namespace

kubectl -n medrouter port-forward svc/medrouter 3000:80
# 打开 http://localhost:3000
```

默认创建 3 个 PostgreSQL 实例（`database.postgres.instances`）。也可以选择其它数据库后端：

```bash
# 外部 PostgreSQL（不安装 operator）
helm install medrouter ./helm/medrouter-chart -n medrouter --create-namespace \
  --set database.mode=external \
  --set database.postgres.operator.install=false \
  --set 'database.external.dsn=postgres://user:pass@db.example.com:5432/medrouter?sslmode=require'

# 单副本 SQLite（开发/小规模）
helm install medrouter ./helm/medrouter-chart -n medrouter --create-namespace \
  --set database.mode=sqlite \
  --set database.postgres.operator.install=false
```

Ingress、子路径、PostgreSQL 高可用/备份/PgBouncer、Secret 管理、邮箱与 OAuth 配置、升级注意事项见 [Chart README](helm/medrouter-chart/README.md)。Chart 默认使用的镜像由仓库根目录的 `Dockerfile` 构建（前端 + 后端多阶段构建，运行用户 UID 10001）。

CI 工作流 [`.github/workflows/kind-postgres.yaml`](.github/workflows/kind-postgres.yaml) 会：

1. `helm lint` 并渲染托管 PostgreSQL、SQLite、外部 DSN、外部 Secret、备份/PgBouncer 场景，拒绝不安全配置；
2. 构建镜像并加载到 KinD；
3. 以 `database.mode=postgres` 安装 Chart，由 Chart 自带的 CloudNativePG operator 创建 3 实例 PostgreSQL 集群；
4. 应用 `hack/kind` 下的最小 CubeStack CRD 与测试对象，验证 `/api/models` 与 `/api/datasets` 能读到 CR、合并同名版本、应用注解并脱敏存储信息；删除两个目录各自的 `ClusterRoleBinding` 后验证接口分别降级为 `FORBIDDEN`，恢复后重新可用；
5. 通过 `/healthz`、`/api/status`、注册、登录、`/api/user/self` 验证可访问性；
6. 直接查询 PostgreSQL 主库确认账号与会话确实写入数据库；
7. 删除主库 Pod 触发自动故障切换，验证新主库选举成功且 MedRouter 恢复服务。

镜像由两个工作流构建并推送到 `harbor.isuanova.com/suanova/medrouter`：

- [`.github/workflows/build-image-pr.yaml`](.github/workflows/build-image-pr.yaml)：PR 打开/更新时构建，推送 `pr-<number>` 与 `sha-<short>` 标签，用于预览环境；
- [`.github/workflows/build-image-push.yaml`](.github/workflows/build-image-push.yaml)：推送到 `main`/`master` 或 `v*` 标签时构建多架构镜像，推送分支名、`sha-<short>`、`v*` 对应的语义化版本，默认分支额外打 `latest`。

两个工作流都用 `vars.CI_BOT_NAME` / `secrets.CI_BOT_PASSWORD` 登录 Harbor。来自 fork 或 Dependabot 的 PR 拿不到 secret，此时只构建、不推送。Chart 默认镜像已指向该 Harbor 仓库（`image.repository`），Harbor 项目不公开时需要通过 `imagePullSecrets` 提供拉取凭据。

## 配置说明

完整列表见 [`.env.example`](.env.example)，常用项：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `APP_ENV` | `development` | 设为 `production` 启用生产校验与安全默认值 |
| `PORT` | `3000` | Go 服务端口 |
| `BASE_PATH` | 空 | 子路径部署前缀 |
| `API_PREFIX` | `/medrouter` | API 前缀；实际挂载在 `${API_PREFIX}/api`（默认 `/medrouter/api`）。`/` 表示直接使用 `/api` |
| `PUBLIC_ORIGIN` | `http://localhost:5173` | 浏览器访问源；同源校验与 OAuth 回调依赖它 |
| `SESSION_SECRET` | 开发固定值 | 生产必填，≥32 字符；轮换会让所有会话失效 |
| `REGISTER_ENABLED` | `true` | 关闭后禁止注册 |
| `SQL_DSN` | 空 | 以 `postgres://` / `postgresql://` 开头时使用 PostgreSQL |
| `SQLITE_PATH` | `data/medrouter.db` | `SQL_DSN` 为空时使用 |
| `EMAIL_VERIFICATION_ENABLED` | `false` | 注册是否要求邮箱验证码（可选通道，默认关闭） |
| `SMS_VERIFICATION_ENABLED` | 非生产为 `true` | 是否开放手机号短信验证；这是默认通道，与邮箱可同时开启 |
| `SMS_DEBUG_MODE` | 非生产为 `true` | 不调用短信网关，验证码写入日志 |
| `USMS_PUBLIC_KEY` / `USMS_PRIVATE_KEY` | 空 | 算丰云 USMS 的 AccessKey ID / Secret |
| `USMS_PROJECT_ID` | 空 | 算丰云项目 ID |
| `USMS_TEMPLATE_ID` | 空 | 已审核通过的短信模板 ID；模板变量顺序固定为「验证码」「有效分钟」 |
| `USMS_SIGNATURE` | 空 | 已审核通过的短信签名；国际短信可留空 |
| `EMAIL_DEBUG_MODE` | 非生产为 `true` | 不连 SMTP，验证码写入日志 |
| `SMTP_TLS_MODE` | `implicit` | `implicit`(465) / `starttls`(587) / `none` |
| `INITIAL_ADMIN_*` | 空 | 启动时按需创建 root 账号，已存在则跳过 |
| `MODEL_LIBRARY_ENABLED` | `true` | 模型库开关；关闭后接口返回 `available:false, reason:"DISABLED"` |
| `MODEL_LIBRARY_CACHE_TTL_SECONDS` | `30` | 模型目录快照缓存 TTL |
| `MODEL_LIBRARY_REQUEST_TIMEOUT_SECONDS` | `5` | 单次读取 Kubernetes API 的超时 |
| `MODEL_LIBRARY_API_URL` | 空 | 本地开发指向 `kubectl proxy`；留空则使用集群内 ServiceAccount |
| `DATASET_LIBRARY_ENABLED` | `true` | 数据集库开关；关闭后接口返回 `available:false, reason:"DISABLED"` |
| `DATASET_LIBRARY_CACHE_TTL_SECONDS` | `30` | 数据集目录快照缓存 TTL |
| `DATASET_LIBRARY_REQUEST_TIMEOUT_SECONDS` | `5` | 单次读取 Dataset CRD 的超时 |
| `DATASET_LIBRARY_API_URL` | 空 | 为空时回退 `MODEL_LIBRARY_API_URL` |
| `S3_ENABLED` | `false` | 数据集文件浏览开关；关闭后接口返回 `available:false, reason:"S3_DISABLED"` |
| `S3_ENDPOINT` | 空 | S3 兼容端点（含 scheme），如 `http://10.66.2.1:30880`；**留空则使用 AWS 标准端点** |
| `S3_REGION` | `us-east-1` | SigV4 签名 region；也接受 `AWS_REGION` / `AWS_DEFAULT_REGION` |
| `S3_PATH_STYLE` | 自定义端点 `true`，AWS 端点 `false` | 路径风格寻址；RGW/MinIO 用 `true`，AWS 用 `false`（虚拟主机风格） |
| `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY` | 空 | 静态凭据；也接受 `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY`。**留空即匿名访问，只能浏览和预览，下载会失败**：预签名必须有一组凭据，公开桶请配 `S3_DOWNLOAD_MODE=proxy` 或用任意只读凭据 |
| `S3_SESSION_TOKEN` | 空 | 临时凭据的会话令牌（STS）；也接受 `AWS_SESSION_TOKEN`；长期密钥留空 |
| `S3_CREDENTIALS_FILE` / `S3_CREDENTIALS_PROFILE` | 空 / `default` | 也可读取 AWS shared credentials 文件，替代上面的环境变量 |
| `S3_PRESIGN_TTL_SECONDS` | `600` | 下载 URL 有效期 |
| `S3_LIST_CACHE_TTL_SECONDS` | `20` | 目录列表缓存 TTL |
| `S3_HEAD_CACHE_TTL_SECONDS` | `30` | 对象元信息缓存 TTL（`0` 关闭） |
| `S3_REQUEST_TIMEOUT_SECONDS` | `5` | 单次元数据请求超时 |
| `S3_STREAM_TIMEOUT_SECONDS` | `300` | 流式预览/代理下载的写超时 |
| `S3_PUBLIC_ENDPOINT` | 空 | **只用于签发下载 URL** 的公网或 CDN 域名；`S3_ENDPOINT` 是内网地址时必填 |
| `S3_DOWNLOAD_MODE` | `presign` | `presign` 直连对象存储；`proxy` 字节经 MedRouter 转发 |
| `S3_PREVIEW_ENABLED` | `true` | 文件"打开"（在线预览）开关 |
| `S3_PREVIEW_TEXT_WINDOW_BYTES` | `262144` | 文本预览单次读取窗口（上限 1 MiB） |
| `S3_PREVIEW_IMAGE_MAX_BYTES` | `10485760` | 可预览图片的大小上限（10 MiB） |
| `S3_PREVIEW_PDF_MAX_BYTES` | `33554432` | 可预览 PDF 的大小上限（32 MiB） |
| `S3_PREVIEW_CONCURRENCY` | `16` | 同时进行的预览流数量 |
| `S3_DOWNLOAD_MAX_BYTES` | `53687091200` | 单文件下载上限（50 GiB）；`0` 不限 |
| `S3_DOWNLOAD_DAILY_QUOTA_BYTES` | `107374182400` | 单用户 24h 下载配额（100 GiB）；`0` 不限 |
| `S3_DOWNLOAD_LARGE_THRESHOLD_BYTES` | `2147483648` | 超过此大小使用更长的下载 URL 有效期 |
| `S3_DOWNLOAD_LARGE_TTL_SECONDS` | `3600` | 大文件的下载 URL 有效期 |
| `S3_BUCKET` | `medrouter` | 模型/数据集上传写入的桶；凭据除读权限外还需 `PutObject`、分片上传与 `AbortMultipartUpload` |
| `MC_UPLOAD_MULTIPART_SIZE` | `8MiB` | 上传分片大小（支持 `8MiB` 这类带单位写法）；上限 8 MiB，下限 5 MiB |
| `MC_UPLOAD_MULTIPART_THREADS` | `8` | 单个上传并发上传的分片数；上限 8 |
| `MC_UPLOAD_MAX_BYTES` | `0` | 单文件上传上限；`0` 不限（默认） |
| `DSH_ENABLED` | `false` | 启用「对话」页与 dsh 运行时转发 |
| `DSH_BASE_URL` | 空 | dsh-api 地址（无路径），启用时必填 |
| `DSH_HEADLESS_HOST` | 空 | headless Service 的 `host:port`；多副本时按用户 id 固定 Pod |
| `DSH_API_KEY` | 空 | 与 dsh-api 共享的 `X-API-Key` |
| `DSH_REQUEST_TIMEOUT_SECONDS` | `15` | 单次 dsh-api 调用超时（提交是异步的） |
| `DSH_DEFAULT_PRESET` | `chat` | 未指定预设时的默认值（`chat` 为轻量问答；tool-calling 模型用 `standard`） |
| `DSH_MAX_PROMPT_CHARS` | `100000` | 单条消息字符上限 |
| `DSH_PROVIDER_PREFIX` | `mr-` | dsh 为每个推理服务生成的 pi-ai provider 前缀 |
| `DSH_EXTERNAL_MODELS_FILE` | 空 | 外部模型 JSON 目录路径（从 Secret 挂载），空 = 不启用 |
| `DSH_EXTERNAL_PROVIDER_PREFIX` | `mr-ext-` | 外部模型的 pi-ai provider 前缀 |
| `DSH_DEPLOYMENT_NAME` / `DSH_DEPLOYMENT_NAMESPACE` | 空 | 推理服务集合变化时由 MedRouter 滚动重启的 dsh Deployment |
| `DSH_UPLOAD_ROOT` / `DSH_UPLOAD_MOUNT` | 空 | 与 dsh 共享的上传卷：网关侧路径 / 容器内路径，必须同时设置 |
| `DSH_UPLOAD_MAX_BYTES` / `DSH_UPLOAD_MAX_FILES` | `25 MiB` / `10` | 单文件大小与每轮附件数上限 |
| `DSH_UPLOAD_RETENTION_DAYS` / `DSH_UPLOAD_MAX_FILES_PER_USER` | `7` / `200` | 每小时清理策略；`0` 关闭对应规则 |

数据库在启动时通过 GORM `AutoMigrate` 自动建表；SQLite 默认开启 WAL 与 `busy_timeout`，并将连接数限制为 1（仅适合单实例）。

### OAuth 配置

只需填写想启用的提供商，未配置的不会出现在登录页。

| 提供商 | 变量 | 回调 URL |
|---|---|---|
| GitHub | `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET` | `${PUBLIC_ORIGIN}${API_PREFIX}/api/oauth/github/callback` |
| Google | `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` | `${PUBLIC_ORIGIN}${API_PREFIX}/api/oauth/google/callback` |
| 通用 OIDC | `OIDC_ISSUER_URL` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` | `${PUBLIC_ORIGIN}${API_PREFIX}/api/oauth/oidc/callback` |

- Google 使用 OIDC discovery，会校验 `iss`、`aud`、`exp`、`nonce`。
- 通用 OIDC 的显示名称由 `OIDC_DISPLAY_NAME` 控制。
- 若回调地址与 `PUBLIC_ORIGIN` 不同（例如独立代理），可设置 `OAUTH_REDIRECT_BASE`。
- 首次 OAuth 登录会创建账号；若提供商返回已验证邮箱且本地已有同邮箱账号，会自动绑定。

## 模型库（CubeStack）

`/models` 与 `/models/$name` 不读取 MedRouter 数据库，而是实时读取集群里的 CubeStack 自定义资源（`ai.cubestack.io/v1alpha1`）：

- `ModelVersion`：按 `spec.model` 分组，同一模型的多个版本合并为一张卡；`spec.version` 按自然序降序，最新版本置顶。
- `InferenceRuntimeProfile`：仅当 profile 的 `spec.modelRequirements.architectures` **与** `spec.modelRequirements.quantization` 同时包含版本的值时才视为兼容（空列表不是通配）。

页面另需的展示信息来自注解（同一模型取最新版本的注解）：

| 注解 | 用途 |
|---|---|
| `ai.cubestack.io/description` | 模型/运行时简介 |
| `medrouter.io/display-name` | 展示名，回退 `spec.model` |
| `medrouter.io/publisher` | 发布者 |
| `medrouter.io/task` | 任务类型（筛选项） |
| `medrouter.io/license` | 许可证 |
| `medrouter.io/tags` | 逗号分隔标签（最多 12 个） |
| `medrouter.io/usage-boundary` | 使用边界提示 |
| `medrouter.io/featured` | `"true"` 时作为精选 |

接口不会下发 `storage.hostPath.path`、`storage.s3.uri`、`credentialsRef.name`、`status.rootPath`，只返回存储策略、容量以及“是否已配置”的布尔值。

集群不可用、CRD 未安装、缺少 RBAC 时，列表与详情仍返回 HTTP 200，带 `available:false` 和原因码（`DISABLED` / `NO_CLUSTER` / `CRD_MISSING` / `FORBIDDEN` / `UNAUTHORIZED` / `TIMEOUT` / `API_ERROR`），前端显示可重试的降级状态；只有集群健康但模型确实不存在时，详情才返回 404 `MODEL_NOT_FOUND`。

本地开发用 `kubectl proxy` 提供 API（无需 kubeconfig 解析）：

```bash
kubectl proxy --port=8001
MODEL_LIBRARY_API_URL=http://127.0.0.1:8001 go run .
curl -s localhost:3000/api/models | jq '.data.available, .data.total'
```

Helm Chart 默认创建 ServiceAccount（`serviceAccount.create=true`）和一个只读 ClusterRole/ClusterRoleBinding（`modelLibrary.rbac.create=true`），仅授予 `ai.cubestack.io` 下 `modelversions`、`inferenceruntimeprofiles` 的 `list` 权限；CRD 是集群级资源，因此必须用 ClusterRole。不需要模型库时用 `--set modelLibrary.enabled=false` 关闭页面数据与 RBAC；自行管理权限时用 `--set modelLibrary.rbac.create=false`。

## 数据集库（CubeStack）

`/datasets` 与 `/datasets/$name` 读取集群里的 `datasets.ai.cubestack.io/v1alpha1`：

- `Dataset`：按 `spec.dataset` 分组，同一数据集的多个 `spec.version` 合并为一条记录；版本按自然序降序。
- 结构化字段来自 spec：`format`、`size`、`recordCount`、`storage`；展示字段来自注解（取最新版本）：

| 注解 | 用途 |
|---|---|
| `ai.cubestack.io/description` | 数据集简介 |
| `medrouter.io/display-name` | 展示名，回退 `spec.dataset` |
| `medrouter.io/publisher` | 发布者 |
| `medrouter.io/task` | 任务类型（筛选项） |
| `medrouter.io/license` | 许可证 |
| `medrouter.io/tags` | 逗号分隔标签 |
| `medrouter.io/access` | 获取方式（如 public / gated） |
| `medrouter.io/deidentification` | 去标识化说明 |
| `medrouter.io/ethics` | 伦理依据 |
| `medrouter.io/source-repo` | 来源仓库 |
| `medrouter.io/usage-boundary` | 使用边界提示 |
| `medrouter.io/featured` | `"true"` 时作为精选 |

存储脱敏规则与模型库一致：不下发 `storage.hostPath.path`、`storage.s3.uri`、`credentialsRef.name`。数据集目录有独立的缓存与开关（`DATASET_LIBRARY_*`），datasets CRD 缺失不会影响 `/api/models`，反之亦然；不可用时返回 200 + `available:false`，健康但名称不存在时返回 404 `DATASET_NOT_FOUND`。

```bash
kubectl proxy --port=8001
DATASET_LIBRARY_API_URL=http://127.0.0.1:8001 go run .
curl -s localhost:3000/api/datasets | jq '.data.available, .data.total'
```

Helm Chart 为数据集库单独创建只读 ClusterRole/ClusterRoleBinding，仅授予 `datasets` 的 `list` 权限（`datasetLibrary.*`，与模型库互不影响）。

### 工作室的数据集卷

微调 Job 和 Notebook 都从 `STUDIO_NAMESPACE` 里的 PVC 读数据集，两种约定二选一：

| 配置 | 卷布局 | Pod 内路径 |
|---|---|---|
| `STUDIO_DATASET_PVC`（推荐） | 一个 PVC 承载全部数据集，`<卷根>/<dataset>`，通过 `subPath: <dataset>` 只挂载该工作区的数据集目录 | 训练读 `/datasets/<dataset>`；Notebook 在 `/home/jovyan/data/<dataset>` 下浏览 |
| `STUDIO_DATASET_PVC_PATTERN`（默认 `%s-data`） | 每个数据集一个 PVC | 训练 `/data/<dataset>`；Notebook `/home/jovyan/data/<dataset>` |

共享卷模式新增一个数据集只是往卷里拷一个目录，不用建集群对象，且工作区只能看到自己的数据集目录；单卷模式依赖缓存层预先建好 `<dataset>-data`，缺卷时 Pod 会停在容器创建阶段，这是最常见的启动失败原因。两者都只读挂载，训练产物写在 base 权重的 `.adapters/<工作区>` 里。

CephFS 上的做法：把数据集放在 `/datasets` 下，用一个静态 PV（`rootPath: /datasets`）暴露成 PVC；节点上再挂一次同一目录，就能直接 `cp` 数据进去：

```sh
mount -t ceph <mon>:6789:/datasets /mnt/cephfs/datasets \
  -o name=<cephx-user>,secret=$KEY,mds_namespace=cephfs
cp -r medmcqa /mnt/cephfs/datasets/      # 目录名必须等于 Dataset 的 spec.dataset
```

## 数据集与模型文件浏览（S3）

内容不经过 MedRouter：数据集详情和模型详情都新增「文件」tab，分别读取该版本的 `spec.storage.s3.uri`（`s3://bucket/prefix`），按 `delimiter=/` 逐层列出目录；下载由后端调用 `HeadObject` 校验后签发短期预签名 URL，凭据只存在于服务端。

- 只对 `storage.strategy: S3` 且声明了非空 `s3.uri` 的版本可浏览；`HostPath` / PVC / 缺少 URI 的版本显示明确原因，不猜测路径。
- 模型侧注意：带 `podTemplate.mounts` 的 profile 与 S3 `ModelVersion` 配对会被 controller 判为 `ModelStorageIncompatible`；要用 S3 存储，需要不带 mounts 的 S3 profile 变体（参考 `model-collection/bundles/metax-vllm-qwen3.8-27b-s3`）。
- 浏览公开；下载接口位于登录态路由，未登录返回 401 `UNAUTHENTICATED`。
- 用户只能看到相对版本根目录的路径，bucket、完整 URI、端点与凭据名不会下发；`prefix` / `path` 拒绝绝对路径、`..`、反斜杠与控制字符。
- 目录列表按 `(bucket, prefix, cursor, limit)` 缓存 20 秒并用 singleflight 合并并发请求；单页默认 200、上限 1000。
- `Dataset.spec.storage.s3.uri` 必须包含非空前缀（不允许浏览整个 bucket 根）。

**在真实 AWS 上最小配置**（不设置 `S3_ENDPOINT`）：

```sh
S3_ENABLED=true
S3_REGION=ap-east-1          # 你的桶所在 region
S3_PATH_STYLE=false          # AWS 使用虚拟主机风格
S3_ACCESS_KEY_ID=...
S3_SECRET_ACCESS_KEY=...
# 临时凭据才需要：S3_SESSION_TOKEN=...
```

> 注意：应用列的是 **bucket 内某个 prefix 的对象**，不会调用 `ListBuckets`。  
> 每个 `Dataset.spec.storage.s3.uri` 必须写成你的 AWS 桶，例如
> `s3://my-medical-datasets/pubchem/bioassay/2024-09`。IAM 至少需要该桶的
> `s3:ListBucket`；下载还需要 `s3:GetObject`。

本地用 AWS CLI 验证（与 MedRouter 无关，用于确认凭据/网络）：

```sh
export AWS_ACCESS_KEY_ID=...
export AWS_SECRET_ACCESS_KEY=...
export AWS_SESSION_TOKEN=...        # 仅临时凭据
export AWS_DEFAULT_REGION=ap-east-1
aws sts get-caller-identity         # 确认用的是哪组身份
aws s3 ls                           # 需要 s3:ListAllMyBuckets
aws s3 ls s3://my-medical-datasets/ # 需要 s3:ListBucket
```

**重要前提**：预签名 URL 由浏览器直接访问，因此 `S3_ENDPOINT` 必须对最终用户可达（LB / Ingress / 公网 RGW）。对象存储只在集群内可达时有两种处理方式：设置 `S3_PUBLIC_ENDPOINT` 指向公网或 CDN 域名（列表/元数据走内网、签名走公网，推荐），或设置 `S3_DOWNLOAD_MODE=proxy` 让字节经 MedRouter 同源转发（会占用 Pod 带宽）。US3 的内网域名形如 `internal.s3-<region>`，外网域名形如 `s3-<region>`，两者不能混用。

Helm 配置（`datasetFiles.*`）：

```yaml
datasetFiles:
  enabled: true
  # 集群 → 对象存储：列表、元数据、预览读取
  endpoint: http://internal.s3-cn-sh2.ufileos.com
  # 浏览器 → 对象存储：只用于签名下载 URL；单端点部署可留空
  publicEndpoint: https://s3-cn-sh2.ufileos.com
  region: cn-sh2          # 必须与端点一致，US3 用 region code
  pathStyle: true
  credentials:
    # 在 release 命名空间预先创建，包含下面两个 key（只读权限即可）
    existingSecret: medrouter-s3-credentials
    accessKeyKey: S3_ACCESS_KEY_ID
    secretKeyKey: S3_SECRET_ACCESS_KEY
  # downloadMode: proxy   # 对象存储不可公网访问时，字节经 MedRouter 转发
  preview:
    enabled: true
    textWindowBytes: 262144     # 文本预览窗口
    imageMaxBytes: 10485760
    pdfMaxBytes: 33554432
  download:
    maxBytes: 0                 # 单文件不设上限
    dailyQuotaBytes: 107374182400
```

完整说明（端点选择、UFile/US3 域名区别、大小上限、排查）见 [`helm/medrouter-chart/README.md`](helm/medrouter-chart/README.md#文件浏览与在线预览s3)。也可以把 AWS shared credentials 文件通过 `extraVolumes` 挂载，并设置 `datasetFiles.credentialsFile`；此时不需要 `existingSecret`。`cubestack-system/cubestack-s3-credentials` 的 `credentials` key 就是这种格式，但跨命名空间不能直接挂载，需要复制到 MedRouter 的命名空间或另建只读凭据。

### 模型与数据集上传

登录用户可在 `/upload` 页面（或调用直传 API）上传模型与数据集文件。浏览器先向后端创建上传会话，再拿预签名 URL 直接 PUT 到 S3，文件字节不经过 MedRouter：

- 文件小于等于分片大小（默认 8 MiB）时使用单次预签名 PUT；更大的文件使用预签名 Multipart，浏览器按 8 MiB 分片并发上传（并发默认 8，`MC_UPLOAD_MULTIPART_SIZE` / `MC_UPLOAD_MULTIPART_THREADS`，代码内分别封顶 8 MiB 与 8）。
- 预签名 URL 默认 10 分钟有效（`S3_PRESIGN_TTL_SECONDS`），每次分片上传前按需签发；上传会话保留 24 小时。
- 断点续传：同一文件、同一目标在会话过期前重新发起上传时，会复用原 Multipart 会话并跳过已完成分片；单文件（≤ 8 MiB）重新上传会从头开始。
- 服务端仅保存上传会话元数据（归属、目标 key、S3 upload id、分片进度），不缓存文件内容；超过 24 小时的未完成会话会在后续初始化时自动 AbortMultipartUpload 清理。
- 私有（`visibility=private`）：`s3://<S3_BUCKET>/models/private/<userId>/<name>/<path>`、`.../datasets/private/<userId>/<name>/<path>`；`<userId>` 取自登录态，不可伪造。
- 公开（`visibility=public`）：`s3://<S3_BUCKET>/models/<name>/<path>`、`.../datasets/<name>/<path>`。
- `name` 为目标名称/版本（如 `qwen3-8b/v1`），`path` 为前缀内的文件相对路径（如 `config.json`、`train/part-0.parquet`）；拒绝绝对路径、`..`、反斜杠与控制字符。
- 上传同样要求 `S3_ENABLED=true` 且凭据具备读、写、分片上传与 `AbortMultipartUpload` 权限。
- 浏览器直传依赖桶的 CORS 配置。当前 US3/UFile 的 CORS 规则需在 UCloud 控制台 → 存储空间 → 跨域设置中配置（通过 S3 API `put-bucket-cors` 写入的规则不一定会被 UFile 预检采用）：来源至少包含站点来源（如 `http://localhost:5173`、`https://www.medrouter.com`），允许方法 `PUT`，允许请求头 `Content-Type`，暴露响应头 `ETag`。未配置时浏览器预检会返回 `Access-Control-Allow-Origin: null`，页面会提示上传中断。
- 旧的流式接口 `POST /api/uploads` 保留作为兼容回退（`GET /api/uploads/status` 返回 `direct_upload=false` 时前端自动使用），同样写入“我的上传”记录。
- 每次成功上传会写入 `uploads` 表，`/upload` 页面的“我的上传”按当前账号列出历史记录：私有文件可下载、删除（删除会同步移除 S3 对象）；私有文件不会出现在公共目录。
- 公开上传可在页面填写展示元数据（模型需架构/量化，数据集需格式）后登记到目录：创建 `ModelVersion` / `Dataset` CR，`spec.storage.s3.uri` 指向 `s3://<S3_BUCKET>/models/<name>` 或 `.../datasets/<name>`；同名版本已存在返回 `409 ALREADY_REGISTERED`。这需要服务账号拥有对应 CR 的 `create` 权限，否则返回 `403 REGISTRATION_FORBIDDEN`。
- 登记时若尚未存在对应 overview，会在 `modelLibrary.overviewNamespace`（默认 `cubestack-system`）创建 overview ConfigMap：`overview-model-<model>` 或 `overview-dataset-<dataset>`，标签 `medrouter.io/overview=true`，`data.overview.yaml` 写入 `model`/`dataset` 与 `description`（未填写描述时回落显示名称）。已有同模型/数据集的 overview 不会被覆盖。该流程需要 overview Role 拥有 ConfigMap 的 `create` 权限。

## API 概览

响应统一为：

```json
{ "success": true, "message": "", "data": {} }
{ "success": false, "code": "INVALID_CREDENTIALS", "message": "Invalid username or password" }
```

业务/校验错误通常使用 HTTP 200 + `success:false`；未登录 401、限流 429、跨源 403、未知错误 500。模型详情在集群健康但模型不存在时返回 404 + `MODEL_NOT_FOUND`。

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/status` | 系统信息、注册/邮箱验证开关、已启用 OAuth 提供商 |
| `GET` | `/healthz` | 数据库连通性检查 |
| `POST` | `/api/user/register` | 注册 `{username,email,password,verification_code}` |
| `POST` | `/api/user/login` | 登录 `{username,password}`，`username` 也可传邮箱 |
| `POST` | `/api/user/auth/logout` | 登出（幂等） |
| `GET` | `/api/user/self` | 当前用户（需登录） |
| `POST` | `/api/verification/send` | 发送注册验证码 `{email}` |
| `GET` | `/api/oauth/:provider/start` | 跳转到 OAuth 提供商 |
| `GET` | `/api/oauth/:provider/callback` | OAuth 回调 |
| `GET` | `/api/models` | 模型库列表（公开；集群异常时 200 + `available:false`） |
| `GET` | `/api/models/:name` | 模型详情（`spec.model` 或 `ModelVersion.metadata.name`；不存在 404） |
| `GET` | `/api/models/:name/files` | 模型目录列表（公开；`ref`、`prefix`、`cursor`、`limit`；不可用时 200 + `available:false`） |
| `GET` | `/api/models/:name/files/download` | 签发某个模型文件的预签名 URL（需登录；`ref`、`path`；`proxy` 模式返回 `mode:"proxy"`） |
| `GET` | `/api/models/:name/files/preview` | 模型文件预览（需登录；文本返回前 256 KiB，图片/PDF 返回 `content_url`） |
| `GET` | `/api/models/:name/files/content` | 同源流式读取图片/PDF（需登录；支持 `Range`；`download=1` 走代理下载） |
| `GET` | `/api/datasets` | 数据集库列表（公开；集群异常时 200 + `available:false`） |
| `GET` | `/api/datasets/:name` | 数据集详情（`spec.dataset` 或 `Dataset.metadata.name`；不存在 404 `DATASET_NOT_FOUND`） |
| `GET` | `/api/datasets/:name/files` | 数据集目录列表（公开；`ref`、`prefix`、`cursor`、`limit`；不可用时 200 + `available:false`） |
| `GET` | `/api/datasets/:name/files/download` | 签发某个文件的预签名 URL（需登录；`ref`、`path`；`proxy` 模式返回 `mode:"proxy"`） |
| `GET` | `/api/datasets/:name/files/preview` | 数据集文件预览（需登录；文本返回前 256 KiB，图片/PDF 返回 `content_url`） |
| `GET` | `/api/datasets/:name/files/content` | 同源流式读取图片/PDF（需登录；支持 `Range`；`download=1` 走代理下载） |
| `GET` | `/api/chat/status` | 智能体是否启用、预设与上传限制（需登录） |
| `POST` | `/api/chat/tasks` | 提交一轮对话 `{prompt,sessionId?,preset?,attachments?}`（需登录） |
| `GET` | `/api/chat/tasks/:id` | 轮询任务状态、回复、工具调用与产物（需登录；按用户隔离） |
| `DELETE` | `/api/chat/tasks/:id` | 请求中止当前轮次（需登录） |
| `GET` | `/api/chat/tasks/:id/files/:key` | 同源代理下载本轮产物（需登录） |
| `POST` | `/api/chat/uploads` | 上传单个附件（multipart，需登录；需配置共享卷） |
| `GET` | `/api/uploads/status` | 上传开关、`direct_upload` 直传能力、单文件上限、分片配置与目录登记能力（需登录） |
| `POST` | `/api/uploads/direct/init` | 创建/续传浏览器直传会话，返回单次 PUT 或 Multipart 会话信息（需登录） |
| `POST` | `/api/uploads/direct/:id/parts` | 为指定分片列表签发预签名上传 URL（需登录，分片数量单次最多 64） |
| `POST` | `/api/uploads/direct/:id/complete` | 校验已上传对象/全部分片并完成 Multipart，写入“我的上传”记录（需登录） |
| `DELETE` | `/api/uploads/direct/:id` | 取消直传会话并清理未完成 Multipart（需登录） |
| `POST` | `/api/uploads` | 兼容回退：上传单个模型/数据集文件（原始文件流，需登录；查询参数 `kind=model\|dataset`、`visibility=private\|public`、`name`、`path`），并记录到“我的上传” |
| `GET` | `/api/uploads/mine` | 当前用户自己的上传记录（按类型/可见性/目标分组，可按 `kind`、`visibility` 过滤） |
| `GET` | `/api/uploads/items/:id/download` | 为本人上传的文件签发下载 URL（校验归属） |
| `DELETE` | `/api/uploads/items/:id` | 删除本人的私有上传文件（同时清理 S3 对象与记录；公开文件共享前缀不可在此删除） |
| `POST` | `/api/uploads/register` | 为公开上传创建 `ModelVersion` / `Dataset` CR 登记到目录（需公共可见、填写必要元数据） |

## 测试

```bash
make test       # go test ./... + vitest
make check      # go vet + tsc + tests
```

- 后端集成测试使用临时 SQLite，覆盖注册/登录/登出、验证码、会话失效与滑动续期、同源校验、OAuth 错误跳转、子路径部署。
- 模型目录测试覆盖版本分组与自然排序、注解回退、兼容规则、存储脱敏、TTL/负缓存/stale 降级与 CRD 错误分类。
- 数据集目录测试覆盖语义分组、版本排序、注解回退、存储脱敏，以及独立缓存与降级路径。
- 数据集文件浏览测试覆盖 S3 列表投影、相对路径与越权校验、错误分类、预签名下载与未登录 401。
- 模型文件浏览复用同一套 `FileService`，测试覆盖模型版本解析、HostPath 不支持、预签名下载与未登录 401。
- 前端测试覆盖安全跳转、表单校验规则、品牌组件，以及模型/数据集的筛选、排序与搜索参数解析。
- DSH 测试覆盖身份透传、错误信封映射、任务/产物 id 校验、用户哈希选路、上传路径越权与清理规则；路由级测试验证未登录 401、附件归属隔离与产物代理下载。
- PostgreSQL 可通过 `SQL_DSN=postgres://... go run .` 手动验证；自动化测试目前只使用 SQLite。

## 安全说明

- 密码使用 bcrypt；会话、验证码和 OAuth state 只存 HMAC，不下发明文。
- Cookie 为 `HttpOnly; SameSite=Lax`，生产默认 `Secure`；所有写请求额外校验 `Origin`/`Referer`。
- 登录、注册、验证码发送均有内存限流（单实例）。多实例部署时需替换为 Redis 等共享限流。
- 当前不提供找回密码、修改邮箱、2FA、Passkey、管理员后台。

## 许可证

本仓库以 [MIT](LICENSE) 许可证发布。

`helm/medrouter-chart/charts/cloudnative-pg` 是 [CloudNativePG](https://github.com/cloudnative-pg/charts) 的 vendored 副本，按其自带的 Apache-2.0 许可证分发（见该目录下的 `LICENSE`）。
