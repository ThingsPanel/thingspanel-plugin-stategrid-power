# ThingsPanel 网上国网插件

[在 ThingsPanel 资源中心查看网上国网用电账户的接入说明](https://r.thingspanel.cn/marketplace/plugins/device/stategrid-power)

本插件通过网上国网 95598 网页接口，读取当前已授权会话可访问的电力户号，并采集一个户号的账户余额和历史欠费金额。它不会登录、代付或发送任何控制指令。

## 当前可用范围

- 发现已授权会话下的电力户号。
- 采集 `balance_yuan`（余额，元）和 `arrears_yuan`（历史欠费，元）。接口确实未返回某项数值时会省略该字段。没有可用数值或响应不符合预期时返回错误，不填造数据。
- 只处理家庭电力户号，过滤上游参考实现标记为 `elecTypeCode=05` 的无关类型。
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
| `public_key` | 可选的服务端 SM2 公钥，未提供时使用上游实现当前的默认公钥 |

这些字段是敏感凭据。只导入由账号持有人或其授权流程取得的会话，不要把真实 token、账号资料或户号提交到仓库。`token` 和 `access_token` 不会写入日志。插件使用国网 SM2/SM3/SM4 信封格式传输会话请求，不改变接口安全校验。

发现设备后，每个户号的协议配置使用 `remote_id`。模拟用例见 [`live/case.json`](live/case.json)。

## 本地模拟验证

模拟器只返回固定的合成户号和合成金额，不访问国网。需要 Python 3 标准库，无第三方 Python 包。

终端一启动模拟器：

```sh
python3 live/sim.py
```

模拟器监听 `0.0.0.0:19598`，主机名约定为 `sim-stategrid-power`。若插件容器和模拟器容器位于同一网络，请给模拟器容器配置网络别名 `sim-stategrid-power`。本机直接跑插件时可用 `localhost`。

终端二显式构建模拟版并指向本地模拟器：

```sh
TP_STATEGRID_TEST_API_BASE=http://localhost:19598/api go build -tags tpsim -o stategrid-power-sim .
```

如在容器网络中运行，将地址改为 `http://sim-stategrid-power:19598/api`。只有带 `tpsim` 构建标签的二进制会读取 `TP_STATEGRID_TEST_API_BASE`，并且只接受模拟主机名或本机地址。普通生产构建忽略该变量，固定走官方 HTTPS 地址。

模拟会话字段使用 `live/case.json` 中的合成值。模拟器的预期采集结果是 `balance_yuan=26.4`、`arrears_yuan=0.0`。该结果不是任何真实电力户号的数据。

## 测试

[模拟验证记录与适用范围](docs/validation.md)列出了已通过的测试和仍需真实账号确认的项目。

```sh
GOMAXPROCS=2 go test ./...
GOMAXPROCS=2 go test -tags tpsim ./...
```

测试覆盖会话有效性、发现与余额采集、会话头和请求体凭据保护、业务错误、缺少数值及 SM4 解密校验。

## 许可证与来源

本插件以 GPL-3.0-only 授权。国家电网协议行为参考 Feiyudevs/MiHomeHub 中的 `StateGridUtilityProvider.cs`，参考版本为 `a73bd5937b8a4578ea0eda41739b5fb4fdfba292`。本适配器保留上游归属，并在相关文件标出修改声明。细节见 [`NOTICE`](NOTICE) 和 [`LICENSE`](LICENSE)。
