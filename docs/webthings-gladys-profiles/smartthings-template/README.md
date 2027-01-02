# SmartThings 单设备只读监测（HTTP Poll 免费模板）

现有 HTTP 主动采集 1.1.1 可复用 SmartThings 单设备 status 接口，不另安装连接器。此模板提供单个已获授权设备的 main component 属性读数，手工配置，不自动发现设备、自动续期、下发命令或访问安防状态。

## 厂商服务的费用与授权（2027-01-01 核对）

ThingsPanel 模板免费，不表示三星云 API 免费。按照 [SmartThings 官方 API 计划](https://developer.smartthings.com/smartthingsapi)：
- 个人开发者计划显示 US$4.99/月（未含税），月 100,000 次 API 调用、至多 10 个安装应用，只用于个人家庭；实际地区可用性和费用以厂商为准。
- 为自己的客户提供服务需了解 Business 计划的使用量计费/商业授权，官方起始档面向月百万调用。不要以个人计划代替商业服务授权。
- [新 PAT](https://developer.smartthings.com/docs/getting-started/authorization-and-permissions) 有效期 24 小时，仅适合业主自己的短期诊断；第三方产品持续访问需使用 [API Access App 的 OAuth 授权](https://developer.smartthings.com/docs/service-integrations/get-started) 并安全轮换令牌。本模板不代为注册、充值或换取令牌。若收到 402，需检查厂商计划额度；401 应重新核对凭据及授权，不能通过反复请求规避。

当前未验证实际厂商账户、使用量或正式 OAuth 应用。不能保证上游 API 对所有用户免费可用。

## 配置已有单设备监测

1. 从 ThingsPanel 官方签名目录安装 HTTP Poll 1.1.1，管理员只允许合法、授权 SmartThings API 的出口，使用标准 TLS 并落实租户网络隔离。不要为了域名地址变化而扩大到任意公网范围。
2. 在服务接入点填 [示例](smartthings-voucher.json) 的内部 `poll_config`。将 endpoint 与 static_device_id 中的两个全零 UUID 都替换成 owner 明确获准的同一设备 ID。只调用 `GET https://api.smartthings.com/v1/devices/{deviceId}/status`。
3. 表单选择 bearer 并在受保护认证字段输入实际已授权访问令牌；模板及 URL 不含有效凭据。依据型号 capability 选择要监测的字段。
4. 发现并绑定单设备只读模板，核对当前值、历史和单位。缺少的可选字段不记为零。无有效字段、401/403/402 时不能把缓存当新测量。

| 标识 | 含义 |
|---|---|
| switch_state | main 开关状态原始字符串 |
| temperature_reported / temperature_unit | 温度值与厂商报告的单位 |
| humidity_reported / battery_reported | 相对湿度与电池值 |
| power_reported / power_unit | 功率值与厂商报告的单位 |

不要在单位缺失时推测摄氏度或瓦特；设备多个 capability 的时间可能不同，模板使用采集时间，不宣称设备独立观测时间。已有软件合成测试通过状态映射，但未进行真实厂商 API 或实机验证。源接口与选择设备最小授权：[官方设备查询](https://developer.smartthings.com/docs/service-integrations/query-and-list-devices)。

## 持续集成路线（规划，不是当前功能）

用户主动完成 OAuth 授权，默认只请求明确选择设备的只读范围；严格区分读与执行权限。密钥、refresh token、每租户授权和撤销应由正式服务身份及凭据管理设施保护，使用官方 [Token Management](https://developer.smartthings.com/docs/service-integrations/token-management) 安全轮换。与已有控制候选保持分离，先完成真实授权、撤销、过期、限额、租户隔离及读回验收，不用 PAT 充当生产 OAuth。对于个人自托管方案，按厂商条款使用用户自己的授权；业务版再独立评估上游费率和按量接入权益。
