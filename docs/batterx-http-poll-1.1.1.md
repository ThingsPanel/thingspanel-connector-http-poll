# batterX Home / liveX 本地监测（HTTP 主动采集 1.1.1）

[English](batterx-http-poll-1.1.1.en.md)

使用已有的免费 HTTP 主动采集插件，不另装 batterX 插件。适用对象是具有厂商文档所述 liveX CurrentState 接口的 batterX Home 设备，采集电网功率、光伏功率、电池功率与荷电状态（SOC）。现场应先核对型号、固件及设备实际支持的字段。本方案只监测，不下发电池、逆变器、并网或其他控制命令。

## 接入步骤

1. 使用 ThingsPanel 官方签名目录安装 HTTP 主动采集 1.1.1。详见[通用安装说明](marketplace-1.1.1.md)。由设备业主或获授权安装商确认接口可访问且允许使用。
2. 厂商的本地接口使用 HTTP：固定 **GET `/api.php?get=currentstate`**。该接口每 5 秒更新测量数据，厂商建议整个 liveX API 请求频率不超过 1 次/秒。本方案测试轮询为 10 秒；结合其他监测应用、发现操作及实际设备负载检查总请求频率，必要时加长周期。
3. 仅在各租户隔离的设备网段使用；不要将 liveX HTTP 暴露到公网。管理员只将明确授权的单个目标地址或前置网关地址（IPv4 用 /32）填写到 `HTTP_POLL_ALLOWED_CIDRS`，并在设备侧网关实施精确的目标地址、端口、HTTP 方法、路径和查询字符串白名单：仅放行上述 GET，拒绝其他路径、查询参数、方法、请求体和重定向。不能仅按 GET 或 CIDR 放行整个 API，因为其他 GET 查询可能改变设备状态。网关必须由业主授权，不可关闭设备保护或绕过认证。无法实施该隔离时不应接入。
4. 创建 HTTP 主动采集服务接入点，普通表单中认证类型 `auth_type` 选择 `none`（仅适用于现场经确认由业主授权的本地无认证接口），将采集 JSON 对象填入 `poll_config` 字段，而不是上传模板文件。可按下表配置字段。以下只有一个字段的示意片段，使用保留测试地址，不是可直接使用的完整现场配置：

   ```json
   {
     "endpoint": "http://192.0.2.31/api.php?get=currentstate",
     "interval_seconds": 10,
     "static_device_id": "synthetic-batterx",
     "fields": [{"key":"grid_power_w","path":"/2913/0","unit":"W","required":true}]
   }
   ```

   替换为现场授权网关或设备地址，并使用一个租户范围唯一且长期稳定的本地资产标识（不是设备身份认证凭据）。只建立一个实际设备接入点，不同时为同一设备建立本地光伏与外部光伏配置。详见[字段配置](../README.md)。
5. 确认接口返回值符合下表，建立对应的租户物模型并发现、绑定设备。观察当前值、历史值及在线状态，分别确认电网输入/输出与电池充/放电方向。不要用主动切换设备运行状态来测试采集。

## 字段与光伏方案选择

| 标识 | JSON Pointer 或计算 | 单位 | 含义 |
|---|---|---|---|
| `grid_power_w` | `path=/2913/0` | W | 电网表功率，保留原始符号，现场核对进口与出口方向 |
| `pv_local_power_w` | `path=/1634/0` | W | liveX 本地光伏总功率 |
| `battery_power_w` | `path=/1121/1`, `scale=-1` | W | 采用正值充电、负值放电的归一化约定，现场核对符号 |
| `soc_pct` | `path=/1074/1` | % | 电池荷电状态（厂商 Capacity Plus %） |
| `source_logtime` | `path=/logtime` | 无 | 原始时间字符串，不作为 ThingsPanel 采样时间戳或数据有效期判断依据 |
| `pv_external_power_w` | `path=/2913/3` | W | 仅在额外光伏逆变器有对应外部电表且现场确认存在时使用 |
| `pv_total_power_w` | 本地方案：`path=/1634/0`；外部方案：`sum_paths=["/1634/0","/2913/3"]` | W | 根据实际接线选择本地功率或本地与外部功率之和 |

每个所选数值字段设为 `required:true`，默认倍率为 1，电池的倍率为 -1。只有本地光伏时不要配置外部字段；选用外部光伏方案时两项功率均必须存在。缺失或无效数据不是 0；实际 0 应保持为 0。不把无时区的 `logtime` 字符串转换为 UTC，也不把平台观测时间等同于设备测量时间。

## 验证范围

[CI 52853961787](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52853961787) 已在签名目录 v117、Linux AMD64、原版 ThingsPanel 1.4.10（后端 1.4.9）上以合成外部光伏设备完成 HTTP Poll 1.1.1 的实际安装、精确查询白名单测试、设备发现和绑定、当前/历史数据、变化值、在线状态与解绑。该证据不代表实机兼容性或现场网关已验收；使用前须核对确切型号、固件、字段、网络隔离与授权。

参考：[厂商 CurrentState 接口](https://github.com/batterX/LiveSmart-Home/wiki/Get-CurrentState)、[字段 ID 与单位](https://github.com/batterX/LiveSmart-Home/wiki/CurrentState-IDs)、[厂商 API 使用约定](https://batterx.gitbook.io/batterx-livex-api)。电池符号及外部光伏计算还参考了 [evcc 固定版本的监测映射](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/meter/batterx.yaml)，不使用其中控制逻辑。
