# HTTP 主动采集 1.1.1 使用说明

HTTP 主动采集是 ThingsPanel 的免费基础插件（Apache-2.0）。它定时读取物主授权的 HTTP/HTTPS JSON 接口，将设备值映射为 ThingsPanel 遥测，不要求设备主动向 ThingsPanel 上报。

1.1.1 的双架构镜像为：

```
ghcr.io/thingspanel/thingspanel-connector-http-poll@sha256:a5fa093f308951667188ebfae800ccaeea524e1cf44a4b9cf50973aa91d4dc9f
```

适用 Linux amd64、arm64。源代码与镜像构建对应 [00de051](https://github.com/ThingsPanel/thingspanel-connector-http-poll/tree/00de0512b7ab19ca86ff6e1aec228653853c86d9)。第一方代码按 Apache-2.0，详见 [许可证与第三方声明](../NOTICE)。

## 安装与基本采集

1. 管理员使用 ThingsPanel 官方签名安装目录中经审核的对应版本和架构。通过安装配置明确填写 `HTTP_POLL_ALLOWED_CIDRS`，只包含物主授权的设备或 API 目的地址（单个 IPv4 可写成实际地址的 /32），无默认值，禁止 /0；不要加入平台管理、容器、云元数据网络。绑定刷新固定 10 秒。
2. 创建 HTTP 主动采集服务接入点。填入准确的设备 GET 地址、轮询周期和响应字段映射。支持 none、basic、bearer、header 认证；Basic/Bearer/Header 表单认证示例仅使用合成假值。原版 CE 1.4.10（后端 1.4.9）的普通接入 voucher 及密码控件并非密钥保险库；真实厂商密码、API token、设备管理凭据不能保存于普通 voucher、`poll_config`、设备模板或 URL。生产认证接口须经独立验证的业主授权路径使上游真实密钥留在 voucher 之外，仅开放固定授权 GET、隔离唯一上游并正常校验证书；例如独立受限的业主网关，只有业主明确允许其隔离监测入口无需认证时选择 none，不关闭设备认证或对公网暴露。没有这样的路径时，仅使用授权无认证监测或合成测试。详见 [凭据边界](../README.md#生产凭据使用边界)。
3. 按厂商文档配置 `poll_config`。`records_path` 为响应记录位置（空串表示响应根）；`device_id_path` 或 `static_device_id` 二选一，确定稳定设备身份；`fields` 配置标识、JSON Pointer、倍率、偏移、单位及是否必须。配置示例中的网址或标识均须替换为现场实际值。
4. 发现设备、绑定相应物模型，核对当前值、历史数据、单位、正负方向和在线状态。升级保留相同插件 ID / 服务标识与设备身份算法；已有无新选项的模板无需重做，但操作者应检查现有绑定、凭据和采集结果。

插件不跟随 HTTP 重定向，也不会绕过 TLS 检查。进程级 CIDR 并非多租户网络隔离：共享部署还须实施租户专属设备网段/实例及网络出口策略，避免用户访问管理面或其他租户接口。

## 已验证的设备监测接入实例

下列实例复用 HTTP 主动采集 1.1.1 的现有采集能力，无需安装额外独立插件。每个实例均在原版 ThingsPanel 1.4.10 的隔离合成平台通过对应范围的发现、绑定、当前/历史数据和解绑验收；具体型号、接入条件、字段单位及现场限制见各自指南。

| 设备 | 基础监测范围 | 使用说明 |
|---|---|---|
| batterX Home / liveX | 电网及光伏功率、电池功率与荷电状态，按实际设备方案保留方向 | [中文](batterx-http-poll-1.1.1.md) · [English](batterx-http-poll-1.1.1.en.md) |
| Hardy Barth Salia | cPH2 / cPµ2 Pro 2.5.1 的功率、电量、电流和源时间校验 | [中文](salia-http-poll-1.1.1.md) · [English](salia-http-poll-1.1.1.en.md) |
| LEKTRI.CO | 1P7K / 3P22K 的充电功率、会话电量、时间及原始状态和板温 | [中文](lektrico-http-poll-1.1.1.md) · [English](lektrico-http-poll-1.1.1.en.md) |
| V2C Trydan | 基础计量加可选三相上报电压，或住宅/光伏功率；两种方案选其一 | [中文](trydan-http-poll-1.1.1.md) · [English](trydan-http-poll-1.1.1.en.md) |
| Pulsatrix | 两条独立接入，三相充电计量和交易状态；认证 TLS 合成测试使用独立测试 CA | [中文](pulsatrix-http-poll-1.1.1.md) · [English](pulsatrix-http-poll-1.1.1.en.md) |
| Zendure SolarFlow 2400 AC / 2400 Pro | 电池充放电功率分别显示、SOC、电压与报告电池包数；按业主确认 SN 校验 | [中文](zendure-solarflow-http-poll-1.1.1.md) · [English](zendure-solarflow-http-poll-1.1.1.en.md) |
| sonnen eco 8 单相（澳大利亚 TN007） | 住宅负荷、光伏功率、电池正负功率和 SOC；业主授权接口配置示例 | [中文](sonnen-eco8-au-http-poll-1.1.1.md) · [English](sonnen-eco8-au-http-poll-1.1.1.en.md) |

这些是免费基础监测用法，不包括收费高级功能、真实设备控制或计费。现场请采用业主授权的接口/网关、校验实际型号和固件、完整表单长度及网络隔离，不复制测试凭据，也不向普通 voucher 填入真实厂商秘密。

## 1.4.11 公开预发布的补充监测验证

以下场景在原版 1.4.11 Docker 公开预发布和原版签名 HTTP Poll 1.1.1 的隔离环境中，依照仓库配置完成设备发现、绑定、完整八个字段的实时与历史采集和解绑。没有发出设备写入，没有测试实体硬件或原样导入资源中心下载包。

| 设备 | 已验证范围 | 配置教程 |
|---|---|---|
| WLED | 开关状态、原始亮度、LED 数量及固件版本 | [WLED](webthings-gladys-profiles/wled-template/README.md) |
| AirGradient ONE | 原始 CO₂、PM2.5、温度和湿度 | [AirGradient ONE](webthings-gladys-profiles/airgradient/AIRGRADIENT.md) |

[软件验收记录](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/53013048310)。预发布不是生产升级建议；该记录不是控制能力的验收。

## 新功能：严格整数业务状态

HTTP 200 不表示数据一定有效。若厂商明确规定响应根的状态字段是整数，例如状态 1 表示成功，在 `poll_config` 中可配置：

```json
{
  "success_path": "/status",
  "success_value_integer": 1
}
```

只有 JSON 整数 1 才匹配。字符串 `"1"`、布尔值 `true`、`1.0`、`1e0`、缺失、null 或其他状态不会写入遥测。原有字符串业务状态配置仍可使用 `success_value`；两个选项互斥。不能将其他厂商设备的状态约定直接套用。

## 新功能：数据源有效期

只有厂商明确给出样本时间或样本年龄时才开启 `freshness`。默认不启用；最大有效期取 1–86400 秒，并根据真实更新频率、时钟和现场网络设置。

**按源时间戳判断：** 下面是虚构的通用设备接口完整配置示例，实际设备使用真实的厂商字段和授权地址。若厂商文档明确 `ts` 是 Unix 毫秒采样时间、`status=1` 表示成功，则可这样写：

```json
{
  "endpoint": "https://meter.example.invalid/current",
  "interval_seconds": 15,
  "timeout_seconds": 5,
  "records_path": "",
  "device_id_path": "/device_id",
  "success_path": "/status",
  "success_value_integer": 1,
  "timestamp_path": "/ts",
  "timestamp_mode": "unix_ms",
  "freshness": {"mode": "timestamp", "max_age_seconds": 60},
  "fields": [{"key": "power_w", "path": "/watts", "unit": "W"}]
}
```

以上 60 秒仅举例，不是厂商推荐值。时间戳支持明确的 Unix 秒（`unix`）、Unix 毫秒（`unix_ms`）非负 JSON 整数，或 `rfc3339` 格式的明确 UTC（Z 或 +00:00）。缺失、格式或类型错误、未来、超过最大有效期、缓存到期的样本不会覆盖最近有效值。真实 0 保持 0。务必确认设备的时间戳确实代表想监测的事件；网关接收时间不等于物理测量时间。

**按设备报告的相对年龄判断：** 如果厂商只提供非负 JSON 整数年龄，且文档明确以秒为单位，改用：

```json
{
  "freshness": {
    "mode": "age",
    "age_path": "/sample_age",
    "age_unit": "seconds",
    "max_age_seconds": 60
  }
}
```

年龄模式不得同时配置 `timestamp_path` 或 `timestamp_mode`；明确毫秒时使用 `milliseconds`。请求耗时计入有效期，时间仍是采集器观测时间，不推算为源设备测量时间。两种模式均不支持分页；也不构成设备认证或防重放保证。

数据无效时停写遥测，不用错误数据替换旧值；下一次有效采集可恢复。详见 [基础配置](../README.md)。

## 监测与下行控制的兼容性

**现行正式 ThingsPanel CE 1.4.10（后端 1.4.9）：只使用默认监测。** 它尚不具备此插件需要的受管命令授权接口，不能使用测试配置强行启用控制。

以下受管下行功能仅在具备受管命令授权接口及数据库迁移 028 的正式兼容后端启用，并由平台运营方配置授权运行身份、租户隔离网络、对应已批准的控制物模型及明确设备授权。现场核对型号、固件、身份和授权，限定非关键用途：

| 适用设备 | 条件及命令 |
|---|---|
| WLED | 使用厂商 GET `/json`，以 JSON Pointer `/info/mac` 识别设备，保留开关与原始亮度映射；`set_power` 的 on 必须是布尔值，`set_brightness` 的 brightness 为整数 1–255（原始亮度，不是百分比）。 |
| AirGradient ONE | 仅匹配 I-9PSL / I-9PSL-DE 旧 3.x 适用固件（最低 3.0.10）、厂商本地授权模式、私网数值 IPv4 和确切序列号身份；`set_display_brightness` 或 `set_led_brightness` 的 brightness 为整数 0–100。 |

只能通过正式支持的授权命令流程请求下行，且独立读回目标状态一致才确认成功。超时、授权变化或不一致不能视为执行成功，不盲目重复命令。本插件不支持任意 HTTP 写入、网络或校准操作、能源并网、电池及安全控制；SmartThings 控制不列入本版本的支持范围。

以上功能仅适用于所列型号、固件和兼容后端；实际设备及授权条件请现场核对。新源数据校验不替代第三方设备模板。
