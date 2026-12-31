# sonnen eco 8 单相（澳大利亚）本地监测配置示例

[English](sonnen-eco8-au-http-poll-1.1.1.en.md)

使用现有免费 HTTP 主动采集 1.1.1，将业主已授权的本地状态接口映射为住宅负荷、光伏功率、电池功率与 SOC 四个遥测字段，无需另装品牌插件。范围仅为厂商澳大利亚 [TN007 单相 eco 8 技术说明](https://www.sonnensupportaustralia.com.au/uploads/2/9/8/5/29857561/tn007_-_sonnen_-_1-ph_-_drm_-_option_b.pdf#page=2) 第 2–3 页所示接口；该文档不标明固件号。此为通用接入配置方式，不代表厂商授权分发、所有型号兼容或提供电池控制。

## 接入步骤

1. 物主或授权安装商确认实际铭牌型号、地区、固件及其 Dashboard 当前 Read API 文档、单位、正负方向、访问许可和接口已合法启用。厂商[版本说明](https://www.sonnen.de/rln-sb)亦提示 REST API 文档随 Dashboard 更新；不得开启 Write API 或使用写入 token。若此设备接口需要认证，应依据实际固件提供的读接口授权及安全传输合同配置，不能直接套用此无认证示例。
2. 使用[官方签名安装目录的 HTTP 主动采集 1.1.1](marketplace-1.1.1.md)。管理员仅在 `HTTP_POLL_ALLOWED_CIDRS` 加入物主授权具体设备 IPv4 /32。租户专属隔离网络及业主授权应用网关需限制实际目标地址和端口 8080、唯一 **GET `/api/v1/status`**、无查询或请求体、禁止其他路径/控制/重定向；不公开至公网、不访问其他租户或管理网段。HTTP 无加密身份认证，仅在经授权受信隔离网段使用，不绕过 TLS 验证。
3. 现场确认该局域网状态接口确实无需 token 后，普通 HTTP 接入表单 `auth_type` 选 `none`，将以下 JSON 对象填入 `poll_config`，不是设备模板导入文件。替换占位域名为已核对的设备/网关地址，设置唯一稳定的业主资产别名。

```json
{
  "endpoint": "http://owner-approved.example.invalid:8080/api/v1/status",
  "auth": {"type": "none"},
  "interval_seconds": 15,
  "timeout_seconds": 5,
  "records_path": "",
  "static_device_id": "owner-asset-alias",
  "success_path": "/IsSystemInstalled",
  "success_value_integer": 1,
  "fields": [
    {"key": "house_consumption_w", "path": "/Consumption_W", "unit": "W"},
    {"key": "pv_power_w", "path": "/Production_W", "unit": "W"},
    {"key": "battery_power_w", "path": "/Pac_total_W", "unit": "W"},
    {"key": "soc_percent", "path": "/USOC", "unit": "%"}
  ]
}
```

   15 秒周期及 5 秒超时为示例非厂商频率许可，按现场限制延长。占位示例外层 voucher 608 字节；实际地址及凭证必须完整序列化后不超过 999 字节，不截断。静态别名和 `IsSystemInstalled=1` 均非硬件身份凭据，须由物主验证实际装置与网络身份。
4. 创建租户物模型对应四个遥测字段，正常发现、绑定并检查当前、历史、在线、单位及功率方向。不要重复绑定同设备，也不要主动改变设备状态来测试采集。

| 标识 | JSON Pointer | 单位 | 含义 |
|---|---|---|---|
| `house_consumption_w` | `/Consumption_W` | W | 住宅负荷 |
| `pv_power_w` | `/Production_W` | W | 光伏发电功率 |
| `battery_power_w` | `/Pac_total_W` | W | 有符号电池功率：正数放电，负数充电 |
| `soc_percent` | `/USOC` | % | 厂商报告荷电状态 |

所有字段必需。无效/缺失/null 或业务状态不是整数 1 时不写入，真实零保留。未配置 `Timestamp` 或 freshness（TN007 示例无明确时区），平台观察时间不是设备采样时间；不推测电网功率、不作计费或控制决策。通用映射不校验物理值域，须现场核对。

## 已验证范围

[CI 52901899762](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52901899762) 在真实原版 ThingsPanel 1.4.10（后端 1.4.9）、官方签名默认目录 v120、Linux AMD64 上以独立合成端点验收现有 1.1.1：发现/绑定、四字段当前和历史、在线、必需 null /未安装/HTTP503 数据拒绝、正常租户独立未绑定探针新请求拒绝、探针删除、零值及放电恢复、解绑均通过。未调用 sonnen 真机、云或厂商账号；未验证实际型号固件和现场认证，未包含网侧计量、其他地区/型号、设备控制或收费功能。仅参考公开接口字段事实，未复制厂商代码；第三方设备/API 接入及使用须由业主确认对应许可。
