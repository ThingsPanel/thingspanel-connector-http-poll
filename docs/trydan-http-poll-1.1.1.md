# V2C Trydan 基础监测（HTTP 主动采集 1.1.1）

[English](trydan-http-poll-1.1.1.en.md)

通过已有免费 HTTP 主动采集插件接入业主授权的 V2C Trydan。保留充电状态、功率、会话电量、充电时间、错误码，可选增加设备上报的三相电压，或住宅消耗功率和光伏发电功率。无需另装插件；不包含收费高级功能、计费、充电控制、限流或设备配置写入。

## 安全接入

1. 从 ThingsPanel 官方签名目录安装 HTTP 主动采集 1.1.1（[安装说明](marketplace-1.1.1.md)）。厂商 [本地 API 集成](https://v2charge.com/support/integrations-api-mcp/) 和 [Trydan HTTP 字段说明](https://docs.google.com/spreadsheets/d/e/2PACX-1vQGA_7Z4YaSMZeHRTnAP6z_82dVPmM33NxJhvsDBEFn8LyWjX-RX_fkR7KCErqAE4aGFvPrUufooHoM/pubhtml#gid=1147522182) 指定固件 2.1.16 起的无参数 **GET `/RealTimeData`**；部分新字段随固件可用性而异，现场核对原 Trydan 型号与固件，不据此扩大到 Trydan Pro、Alva 或双向充电产品。
2. 设备本地 HTTP 不提供可验证的密码级认证，必须通过业主授权、隔离的专用应用层网关固定唯一上游地址，严格只允许原始方法 GET、精确路径 `/RealTimeData`、无查询或请求体，拒绝编码变体、写路径、重定向及其他接口。厂商的其他 GET 路径可能修改充电设置，不能把 GET 或 CIDR 本身当作只读保证。配置 `HTTP_POLL_ALLOWED_CIDRS` 精确网关 /32，阻断插件直连设备和其他平台、租户网络；不开放公网，不改变认证、接线或现有充电控制。不能满足则不要接入。
3. 仅在该隔离入口明确无认证时选择表单 `auth_type=none`，其他认证字段留空；将下述**其中一种**紧凑 JSON 填入 `poll_config` 文本框。替换保留测试地址为合法网关地址、`static_device_id` 为本租户唯一稳定资产名、`success_value` 为设备报告的准确 `ID`。ID 匹配不是加密认证。默认轮询 15 秒，现场按设备与网关允许负载核对。
4. 包含 `poll_config` 字符串及所有认证字段的完整服务接入配置不得超过原版平台 999 字节限制。以下示例分别 882 与 765 字节；实际地址、标识、转义和完整序列化必须复核。超限缩小点位，不截断或取消数值/身份校验。同一物理充电器只选一种，避免重复轮询。

## 方案 A：充电点上报的各相电压

```json
{"endpoint":"http://192.0.2.10/RealTimeData","static_device_id":"trydan-owner","success_path":"/ID","success_value":"OWNER-ID-PLACEHOLDER","fields":[{"key":"charge_state","path":"/ChargeState","scale":1},{"key":"power","path":"/ChargePower","unit":"W"},{"key":"session_energy","path":"/ChargeEnergy","unit":"kWh"},{"key":"charge_time","path":"/ChargeTime","unit":"s"},{"key":"slave_error","path":"/SlaveError","scale":1},{"key":"voltage_l1","path":"/VoltageMeasure_L1","unit":"V","required":false},{"key":"voltage_l2","path":"/VoltageMeasure_L2","unit":"V","required":false},{"key":"voltage_l3","path":"/VoltageMeasure_L3","unit":"V","required":false}]}
```

## 方案 B：住宅与光伏功率

```json
{"endpoint":"http://192.0.2.10/RealTimeData","static_device_id":"trydan-owner","success_path":"/ID","success_value":"OWNER-ID-PLACEHOLDER","fields":[{"key":"charge_state","path":"/ChargeState","scale":1},{"key":"power","path":"/ChargePower","unit":"W"},{"key":"session_energy","path":"/ChargeEnergy","unit":"kWh"},{"key":"charge_time","path":"/ChargeTime","unit":"s"},{"key":"slave_error","path":"/SlaveError","scale":1},{"key":"house_w","path":"/HousePower","unit":"W","required":false},{"key":"pv_w","path":"/FVPower","unit":"W","required":false}]}
```

两种均保留 `charge_state`（原始数字状态）、`power`（W）、`session_energy`（kWh，会话而非累计/计费）、`charge_time`（s）和 `slave_error`（原始数字错误码）。方案 A 增加 `voltage_l1/l2/l3`（V，厂商定义为充电点提供/上报的各相电压，并非独立电网电压测量）；方案 B 增加 `house_w`（W，设备报告住宅消费功率）、`pv_w`（W，设备报告光伏发电功率），不推导净功率、电网方向或结算。确认现场实际计量链路与测量方向。新增点均 `required:false`，缺失、null 或无效数字不产生样本，合法零值保留；不伪造缺测值或源时间。将设备绑定至相应监测物模型，核对上述字段、单位及现场读数。

## 验证范围

[CI 52864717081](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52864717081) 在官方原版 ThingsPanel 1.4.10（CE 1.4.9）Linux AMD64、原版 Agent、隔离测试签名目录中实装既有正式 1.1.1 精确镜像。三组独立合成设备分别通过两种新监测方案及稀疏旧响应的真实租户发现、绑定、当前/历史、在线、解绑；可选缺项无数据、跨租户设备详情拒绝。本次不是重新发布官方默认签名目录，也未验实际充电桩、现场网关或原生便携模板，不需要主动操作设备来验证监测。

通用配置字段参见[插件说明](../README.md)。
