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
