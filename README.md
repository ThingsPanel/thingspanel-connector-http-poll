# ThingsPanel HTTP 主动采集插件（P001）

TP-819-v2 首批、免费基础能力，独立 Git 仓库。基于 Connector Kit service-go 和 SDK v1.1.0。由插件主动请求经授权的 HTTP(S) **GET** JSON 接口，并按设备模板映射遥测。不是既有 HTTP POST 设备上报插件，也不是设备向旧 HTTP 插件长轮询命令的模式。

**当前交付状态：本地源码和模拟验收；未安装真实 ThingsPanel 平台、未验真机、未正式发布。仅采集，禁止控制或写入。** 免费策略按 TP-819-v2，未设收费项。T001/T007 设备模板在 connector-kit 的首批交付目录维护，不另建插件仓库。本仓 examples 仅用于演示测试，不是重复设备模板。

## 1. 接入配置

插件按 service-access 安装。租户将相应型号模板的 `poll_config` 对象序列化为 JSON，粘贴到服务接入表单的采集 JSON 字段，替换文档地址和设备标识；也接受机器导入的 `poll_config` 对象。认证留在接入点，不写入设备模板、仓库、发现结果或安装清单。

| 字段 | 配置 |
|---|---|
| endpoint | 完整 HTTP(S) URL；仅 GET，无 URL userinfo、fragment 或敏感 query 参数；不跟随任何重定向 |
| auth | `{"type":"none"}`、basic、bearer、header；真实用户名/密码/token 应填写表单单独字段 auth_type、auth_username、auth_password、auth_token、auth_header_name。表单认证覆盖模板示例，密钥以租户服务凭据保存；HTTPS 优先 |
| interval_seconds / timeout_seconds | 默认 15s / 5s，允许 5..86400 / 1..30s |
| records_path | RFC 6901 JSON Pointer；空串表示响应根；目标可为对象或记录数组 |
| device_id_path / static_device_id | 二选一；前者是相对记录的 Pointer，后者为手动指定稳定标识（仅单条记录）。单个 IAMMETER 多通道应使用不同静态 ID；APsystems 使用响应 deviceId |
| name_path | 可选，相对记录 Pointer；默认使用设备标识 |
| success_path / success_value | 可选，必须同时设置；检查根响应中字符串状态精确匹配，例如 APsystems `/message` 为 `SUCCESS`，避免 HTTP 200 但业务失败 |
| timestamp_path / timestamp_mode | 可选，设备观测时间 RFC3339、Unix 秒或 Unix 毫秒；未指定使用采集器 UTC 起始时间，不虚构设备时钟 |
| fields | 至多 128 个 {key, path, scale, offset, unit, required}；key 仅字母数字下划线且字母开头；单位字段有值时按数字处理；默认 scale=1、offset=0、required=true；支持数字字符串、数字、JSON bool/string，缺失/null/无效必选字段不生成测量 |
| sum_paths | 与 field.path 互斥，可将最多 16 个相对 JSON Pointer 数值相加，再应用倍率和偏移；任一必要项异常即失败 |
| pagination | 默认 none；page 使用 page_param（默认 page）、start_page（默认 0）、has_more_path（根响应布尔值）；cursor 使用 cursor_param、next_cursor_path（根响应字符串/整数，null/空串结束）。需要 device_id_path，max_pages 默认 10、最大 50，每页请求至少间隔 1s，重复 ID/cursor 或越界整轮不产生不完整数据 |

例：[APsystems 本地模拟](examples/ez1-voucher.json)、[IAMMETER](examples/iammeter-voucher.json)、[Bearer 认证与分页](examples/pagination-voucher.json)。线上地址、密码、设备 ID 由租户替换。配置入口不会把 API 密钥复制进设备级 protocol_config；后者只包含 remote_id。设备编号由接口来源、认证用户名和远端 ID 哈希构成；跨账号使用同一 URL 时应确保设备远端标识在本租户服务接入范围内唯一。修改接口 URL、用户名可能改变发现编号，令牌轮换不改变编号。

## 2. 采集、故障与资源控制

启动时调用 SDK ServiceAccessList 读取服务绑定，平台通知触发重新对账，默认每 60s 重新读；绑定新增/配置更新/凭据轮换建立新 generation，旧工作结果丢弃；解绑后停止上报和 MQTT 会话。SDK 管理身份被拒绝时清空绑定并停止对账（需重启更新的托管身份）。非认证性的暂时管理接口失败保留最后成功绑定，因此上线前必须验证目标平台解绑通知和租户隔离。

MQTT 通过平台分配的每设备 token 作为用户名连接 broker，QoS1 上报 `devices/telemetry`（包括 observed_at）、`devices/status/<device_id>`，在线 1、失败 0；缺失字段或 HTTP/JSON/业务失败时不写遥测，真实 0 保持 0。按精确配置及认证凭据隔离有界状态，每组缓存和间隔限制请求，429/503 Retry-After 与连续失败退避；最多 8 个活跃组、512 组状态、单次 JSON 4MiB / 10,000 记录，不因 MQTT 暂时失败缓存并重放旧测量。下一正常周期恢复连接与在线状态。多份不同映射配置可能产生各自请求，若设备限速严格请提高间隔。

### 必须由运维控制访问边界

- 托管模式 **必须**设置运维下发的 `HTTP_POLL_ALLOWED_CIDRS`（逗号分隔，例如实际设备网段或单一目标 /32），不允许 /0，未配置时拒绝启动；非托管默认仅允许环回模拟器。连接前固定解析后校验目的地址，禁止 link-local、multicast、unspecified，禁用环境 HTTP 代理，不跟随重定向；TLS 使用标准证书校验。不得把容器、平台后端、管理网络或云元数据网段列入允许范围。
- 内置 allowlist 是进程级，不等于多租户网络隔离。共享平台必须在目标环境创建**租户隔离设备网段/实例、网络出口策略及内部回调隔离**，限制可达接口与端口，只允许授权设备/API。不得向不受信任租户开放通用共享网络可达服务；未验该边界前禁止部署。
- 正式环境的管理 token、设备 MQTT token 和第三方凭据分开管理；密码/令牌使用 HTTPS 端点，若具体厂商仅有本地 HTTP，应在隔离获准设备网络采集，不跨公网传输明文凭据。接口响应、错误 URL、认证凭据不写插件日志。
- SDK 发现路由包含 voucher GET 查询参数，仅在受控平台内部网络开放，并使代理/访问日志过滤查询参数。真实 ThingsPanel 权限与 broker ACL 验证是单独验收门槛。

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

## 4. 安装准备、平台正式验收门槛

`device-connector.yaml`、`plugin-catalog-entry.example.json` 是候选安装材料，稳定 ID/connectorKey/runtime 标识均为 http-poll。镜像、image_id、运行实例名和地址、broker ACL 前缀、允许目标 CIDR 均需目标运营方确认，不能原样当成可发布目录。安装镜像须按平台架构生成并验摘要和非 root 运行环境。发布前参考 Kit 的 `docs/publish-and-install.md` 受信签名流程，由维护方评审、签名和安装；本次未写入远程仓库/市场/平台。仅可在经授权的隔离测试环境安装。

```bash
# 本地候选镜像生成命令（本次不执行真实部署/推送）
docker build --build-arg APP=connector -t http-poll:1.0.0-local .
docker image inspect --format '{{.Id}}' http-poll:1.0.0-local
```

运行时：

- CONNECTOR_SERVICE_IDENTIFIER=http-poll；平台签发的 CONNECTOR_INSTANCE_ID 和 TP_PLUGIN_RUNTIME_TOKEN(_FILE)
- THINGSPANEL_BACKEND_URL、TP_MQTT_BROKER（受管内部服务）
- HTTP_POLL_ALLOWED_CIDRS（运维设置精确网络边界）
- SERVICE_SYNC_INTERVAL（>=5s；默认 60s）
- 服务回调内部 9001；健康路径 /health；MQTT ACL 实际前缀由平台核验，候选 plugin/http-poll/

导入设备模板后，租户配置接入点、发现/选择设备、绑定到只读物模型、核对设备详情遥测；在目标测试环境分别验正常值/0/异常、更新凭据、解绑与离线恢复、不同租户隔离、接口错误/限流、平台通知、健康、安装器非 root 与 broker ACL，再做真机型号字段/单位/方向/时间对照。未验命令回执及读回，不支持写入/控制。

## 5. 依赖、溯源与许可

- Connector Kit service-go 模板，起点仓 HEAD efa8763（工作树中的 README/.dockerignore 为已有非本任务变更），本仓独立实现通用 GET 功能。SDK v1.1.0、Paho v1.5.0 见 go.mod。
- 当前开发任务《TP-819-v2》，P001、T001、T007。模板参考固定 evcc 提交 458a0261dd771587cf944ce4dc2971eade9f9942 的 meter/apsystems-ez1.yaml 与 meter/iammeter-1p.yaml；本通用插件未搬运 evcc 代码、不实现 evcc 排除许可的受赞助功能。实际型号来源、许可与点位以设备模板的 source_items 为准。
- 本插件源码公开与镜像发布获项目所有者授权；免费产品策略不等于其他独立组件的授权。
- [验收记录](docs/acceptance.md)、[测试命令日志](docs/test-results.txt)。

## 许可证与依赖声明

本插件的第一方代码按 Apache-2.0 许可；第三方依赖保留各自的许可证及声明，见 `LICENSE`、`NOTICE` 和 `licenses/`。SDK v1.1.0 是独立依赖；项目所有者在 SDK 仓库 [许可范围声明](https://github.com/ThingsPanel/device-connector-sdk-go/blob/b9d144ebf337200717dd606f10512f69ebc5607b/LICENSE_SCOPE.md) 明确覆盖固定提交 fa39f24，历史模块未含许可证且该 PR 尚未合并。分发包保留声明、原 Apache 2.0 许可及各第三方依赖通知。本仓的许可证不替代或扩大 SDK 许可。

## 1.0.1 正式目录兼容性验证分支（测试候选，非正式发布）

此前已审核 1.0.0 public digest 不变。本分支仅测试原版签名发布器要求的非 root UID/GID 65534:65534 和平台超管明确配置 CIDR。生产目录草案 `env_user.HTTP_POLL_ALLOWED_CIDRS` 无默认值、必填，拒绝 /0；实际 runtime 仍用既有严格 CIDR 解析及目标网络 guard。未设置时不启动托管插件。仅隔离实验台使用 fixture 172.31.219.240/32，不在正式目录固定该地址。正式 packager 的通用条目白名单尚需维护方审查针对性的安全扩展；本分支不修改任何正式目录/签名/生产安装器。候选镜像标签仅 candidate-1.0.1-<source SHA>，资源中心版本更新须另行审核。

### Optional source freshness gate (unreleased candidate)

This branch is a test candidate only, based on approved 1.0.1; no release or
published image changes. Existing vouchers without a `freshness` property keep
the previous behavior. Opt in only after confirming the exact device contract,
clock synchronization and a site-appropriate maximum age.

Timestamp example (Cozify HAN documented `/meter`, receipt timestamp in epoch ms):
```json
{
  "timestamp_path": "/ts",
  "timestamp_mode": "unix_ms",
  "freshness": {"mode": "timestamp", "max_age_seconds": 20}
}
```
This is a fragment of an existing poll_config, not a complete voucher. The
numeric source value must be a nonnegative JSON integer (not a string); explicit
`unix` seconds or `unix_ms` milliseconds; `rfc3339` accepts explicit UTC only
(`Z` or `+00:00`, optional 1–9 fractional second digits). Missing, null, wrong
type, overflow, future and older-than-maximum timestamps reject that sample
without publishing telemetry. Exact equality at the threshold is accepted at
validation, but a sample whose deadline expires before dispatch is rejected.

Age example (only if manufacturer explicitly documents integer seconds):
```json
{
  "freshness": {
    "mode": "age",
    "age_path": "/documented_age",
    "age_unit": "seconds",
    "max_age_seconds": 20
  }
}
```
Use `milliseconds` only when explicitly documented; no inferred unit or
conversion of age to a fabricated source timestamp. Age mode publishes the
existing collector poll time as observed_at, not an inferred device time.
The entire request duration counts against the remaining age budget.
Timestamp mode preserves the reported source time exactly. Max age is an
integer 1..86400 seconds; all paths are JSON pointers relative to each record.
No pagination or combined timestamp/age mode in this narrow candidate. An
invalid sample retains discovery identity, produces offline status but no
telemetry, and cannot overwrite last-known values. Cached data is rechecked
before sending, including after MQTT connection. The gate is not an
authentication or anti-replay guarantee; it trusts the authorized device's
documented timestamp/age contract and cannot guarantee transport delivery
time or the physical sensor measurement time. Existing GET/CIDR/auth and
payload mapping limits remain unchanged.

Cozify HAN public [OpenAPI](https://cozify.github.io/docs/files/han-1.0.yaml)
documents the exact reader receipt timestamp as an integer in milliseconds.
The lab threshold 20 seconds is synthetic only, not a manufacturer freshness
recommendation. A real installation must configure the threshold for its actual
meter update interval and only use an endpoint authorized by its owner.
