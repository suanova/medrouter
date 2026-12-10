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

1. **模板**。USMS 只能发已审核模板，变量按位置传：`TemplateParams.0` 是验证码，`TemplateParams.1` 是有效期（分钟）。模板文案必须与此顺序一致，否则用户收到的短信内容会错位。申请一条形如「MedRouter 验证码：{1}，{2}分钟内有效。」的模板即可。
2. **签名**。国内号码必填 `USMS_SIGNATURE`，国际号码可留空。
3. **密钥**。`USMS_PUBLIC_KEY` / `USMS_PRIVATE_KEY` / `USMS_PROJECT_ID` 从算丰云控制台获取。SDK 未公开分发，本实现直接走 UAPI HTTP 网关，签名算法已用官方示例向量固化为单元测试（`internal/sms/usms_test.go`）。

## 行为说明

- 号码统一存成 `+8613812345678`；`(86)138...`、`0086138...`、`138...` 都会被归一化到同一形式。
- 验证码哈希绑定了「通道 + 号码」，因此邮箱码不可能在短信通道被兑换。
- 只落库经过验证的号码；邮箱验证关闭时，邮箱仍按旧行为保存但不标记 verified。
- 本地开发用 `SMS_DEBUG_MODE=true`：验证码打到日志，不消耗真实短信。

## 排错：USMS 返回码

网关对拒绝的请求也回 HTTP 200，真正结果在 `RetCode` 里，所以日志形如
`usms: ret_code=172 message=User Not Exists`。

| RetCode | 含义 | 怎么修 |
|---|---|---|
| 170 | 缺失 API 签名 | 请求没带 `Signature` |
| 171 | API 签名错误 | `USMS_PRIVATE_KEY` 错、公私钥写反、或值里多了空格/换行 |
| 172 | 账号不存在 | `USMS_PUBLIC_KEY` 错（最常见：把 Secret 填进了 PublicKey、或复制时带了换行） |
| 290 / 291 | 项目未授权 / 无该 Action 权限 | 让主账号把项目授权给这个子账号 |
| 292 | 项目不存在 | `USMS_PROJECT_ID` 填错；主账号可留空，留空时客户端不会发这个参数 |
| 18013 | 短信余量不足 | 买套餐包 |
| 18014 | 部分号码无效 | 号码格式，见下 |
| 18016 | 签名未申请或未过审 | 申请 `USMS_SIGNATURE` 对应的签名 |
| 18017 | 模板不存在或未过审 | `USMS_TEMPLATE_ID` 指向未过审模板 |
| 18018 | 模板参数与模板不匹配 | 变量个数/顺序不对，见上文「模板」 |

**号码格式**：接口文档要求 `(86)13812345678`，括号里是国际区号，中国写 `86` 或 `0086` 都行；不带区号的裸号按国内号码处理。库里存的是 E.164（`+8613812345678`），`internal/sms` 在发请求前会转成 `(86)13812345678`。直接拿 `+86...` 去调网关会被判成非法号码。

**签名算法**：参数按名升序拼成 `key+value`，末尾接私钥，取 SHA1 的**十六进制**小写串（不是 Base64）。官方向量见 `internal/sms/usms_test.go`：`Action=DescribeUHostInstance / Limit=10 / PublicKey=ucloudsomeone@example.com1296235120854146120 / Region=cn-bj2` + 示例私钥 → `cba5cf5ec4d4233d206b1b54951e3787350a642f`。
