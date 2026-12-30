# Hardy Barth Salia 基础监测（HTTP 主动采集 1.1.1）
[English](salia-http-poll-1.1.1.en.md)

使用已有免费的 HTTP 主动采集插件，监测 cPH2 Salia 和 cPµ2 Pro Salia 的三个计量点。本文只覆盖原厂 Salia 标准固件 2.5.1 的合成验收范围，不宣称其他型号或固件兼容。不需要安装独立 Hardy Barth 插件；高级充电控制、负载管理、定价、RFID、计费及商业增值功能均不在本免费基础监测方案内，不向充电桩发送控制命令。

## 安全接入

1. 使用 ThingsPanel 官方签名目录安装 HTTP 主动采集 1.1.1，参见[安装说明](marketplace-1.1.1.md)。在获得设备业主授权后，由安装商核对实际型号、Salia 控制器、固件、计量单位和接入权限。旧 cPH1/eCB1、非 Pro cPµ2、旧固件 2.5.0 及以下、2.90.x 等不在本方案内。[厂商安全公告](https://docs.echarge.de/firmware/security-advisories/echarge-sa-2026-001) 明确 2.5.1 为相关安全修复版本；不要将设备 HTTP 暴露到公网。
2. [厂商 Snapshot 接口](https://docs.echarge.de/api/salia/snapshot) 支持读取计量子树。本方案仅使用精确请求 **GET `/api/?path=secc%2Fport0%2Fmetering&reset=`**。厂商的 `reset` 查询要求内部 MQTT 重新读取现有测量值，通常约 2 秒，不是重启充电桩或修改设置。
3. **使用业主授权的独立应用层网关**。为每个计量端口固定唯一的真实设备地址和端口，仅允许上述精确方法、原始路径、完整查询字符串；拒绝请求体、其他查询参数、写方法、重定向及未经授权的凭据。该 API 的同一路径也支持写入，因此仅按 GET 或 CIDR 限制并不够。租户专属隔离网段中，配置 `HTTP_POLL_ALLOWED_CIDRS` 只允许对应网关的精确地址（IPv4 /32），同时阻止插件直接访问充电桩及其他租户/平台管理网络。不要关闭设备保护；无法执行上述隔离时不要接入。
4. 在普通服务接入表单中，只有现场网关明确提供业主授权的无认证监测入口时才选择 `auth_type=none`。把采集 JSON 填入 `poll_config` 文本框；以下为非完整配置的单字段示意，保留测试地址不能直接用于实际设备：

   ```json
   {
     "endpoint": "http://192.0.2.77/api/?path=secc%2Fport0%2Fmetering&reset=",
     "interval_seconds": 15,
     "static_device_id": "synthetic-salia",
     "success_path": "/meter/available",
     "success_value": "1",
     "timestamp_path": "/timestamp",
     "timestamp_mode": "rfc3339",
     "freshness": {"mode":"timestamp","max_age_seconds":60},
     "fields": [{"key":"active_power","path":"/power/active_total/actual","scale":0.1,"unit":"W","required":true}]
   }
   ```

   替换为获授权的网关地址和唯一稳定的本地资产标识，按下表添加两个其余字段。15 秒轮询和 60 秒有效期是合成测试参数，并非厂商推荐值。真实环境根据计量时间、时钟、网关负载与厂商允许的请求频率确定；只有确认源时间为明确 UTC 且表示实际测量时间时，启用上述时间校验，不伪造时间戳。
5. 发现并绑定对应设备，创建仅监测的匹配物模型，核对当前、历史值与实际计量单位。不得通过主动调整充电状态来测试监测。

## 三个计量点

| 采集标识 | JSON Pointer | 倍率 | 单位 |
|---|---|---:|---|
| `active_power` | `/power/active_total/actual` | 0.1 | W |
| `meter_energy` | `/energy/active_total/actual` | 0.001 | kWh |
| `current_l1` | `/current/ac/l1/actual` | 0.001 | A |

总有功功率原始单位为 0.1 W，总有功电量为 Wh，L1 电流是 mA。电量是计量表的总有功电量读数，不当作充电会话电量或计费凭据。三个字段均为必需，校验可用状态必须是字符串 `"1"`。缺失、无效或过期数据不写入遥测，实际零值保持为零；源时间是设备提供的最近读数时间。现场网关与实际计量单位仍须核对。

## 验证范围

[CI 52860939642](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52860939642) 已在签名目录 v117、Linux AMD64、原版 ThingsPanel 1.4.10（后端 1.4.9）实际安装 HTTP Poll 1.1.1，对上述两个合成型号分别通过精确查询白名单、设备发现及绑定、当前与历史值验收。每个端口至少两次过期回复均未写入当前或历史数据，随后新数据恢复且实际零值正确保留，在线及解绑均通过。此为合成验收，不代表真机、实际现场网关、生产授权或计费合规已完成。

参考：[厂商 Salia REST API](https://docs.echarge.de/api/salia)、[Snapshot 查询](https://docs.echarge.de/api/salia/snapshot)、[计量点及单位](https://docs.echarge.de/api/salia/metering)、[2.5.1 安全公告](https://docs.echarge.de/firmware/security-advisories/echarge-sa-2026-001)。插件通用表单字段见[配置说明](../README.md)。
