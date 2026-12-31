# Zendure SolarFlow 2400 AC / 2400 Pro 本地监测（HTTP 主动采集 1.1.1）

[English](zendure-solarflow-http-poll-1.1.1.en.md)

利用已有的免费 HTTP 主动采集插件，将 SolarFlow **2400 AC（非 AC+）与 2400 Pro** 的本地电池报告接入 ThingsPanel。适合在住宅光储中查看独立充、放电功率、荷电状态（SOC）、电压和电池包数，便于运行监测。无需另装 Zendure 插件。本方案不接入 Zendure 云服务，不执行电池配置、能量调度或控制。

## 接入步骤

1. 使用官方签名目录安装 HTTP 主动采集 1.1.1，见[安装说明](marketplace-1.1.1.md)。设备业主或授权安装商须独立确认确切型号、固件、接口已合法启用且许可本地访问。厂商[当前接入说明](https://github.com/Zendure/zenSDK/blob/main/README.md)指出部分新版固件默认关闭本地 HTTP，物主需按官方 App 的 HEMS 流程启用并退出使设置生效；仅由物主自行完成。接入插件不会启用 HEMS、修改设备配置或绕过权限。
2. 厂商已确认的本地 HTTP 报告接口为固定 **GET `/properties/report`**，只用于读取。仅在租户隔离的受信设备网络内使用。管理员只将物主明确授权的具体地址（IPv4 /32）加入 `HTTP_POLL_ALLOWED_CIDRS`，设备侧网络或业主授权网关须限制目的地址、实际端口、GET 方法和精确路径；禁止其他查询、请求体、写入和重定向，不开放公网或跨租户网络。不使用无认证的公网设备地址。
3. 创建普通 HTTP 主动采集服务接入点，现场确认授权本地接口无需认证后，在表单 `auth_type` 选择 `none`，将以下 JSON **对象**填入 `poll_config`，不是直接导入模板文件。示例地址和标识是占位符，需替换为现场实际值；真实 SN 只保存在私有接入配置中。

   ```json
   {
     "endpoint": "http://owner-approved.example.invalid/properties/report",
     "auth": {"type": "none"},
     "interval_seconds": 30,
     "timeout_seconds": 8,
     "records_path": "",
     "static_device_id": "owner-asset-alias",
     "success_path": "/sn",
     "success_value": "REPLACE-WITH-OWNER-SERIAL",
     "fields": [
       {"key": "pack_input_power_w", "path": "/properties/packInputPower", "unit": "W"},
       {"key": "output_pack_power_w", "path": "/properties/outputPackPower", "unit": "W"},
       {"key": "battery_soc_pct", "path": "/properties/electricLevel", "unit": "%"},
       {"key": "battery_voltage_v", "path": "/properties/BatVolt", "unit": "V", "scale": 0.01, "required": false},
       {"key": "battery_pack_count", "path": "/properties/packNum", "unit": "", "scale": 1, "required": false}
     ]
   }
   ```

   30 秒轮询、8 秒超时是配置示例，而非厂商频率承诺；有更严格现场限制时加长周期。静态别名应在租户范围唯一、长期稳定。只有报告的 `/sn` 与业主确认 SN 字符串完全一致才采集；这不是密码或加密设备认证，不能替代实际型号/固件确认和网络授权。保存前核对实际外层服务凭证（含转义与实际地址、SN）不超过 999 字节，不截断任何值。

4. 创建相应的租户物模型遥测字段，按正常流程发现和绑定，核对当前值、历史数据、单位和在线状态。同一设备不应同时绑定新旧采集配置；不要通过主动切换设备运行状态来测试采集。

## 五个报告字段

| 字段标识 | JSON Pointer | 单位 | 含义 |
|---|---|---|---|
| `pack_input_power_w` | `/properties/packInputPower` | W | 厂商原字段对应电池放电功率，必需 |
| `output_pack_power_w` | `/properties/outputPackPower` | W | 厂商原字段对应电池充电功率，必需 |
| `battery_soc_pct` | `/properties/electricLevel` | % | 厂商报告的平均 SOC，必需 |
| `battery_voltage_v` | `/properties/BatVolt`，倍率 0.01 | V | 电池电压，可选 |
| `battery_pack_count` | `/properties/packNum`，倍率 1 | 无 | 报告电池包数，可选 |

保留两个方向独立的读数，不计算净功率、累计发电量或费用。必需字段缺失或无效时，不以 0 替代；可选字段无效时不发布该字段；真实 0 保留。通用映射不是物理范围校验，观察时间也不等于实际设备采样时间；没有厂商明确约定的采样时间，不配置推测的 freshness 或时间戳规则。

## 验证范围与参考

[CI 52882636156](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52882636156) 在官方签名目录 v117、Linux AMD64、原版 ThingsPanel 1.4.10（后端 1.4.9）上使用合成设备报告，实际安装 HTTP 主动采集 1.1.1，验证发现/绑定、五字段当前与历史值、在线、错误/缺失 SN 拒绝、HTTP 503 数据不污染、零放电/非零充电恢复及解绑。测试以合成报告隔离完成；现场仍需核对实际固件、设备接口和授权，不据此宣称实机兼容或控制能力。

参考厂商 [zenSDK 固定版](https://github.com/Zendure/zenSDK/tree/9b683892e84b8ffeb905ed52c066ea9b3ebc42c8) 的[公开字段说明](https://github.com/Zendure/zenSDK/blob/9b683892e84b8ffeb905ed52c066ea9b3ebc42c8/docs/en_properties.md)，以及厂商 [Zendure-HA MIT 固定版](https://github.com/Zendure/Zendure-HA/tree/0b7b848fbcc77fe6335f2b319cc9930ac7393b8c) 的 AC/Pro 型号与状态映射。仅参考接口及字段事实，不复制厂商代码，不代替厂商接口使用许可。
