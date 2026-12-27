# ThingsPanel 网上国网插件

通过网上国网 95598 网页授权会话，查看家庭电力户号的余额和历史欠费。

[在 ThingsPanel 资源中心查看插件](https://r.thingspanel.cn/marketplace/plugins/device/stategrid-power)

## 在 ThingsPanel 中接入

1. 管理员在平台可安装列表中查找 `stategrid-power`，安装并确认服务运行。
2. 租户打开「设备接入 → 三方接入」，选择插件并新建接入点。按本文填写参数，将敏感凭据保存在受控配置中。
3. 保存并发现设备，选择目标户号并绑定。打开设备详情，核对读数和单位，再等一次上报，检查更新时间。

## 支持范围

- 发现已授权会话下的电力户号。
- 采集 `balance_yuan`（余额，元）和 `arrears_yuan`（历史欠费，元）。接口确实未返回某项数值时会省略该字段。没有可用数值或响应不符合预期时返回错误，不填造数据。
- 只处理家庭电力户号，排除标记为 `elecTypeCode=05` 的无关类型。
- 请求最多等待 20 秒，响应体限制为 2 MiB，并校验 HTTP 状态、JSON 格式、网关码及业务结果码。
- 生产请求固定使用 `https://www.95598.cn/api`。没有自定义生产地址设置。

目前不包含账号密码登录、自动换取或续期访问令牌、滑块/安全挑战处理、日用电量、月度账单、充值、付款或设备控制。访问令牌过期后，需由授权流程提供新的会话数据。

## 会话配置

平台接入点配置需要以下字段：

| 字段 | 含义 |
| --- | --- |
| `source_id` | ThingsPanel 接入点的稳定唯一编号。绑定后不要随意更改 |
| `key_code` | 国网网页会话 `keyCode` |
| `token` | 已授权国网会话 token |
| `access_token` | 有效的 Bearer 访问令牌 |
| `access_deadline` | 访问令牌失效时间，Unix 秒 |
| `user_info` | 会话中的 `userInfo` 对象，至少含 `userId`，可选 `loginAccount` 或 `nickname` |
| `public_key` | 可选的服务端 SM2 公钥，未提供时使用插件内置的默认公钥 |

这些字段是敏感凭据。只导入由账号持有人或其授权流程取得的会话，不要把真实 token、账号资料或户号提交到仓库。`token` 和 `access_token` 不会写入日志。插件使用国网 SM2/SM3/SM4 信封格式传输会话请求，不改变接口安全校验。

发现设备后，每个户号的协议配置使用 `remote_id`。

[许可证](LICENSE) · [版权与修改声明](NOTICE)
