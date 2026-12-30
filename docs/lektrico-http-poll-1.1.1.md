# LEKTRI.CO 基础监测（HTTP 主动采集 1.1.1）

[English](lektrico-http-poll-1.1.1.en.md)

通过已有免费 HTTP 主动采集插件接入业主授权的 1P7K 和 3P22K 充电桩，展示即时功率、会话电量、充电时间、原始充电状态和电路板温度读数。无需另装插件。本方案不包含收费高级功能、计费、RFID、负载管理、充电控制或修改充电桩配置。

## 安全接入

1. 从 ThingsPanel 官方签名目录安装 HTTP 主动采集 1.1.1，参见[安装说明](marketplace-1.1.1.md)。在业主授权后，由安装商核对实际型号、固件和其支持的本地接口及认证要求。
2. [1P7K RPC 文档 §6.5](https://cloud.lektri.co/docs/firmware/1p7k/) 和 [3P22K RPC 文档 §6.5](https://cloud.lektri.co/docs/firmware/3p22k/) 定义无参数 Charger_info.Get；[厂商 SDK](https://github.com/Lektrico/lektricowifi/tree/a687d9472a5a35a8da55a14161c513ccc33008f2) 确认原始路径为 **GET `/rpc/charger_info.get`**，不带查询参数或请求体。
3. 在隔离网络中设置业主授权的专用应用层网关。每个设备使用固定、唯一的上游地址，仅允许上述精确方法和路径；拒绝其他路径、查询、请求体、写方法、重定向及未经授权的凭据。配置 `HTTP_POLL_ALLOWED_CIDRS` 仅允许对应独立网关地址（IPv4 /32），阻断插件直接访问充电桩及其他租户、平台管理网络，不将充电桩或监测网关暴露到公网、不关闭设备保护。若无法满足这些条件则不要接入。
4. 在普通服务接入表单中，只有现场网关明确提供业主授权的无认证监测入口时才选择 `auth_type=none`。在 `poll_config` 文本框填入 JSON。以下为不能直接使用的单字段示意，地址为保留测试地址：

   ```json
   {
     "endpoint": "http://192.0.2.78/rpc/charger_info.get",
     "static_device_id": "synthetic-lektrico",
     "interval_seconds": 15,
     "fields": [{"key":"power","path":"/instant_power","unit":"W","required":true}]
   }
   ```

   替换为获授权的网关地址及唯一稳定资产标识；按下表补全四个字段。15 秒是合成验收参数，不是厂商规定轮询频率，现场间隔须按设备和网关允许的负载确定。
5. 将发现的设备绑定至对应的监测物模型，并比对实际设备当前值、历史值及计量单位；无需主动调整充电状态来验证监测。

## 五个监测点

| 采集标识 | JSON Pointer | 单位 |
|---|---|---|
| `power` | `/instant_power` | W |
| `session_energy` | `/session_energy` | Wh |
| `charge_time` | `/charging_time` | s |
| `state` | `/charger_state` | 原始 A–F 状态 |
| `temperature` | `/temperature` | 原始板温读数（单位未确认） |

全部必需，倍率为 1；状态保留为字符串，温度保留为数字，不标注为 °C。会话电量不是累计电量或计费凭据。文档响应不包含设备源时间戳，不能据此判断源读数新鲜度；无需伪造源时间。缺失字段或 HTTP 错误不会写入数据，合法零值保留为零。

## 验证范围

[CI 52863355014](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52863355014) 已在签名目录 v117、Linux AMD64、原版 ThingsPanel 1.4.10（后端 1.4.9）实际安装 HTTP Poll 1.1.1，对两个合成型号分别通过精确请求白名单、设备发现及绑定、五项当前与历史值、在线及解绑验收。每个型号均实际返回过缺失必需字段和 HTTP 503 的故障响应，两者均未污染当前或历史数据；随后恢复到新数据并正确保留实际零值。该验收使用隔离模拟设备，不代表真实充电桩或现场网关已经实测。

通用配置字段参见[插件说明](../README.md)。
