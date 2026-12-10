# 短信验证（算丰云 USMS）

注册验证码默认走**手机短信**（算丰云 USMS），邮箱验证保留但默认关闭。两个通道可以同时开启，用户注册时任选其一；默认选中手机号。

默认值：`SMS_VERIFICATION_ENABLED` 在非生产环境为 `true`（配合 `SMS_DEBUG_MODE=true`，验证码只打日志），生产环境必须显式开启并同时提供 USMS 凭据、模板 ID，否则应用拒绝启动。`EMAIL_VERIFICATION_ENABLED` 默认 `false`。

## 代码位置

| 关注点 | 位置 |
|---|---|
| 通道无关的验证码状态机（校验、冷却、尝试次数、事务内消费） | `internal/service/verification.go` |
| 号码归一化与校验（统一存 E.164） | `internal/common/validate.go` |
| 短信 provider 抽象 + USMS 客户端 | `internal/sms/` |
| 通道字段与用途常量 | `internal/model/verification.go` |
| 注册时的通道选择 | `internal/service/user.go` |

## 接入前必须确认的三件事

1. **模板**。USMS 只能发已审核模板，变量按位置传，**个数必须与模板完全一致**：模板只有一个 `{1}` 时多传一个参数会被网关拒绝（`18003 Invalid parameter [TemplateParams]`）。`USMS_TEMPLATE_PARAMS` 用占位符描述这个列表，默认 `{code}`；模板同时在文案里放有效期时写 `{code},{minutes}`。换模板就要同步改这一项。当前使用的模板只有一个变量（见 `QueryUSMSTemplate`），文案里写死了「5分钟内有效」，所以不需要 `{minutes}`。
2. **签名**。国内号码必填 `USMS_SIGNATURE`，国际号码可留空。
3. **密钥**。`USMS_PUBLIC_KEY` / `USMS_PRIVATE_KEY` / `USMS_PROJECT_ID` 从算丰云控制台获取。发送走 UCloud 官方 Go SDK（`github.com/ucloud/ucloud-sdk-go` 的 `services/usms`），参数拼装、签名和响应解析都由 SDK 负责，与官方示例程序的代码路径一致。

## 行为说明

- 号码统一存成 `+8613812345678`；`(86)138...`、`0086138...`、`138...` 都会被归一化到同一形式。
- 验证码哈希绑定了「通道 + 号码」，因此邮箱码不可能在短信通道被兑换。
- 只落库经过验证的号码；邮箱验证关闭时，邮箱仍按旧行为保存但不标记 verified。
- 本地开发用 `SMS_DEBUG_MODE=true`：验证码打到日志，不消耗真实短信。
- 模板文案里写死的有效期要和 `VERIFICATION_CODE_TTL_SECONDS` 保持一致。当前模板写的是「5分钟」，而 TTL 默认 600 秒（10 分钟）：要么把 TTL 调成 300，要么换一条把有效期作为 `{2}` 的模板并配置 `USMS_TEMPLATE_PARAMS={code},{minutes}`。

## 排错：USMS 返回码

网关对拒绝的请求也回 HTTP 200，真正结果在 `RetCode` 里，所以日志形如
`usms: api:\n[server.RetCodeError] 172 : User Not Exists`。

| RetCode | 含义 | 怎么修 |
|---|---|---|
| 18003 | 参数不合法（常见于 `TemplateParams`） | 变量个数/占位符与已审核模板不一致，见上文「模板」 |
| 170 | 缺失 API 签名 | 请求没带 `Signature` |
| 171 | API 签名错误 | `USMS_PRIVATE_KEY` 错、公私钥写反、或值里多了空格/换行 |
| 172 | 账号不存在 | `USMS_PUBLIC_KEY` 错（最常见：把 Secret 填进了 PublicKey、或复制时带了换行）；或 `USMS_ENDPOINT` 指向了同 IP、不同 Host 的租户分区，账号只存在于 `api.ucloud.cn`——留空用 SDK 默认值即可 |
| 290 / 291 | 项目未授权 / 无该 Action 权限 | 让主账号把项目授权给这个子账号 |
| 292 | 项目不存在 | `USMS_PROJECT_ID` 填错；主账号可留空，留空时客户端不会发这个参数 |
| 18013 | 短信余量不足 | 买套餐包 |
| 18014 | 部分号码无效 | 号码格式，见下 |
| 18016 | 签名未申请或未过审 | 申请 `USMS_SIGNATURE` 对应的签名 |
| 18017 | 模板不存在或未过审 | `USMS_TEMPLATE_ID` 指向未过审模板 |
| 18018 | 模板参数与模板不匹配 | 变量个数/顺序不对，见上文「模板」 |

**号码格式**：接口文档要求 `(86)13812345678`，括号里是国际区号，中国写 `86` 或 `0086` 都行；不带区号的裸号按国内号码处理。库里存的是 E.164（`+8613812345678`），`internal/sms` 在发请求前会转成 `(86)13812345678`。直接拿 `+86...` 去调网关会被判成非法号码。

**签名算法**：由 SDK 负责（参数按名升序拼成 `key+value`，末尾接私钥，取 SHA1 的十六进制小写串）。不要再在业务代码里手写这套协议，签名对不上时先查密钥值本身（空格/换行/公私钥写反），而不是重算算法。
