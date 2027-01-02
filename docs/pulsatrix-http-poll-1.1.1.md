# Pulsatrix 控制器三相监测接入指南

[English](pulsatrix-http-poll-1.1.1.en.md)

复用现有 ThingsPanel HTTP 主动采集插件（P001，1.1.1），无需独立插件或设备模板。适用于业主已经授权的 Pulsatrix 控制器充电计量与交易状态监测。

## 先决条件

- 业主管理员启用官方 [REST/WS API](https://docs.pulsatrix.com/docs/rest-ws-api) 和合法 Basic/Bearer 认证；使用经过授权、证书有效的 HTTPS 入口。如设备自身只提供 HTTP，需业主提供合法保护入口，不能将明文认证暴露公网、关闭 TLS 验证或使用测试 CA。
- 按[安装指南](marketplace-1.1.1.md)安装现有 HTTP 主动采集插件，配置必填的 `HTTP_POLL_ALLOWED_CIDRS` 为真实授权目标的最小网络范围，不使用全网 CIDR。
- 在同一租户建立两个独立设备和接入凭证；为各自分配不同而稳定的设备 ID。仅配置固定的 GET 路径，不带查询参数，不开通控制、limits 或配置 API。
- 原版 CE 1.4.10（后端 1.4.9）的普通 voucher 和密码控件不是密钥保险库。以下 Basic/Bearer 是隔离合成验收的假凭据用法，禁止填入真实 Pulsatrix 管理密码或 API token。实际有认证的目标仅在业主提供并独立验明专用安全入口时接入：上游密钥在 voucher 外，固定唯一上游、限定两个 GET、禁止查询、请求体、写入、重定向和其他路由；验证 HTTPS、租户隔离及出口策略，不关闭设备原有认证。仅当该隔离监测入口明确由业主授权为无认证入口时才选 `auth_type=none`。否则暂不使用真实认证接入。

## 配置示例

### P081_CHARGING

在 `poll_config` 中粘贴以下单行 JSON（替换域名和本租户独立设备 ID）：

```json
{"endpoint":"https://operator-approved.example.invalid/api/v1/charging","interval_seconds":10,"static_device_id":"OWNER-REPLACE-P081-CHARGING","fields":[{"key":"power","path":"/lastActivePower","unit":"W"},{"key":"energy","path":"/energyImported","unit":"kWh"},{"key":"frequency","path":"/frequency","unit":"Hz"},{"key":"voltage_l1","path":"/voltage/0","unit":"V"},{"key":"current_l1","path":"/amperage/0","unit":"A"},{"key":"voltage_l2","path":"/voltage/1","unit":"V"},{"key":"current_l2","path":"/amperage/1","unit":"A"},{"key":"voltage_l3","path":"/voltage/2","unit":"V"},{"key":"current_l3","path":"/amperage/2","unit":"A"}],"auth":{"type":"none"}}
```

仅在隔离合成测试中，认证表单使用 `auth_type=basic`，填写模拟用户名和密码；其余认证字段置空。真实现场遵循上述凭据边界。九个监测值：总有功功率 W、累计导入电量 kWh、频率 Hz、L1/L2/L3 三相电压 V 和电流 A。三相数组任何必填值缺失时不产生样本。

官方 [Charging API](https://docs.pulsatrix.com/docs/controller/rest-ws-api/v1-charging)。

### P081_TRANSACTION

在 `poll_config` 中粘贴以下单行 JSON（替换域名和本租户独立设备 ID）：

```json
{"endpoint":"https://operator-approved.example.invalid/api/v1/transaction","interval_seconds":10,"static_device_id":"OWNER-REPLACE-P081-TRANSACTION","fields":[{"key":"state","path":"/state"},{"key":"vehicle_status","path":"/vehicleStatus"},{"key":"controller_status","path":"/chargeControllerStatus"}],"auth":{"type":"none"}}
```

仅在隔离合成测试中，认证表单使用 `auth_type=bearer`，填写模拟令牌；其余认证字段置空。真实现场遵循上述凭据边界。三个状态直接保留厂商字符串，不自行推导控制状态或计费状态。官方 [Transaction API](https://docs.pulsatrix.com/docs/controller/rest-ws-api/v1-transaction)。

### 凭证长度与保密

实际完整表单（含六个字段）有 999 长度上限。以上示例域名和 ID 使用紧凑单行 JSON；合成验收的用户名 9 字符、Basic 密码 64 ASCII 字符时，充电表单 965 字节；Bearer 128 ASCII 字符时，交易状态表单 610 字节。相同充电表单若改为 128 ASCII 字符 Bearer 则为 1021 字节，超出上限，不属于本次支持组合。调整地址/ID及合成测试凭据时须再次核对完整序列化长度，确保字符及 UTF-8 字节都不超限；实际部署只填入经授权的非秘密配置，必要时选用业主正式短主机名/ID，而非截短凭证或删掉必填监测点。不应将密码、Token 与完整凭证表单复制到日志、工单、公共模板或文档。

## 验收边界

采集周期示例 10 秒。两条固定 GET 独立采集，接口错误只阻止该设备的新数据，恢复后正常上传；不能证明无时间戳源数据的源端新鲜度、逐次状态事件、跨接口原子性或无丢失采集。无设备控制，付费高级范围不在本次交付中。

[CI 52864721898](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52864721898) 已通过 ThingsPanel 1.4.10 独立合成平台验收：P001 1.1.1 已发布应用二进制保持一致，仅测试环境使用独立、合法校验证书的合成 CA 覆盖层和测试目录，真实租户发现/绑定、当前值/历史/在线、缺相与认证错误独立拒收、零值恢复、解绑与停用全部通过。这里不声称原签名包可直接信任合成 CA，也不证明普通 voucher 可安全存储真实凭据，不声称真实 Pulsatrix 设备、具体固件或付费控制通过现场验收。部署到现场前请业主核对设备数据接口、身份、证书及凭证。
