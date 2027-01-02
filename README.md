# ThingsPanel HTTP 主动采集插件（P001）

免费基础插件。由插件主动请求经授权的 HTTP(S) **GET** JSON 接口，并按设备模板映射遥测。不是既有 HTTP POST 设备上报插件，也不是设备向旧 HTTP 插件长轮询命令的模式。

**1.1.1 使用说明：** 保留原有采集能力，新增可选源数据有效期和严格整数业务状态校验。现行正式 CE 1.4.10 默认监测、不启用命令；WLED 与 AirGradient ONE 受管下行需要正式兼容后端、正确授权模型和设备授权。免费使用；现场核对设备型号与固件。examples 仅供配置参考。

详见 [1.1.1 安装与使用说明](docs/marketplace-1.1.1.md)，含不可变双架构镜像、现场配置、可选校验及控制兼容边界。通过管理员已审核的签名安装目录使用对应版本；未获正式发布的模板不应直接用于生产。

设备接入实例：[batterX Home / liveX 本地监测](docs/batterx-http-poll-1.1.1.md) · [English](docs/batterx-http-poll-1.1.1.en.md)。

[Hardy Barth Salia 基础监测](docs/salia-http-poll-1.1.1.md) · [English](docs/salia-http-poll-1.1.1.en.md)。

[LEKTRI.CO 基础监测](docs/lektrico-http-poll-1.1.1.md) · [English](docs/lektrico-http-poll-1.1.1.en.md)。

[V2C Trydan 基础监测](docs/trydan-http-poll-1.1.1.md) · [English](docs/trydan-http-poll-1.1.1.en.md)。

[Pulsatrix 三相与交易状态监测](docs/pulsatrix-http-poll-1.1.1.md) · [English](docs/pulsatrix-http-poll-1.1.1.en.md)。

## 1. 接入配置

插件按 service-access 安装。租户将相应型号模板的 `poll_config` 对象序列化为 JSON，粘贴到服务接入表单的采集 JSON 字段，替换文档地址和设备标识；也接受机器导入的 `poll_config` 对象。无认证采集和隔离模拟流程不变。真实厂商密码、令牌和管理凭据不得写入普通服务接入凭证（voucher）、`poll_config`、设备模板、仓库、发现结果或安装清单。

| 字段 | 配置 |
|---|---|
| endpoint | 完整 HTTP(S) URL；采集使用 GET，无 URL userinfo、fragment 或敏感 query 参数；不跟随任何重定向 |
| auth | `{"type":"none"}`、basic、bearer、header；表单支持 auth_type、auth_username、auth_password、auth_token、auth_header_name 覆盖模板认证（合成测试使用假值）。原版 CE 1.4.10（后端 1.4.9）普通 voucher 的密码控件仅遮挡显示，不是密钥保险库；真实有密钥的接入须使用独立验证的安全凭据路径，参见下方说明 |
| interval_seconds / timeout_seconds | 默认 15s / 5s，允许 5..86400 / 1..30s |
| records_path | RFC 6901 JSON Pointer；空串表示响应根；目标可为对象或记录数组 |
| device_id_path / static_device_id | 二选一；前者是相对记录的 Pointer，后者为手动指定稳定标识（仅单条记录）。单个 IAMMETER 多通道应使用不同静态 ID；APsystems 使用响应 deviceId |
| name_path | 可选，相对记录 Pointer；默认使用设备标识 |
| success_path / success_value 或 success_value_integer | 可选，必须与二选一的字符串或 JSON 整数状态配对；严格匹配根响应，拒绝错误类型/缺失/不匹配。已有字符串模板不变。1.1.1 新增。 |
| freshness | 可选、默认不启用；按厂商文档指定真实 timestamp 或 age 和最大有效期，拒绝缺失、未来、过期及缓存失效样本。详见[使用说明](docs/marketplace-1.1.1.md#新功能数据源有效期)。 |
| timestamp_path / timestamp_mode | 可选，设备观测时间 RFC3339、Unix 秒或 Unix 毫秒；未指定使用采集器 UTC 起始时间，不虚构设备时钟 |
| fields | 至多 128 个 {key, path, scale, offset, unit, required}；key 仅字母数字下划线且字母开头；单位字段有值时按数字处理；默认 scale=1、offset=0、required=true；支持数字字符串、数字、JSON bool/string，缺失/null/无效必选字段不生成测量 |
| sum_paths | 与 field.path 互斥，可将最多 16 个相对 JSON Pointer 数值相加，再应用倍率和偏移；任一必要项异常即失败 |
| pagination | 默认 none；page 使用 page_param（默认 page）、start_page（默认 0）、has_more_path（根响应布尔值）；cursor 使用 cursor_param、next_cursor_path（根响应字符串/整数，null/空串结束）。需要 device_id_path，max_pages 默认 10、最大 50，每页请求至少间隔 1s，重复 ID/cursor 或越界整轮不产生不完整数据 |

例：[APsystems 本地模拟](examples/ez1-voucher.json)、[IAMMETER](examples/iammeter-voucher.json)、[Bearer 认证与分页](examples/pagination-voucher.json)。示例地址和设备 ID 由租户替换；认证示例仅用合成账号/假密钥。配置入口不会把 API 密钥复制进设备级 protocol_config；后者只包含 remote_id。设备编号由接口来源、认证用户名和远端 ID 哈希构成；跨账号使用同一 URL 时应确保设备远端标识在本租户服务接入范围内唯一。修改接口 URL、用户名可能改变发现编号，令牌轮换不改变编号。

### 生产凭据使用边界

原版 CE 1.4.10 的普通接入配置可由获授权的租户接口读取；密码表单控件并不证明存储或读回有秘密保护。不要在 `auth_password`、`auth_token` 或嵌套 `auth` 中保存真实厂商/API/设备管理密钥。无认证接口仅在业主确认其授权且网络隔离后使用；需要认证的真实接口，仅在有独立验证的业主控制路径时接入，保证上游密钥不进入 voucher，运行身份、唯一上游及允许的 GET 路径均受限，正常证书验证、租户隔离和出口限制不变。可由业主提供专用授权网关，但不得公开无认证入口或关闭原设备认证。无法满足条件时先保留合成测试或已授权的无认证监测，不将测试认证验收当生产密钥存储验收。已录入真实密钥的场景由业主核对权限、迁移及轮换。

## 2. 采集、故障与资源控制

启动时调用 SDK ServiceAccessList 读取服务绑定，平台通知触发重新对账，正式安装每 10s 重新读（源码运行默认 60s）；绑定新增/配置更新/凭据轮换建立新 generation，旧工作结果丢弃；解绑后停止上报和 MQTT 会话。SDK 管理身份被拒绝时清空绑定并停止对账（需重启更新的托管身份）。非认证性的暂时管理接口失败保留最后成功绑定，因此上线前必须验证目标平台解绑通知和租户隔离。

MQTT 通过平台分配的每设备 token 作为用户名连接 broker，QoS1 上报 `devices/telemetry`（包括 observed_at）、`devices/status/<device_id>`，在线 1、失败 0；缺失字段或 HTTP/JSON/业务失败时不写遥测，真实 0 保持 0。按精确配置及认证凭据隔离有界状态，每组缓存和间隔限制请求，429/503 Retry-After 与连续失败退避；最多 8 个活跃组、512 组状态、单次 JSON 4MiB / 10,000 记录，不因 MQTT 暂时失败缓存并重放旧测量。下一正常周期恢复连接与在线状态。多份不同映射配置可能产生各自请求，若设备限速严格请提高间隔。

### 必须由运维控制访问边界

- 托管模式 **必须**设置运维下发的 `HTTP_POLL_ALLOWED_CIDRS`（逗号分隔，例如实际设备网段或单一目标 /32），不允许 /0，未配置时拒绝启动；非托管默认仅允许环回模拟器。连接前固定解析后校验目的地址，禁止 link-local、multicast、unspecified，禁用环境 HTTP 代理，不跟随重定向；TLS 使用标准证书校验。不得把容器、平台后端、管理网络或云元数据网段列入允许范围。
- 内置 allowlist 是进程级，不等于多租户网络隔离。共享平台必须在目标环境创建**租户隔离设备网段/实例、网络出口策略及内部回调隔离**，限制可达接口与端口，只允许授权设备/API。不得向不受信任租户开放通用共享网络可达服务；未验该边界前禁止部署。
- 正式环境的管理 token、设备 MQTT token 和第三方凭据分开管理；第三方真实密钥不得进入普通 voucher。HTTPS 必须验证证书；具体厂商仅有本地 HTTP 时，仅可在授权隔离网络通过符合上节要求的独立路径采集，不跨公网传输明文凭据。接口响应、错误 URL、认证凭据不写插件日志。
- SDK 发现路由包含 voucher GET 查询参数，仅在受控平台内部网络开放，并使代理/访问日志过滤查询参数。平台权限及 broker ACL 由管理员配置并核对。

## 3. 本地运行（仅隔离模拟）

Go 1.22+；可选本机 mosquitto 可执行文件用于测试自动创建临时 loopback broker。

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...

# 分别打开两个终端，仅 localhost
MOCK_LISTEN_ADDR=127.0.0.1:18081 go run ./cmd/mock-service
CONNECTOR_SERVICE_IDENTIFIER=http-poll CONNECTOR_INSTANCE_ID=local-demo \
CONNECTOR_LISTEN_ADDR=127.0.0.1:19001 \
HTTP_POLL_ALLOWED_CIDRS=127.0.0.1/32 go run .

curl http://127.0.0.1:19001/health
curl http://127.0.0.1:19001/api/v1/form/config
curl --get http://127.0.0.1:19001/api/v1/plugin/device/list \
  --data-urlencode "voucher@examples/ez1-voucher.json"
```

本地不设置实际平台后端/凭据/MQTT，就不会自动连接任何真实平台。mock API 样本是根据版本化协议说明构造的测试数据，不是真机抓包。可运行 T001/T007 所有实际交付的 13 个 profile：

```bash
TP819_TEMPLATE_DIR=/path/to/connector-kit/artifacts/tp819-v2/batch01/templates \
  go test -v -run TestTP819Batch01TemplateProfiles
```

## 4. 安装配置

`device-connector.yaml`、`plugin-catalog-entry.example.json` 是安装配置示例，稳定 ID/connectorKey/runtime 标识均为 http-poll。镜像、image_id、运行实例名和地址、broker ACL 前缀、允许目标 CIDR 均需目标运营方确认，不能原样当成可发布目录。安装镜像须按平台架构生成并验摘要和非 root 运行环境。安装请使用 ThingsPanel 已批准的正式签名目录；控制必须使用正式支持受管命令授权的兼容后端。

```bash
# 本地开发构建示例，不用于正式安装
docker build --build-arg APP=connector -t http-poll:1.1.1-local .
docker image inspect --format '{{.Id}}' http-poll:1.1.1-local
```

运行时：

- CONNECTOR_SERVICE_IDENTIFIER=http-poll；平台签发的 CONNECTOR_INSTANCE_ID 和 TP_PLUGIN_RUNTIME_TOKEN(_FILE)
- THINGSPANEL_BACKEND_URL、TP_MQTT_BROKER（受管内部服务）
- HTTP_POLL_ALLOWED_CIDRS（运维设置精确网络边界）
- SERVICE_SYNC_INTERVAL（正式安装为 10s；源码运行默认 60s，最小 5s）
- 服务回调内部 9001；健康路径 /health；正式目录的 MQTT ACL 前缀为 plugin/http-poll/

导入设备模板后，租户配置接入点、发现/选择设备、绑定到只读物模型、核对设备详情遥测；配置时核对正常值、零值、异常恢复、身份和授权隔离，以及实际设备字段、单位、方向与时间。只读模板无需写入；控制模板须对应验证的型号与操作。

## 5. 依赖、溯源与许可

- Connector Kit service-go 模板，起点仓 HEAD efa8763（工作树中的 README/.dockerignore 为已有非本任务变更），本仓独立实现通用 GET 功能。SDK v1.1.0、Paho v1.5.0 见 go.mod。
- 当前开发任务《TP-819-v2》，P001、T001、T007。模板参考固定 evcc 提交 458a0261dd771587cf944ce4dc2971eade9f9942 的 meter/apsystems-ez1.yaml 与 meter/iammeter-1p.yaml；本通用插件未搬运 evcc 代码、不实现 evcc 排除许可的受赞助功能。实际型号来源、许可与点位以设备模板的 source_items 为准。
- 本插件源码公开与镜像发布获项目所有者授权；免费产品策略不等于其他独立组件的授权。
- [验收记录](docs/acceptance.md)、[测试命令日志](docs/test-results.txt)。

## 许可证与依赖声明

本插件的第一方代码按 Apache-2.0 许可；第三方依赖保留各自的许可证及声明，见 `LICENSE`、`NOTICE` 和 `licenses/`。SDK v1.1.0 是独立依赖；项目所有者在 SDK 仓库 [许可范围声明](https://github.com/ThingsPanel/device-connector-sdk-go/blob/01080bb994fe7c1f882da1a1d90f127b42854413/LICENSE_SCOPE.md) 明确覆盖固定提交 fa39f24；历史模块未含许可证，PR #1 已合并至 01080bb994fe7c1f882da1a1d90f127b42854413，原 b9d144ebf337200717dd606f10512f69ebc5607b 审核副本与合并后的许可字节一致。分发包保留声明、原 Apache 2.0 许可及各第三方依赖通知。本仓的许可证不替代或扩大 SDK 许可。

## 受管下行兼容边界

现行正式 CE 1.4.10 默认关闭下行，仅使用监测。WLED 开关/亮度、AirGradient ONE 旧 3.x 显示/LED 亮度仅在具备受管命令授权接口及迁移 028 的正式兼容后端启用，同时要求匹配且授权的控制模型；不得在旧底座强行启用。只在独立读回目标一致并取得平台确认时视为命令成功。SmartThings 控制不列入支持范围，不提供通用 HTTP 写入。实际设备型号、固件及授权条件需现场核对。

## 可选数据源有效期与整型状态校验

参见 [1.1.1 安装与使用说明](docs/marketplace-1.1.1.md)。
