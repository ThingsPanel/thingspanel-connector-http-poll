# HTTP 主动采集 1.1.0

Apache-2.0 免费基础插件。适用于已授权的 HTTP/HTTPS JSON 设备接口与厂商 API 的主动采集。公开镜像使用不可变摘要：
`ghcr.io/thingspanel/thingspanel-connector-http-poll@sha256:759e77b76af9941b904c61cc953ec90aa2fbbf22f3e2404727827888d50504fd`，支持 Linux amd64、arm64。

## 安装及采集
1. 由 ThingsPanel 管理员按 Connector Kit 的签名安装规范选择已核验的镜像以及对应平台架构，配置专属网络范围 `HTTP_POLL_ALLOWED_CIDRS`（不允许 /0），例如实际授权设备的单个 /32 或专用网段。不要加入平台管理网络、容器网络或云元数据地址。
2. 创建服务接入点，填写 HTTP(S) GET 地址、轮询间隔、认证方式和授权凭据；凭据在服务接入配置维护，不进入设备模板。
3. 按设备实际返回的 JSON 配置 records_path、设备唯一标识、fields 中的 JSON Pointer、比例、偏移、单位和必要字段。
4. 发现设备、绑定已发布的物模型，核对当前值、历史数据、时间和在线状态。解绑后不再采集。完整字段说明见 [README](../README.md)。

## 兼容与控制限制
- 当前正式 CE 1.4.10（后端 1.4.9）安装时保持默认采集模式，不启用下行。已有只读设备模板不需要重做。
- 新的受控下行代码必须依赖包含后端 PR [#323](https://github.com/ThingsPanel/thingspanel-backend-community/pull/323) 及数据库迁移 028 的正式发行版，并由平台运营方配置受管身份、租户隔离网络和对应已发布的控制模板。旧平台不运行这些控制命令。
- WLED 开关与亮度、AirGradient ONE 旧 3.x 适用型号显示/LED亮度在隔离平台配合合成设备通过验证；SmartThings main switch 仅通过隔离协议测试。未做物理设备验收，不宣称所有型号支持写入；能源计量属性不变成可写。
- [精确公开镜像候选端到端验证](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52284538791)。独立的 [现行正式 CE 兼容性验收](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52288369360) 使用同一镜像。ARM64 镜像摘要及构建已经核验，平台运行验收仅 AMD64。
- 不开启任意 HTTP 写入，不更改网络、校准、并网、电池或其他未经验证参数。

## 常见问题
**为什么设置后仍然只有读数？** 现行正式底座缺少新的受管控制授权接口；继续使用正常采集，等待正式底座和配套控制模板发行，不用测试配置强行开启。

**如何排查采集失败？** 检查授权设备地址、允许运行网络、TLS 证书、认证和 JSON Pointer；不要通过关闭 TLS 验证或放大网段来修复。
