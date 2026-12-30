# P084 Trydan 既有 HTTP Poll 1.1.1 免费基础监测扩展，仅测试候选
原任务 P084 charger/v2c 为收费候选；保留原高级功能冻结。既有 P001 免费通用采集器无需新仓库或镜像。原 CI 52193873181 只测五个点（ChargeState、ChargePower、ChargeEnergy、ChargeTime、SlaveError），不声称现 1.1.1 已通过本次新字段真实平台测试。

原厂 [Local API 集成资料](https://v2charge.com/support/integrations-api-mcp/) 明确本地 HTTP/Modbus 面向集成商，[HTTP 表格](https://docs.google.com/spreadsheets/d/e/2PACX-1vQGA_7Z4YaSMZeHRTnAP6z_82dVPmM33NxJhvsDBEFn8LyWjX-RX_fkR7KCErqAE4aGFvPrUufooHoM/pubhtml#gid=1147522182) 2026-12-31 只读取得公开 CSV SHA256 84c8a010d8db0513548089f0fdb4667153845ba897c33df9a03b7d7e7fbdad16，精确要求 Trydan firmware >=2.1.16、GET /RealTimeData，无参数。官方 [更新记录](https://v2charge.com/trydan-updates/) 指 2.1.17 增加返回信息，本次按已实际支持这些字段的原 Trydan 型号/固件限定；缺项绝不补零。没有实际设备型号/接线/固件证明，不扩展 Trydan Pro、Alva 或双向充电等。所有控制、配置、限流、计费、写入路径及付费高级功能排除；不调用 Cloud/MCP/OCPP，无需改动实际充电系统。现有示例写路径是 GET 也可能有副作用，隔离设备侧路径/方法和精确地址必须由运营者真正强制，通用 P001 CIDR 不等于路径控制；未部署路径限制的环境不能称可安全提供控制。设备端无认证，只有物主已授权隔离局域网。

## 选其一，避免重复轮询
当前原版服务表单完整 envelope 限 999 字节。全部 10 个字段仍需数值守卫和物主 ID 检验，不能通过去掉类型/认证字段或截断绕过限制。故只选择以下一种配置/绑定用于一个实际物理充电器；两种互斥，不同时轮询同一物理设备、不伪造合并。一种扩展三相上报电压，另一种扩展已有计量链路报告的住宅/PV功率。完整 UI 字段均保留，示例分别 882/765B；实际 IP/端口、物主 ID、JSON转义与完整表单序列化必须复验 <=999，超限缩小点位而非截断或降低权限。两种均保留五个旧点、静态物主别名、固定返回 ID 匹配（非密码级认证）、额外字段 optional；设备不存在、错误、空值或非数字不伪造。
- P084_VOLTAGE：新增 VoltageMeasure_L1/L2/L3，V；厂商定义是充电点提供/上报的各相电压，不等于独立电网仪表实际测量。真实 0 原样保留，未安装的相、缺字段不能当零。厂家表中 IntensityMeasure_L1 示例拼写 L1y 与定义不同，故不加电流字段，不猜测兼容。
- P084_POWER：新增 HousePower（住宅消费功率 W）、FVPower（光伏发电功率 W），保留设备实际值；不能当作净电网功率、功率平衡或计费，是否有实际传感器及方向需现场确认。缺测不能代替真实 0。此为普通设备已报告的两项监测值，不涉及充电策略或动态控制。
- 基础状态码保留厂商原始数值，不进行虚构语义转换。现有单位及数值守卫全部保留，不把字符串或布尔值误报为测量值。模板、市场及产品发布未修改。

## 精确局部测试与拟正式原版平台验收
本目录只包含复用测试、示例和固定证据，不是新的独立插件、设备模板仓库或 API 产品。精确正式 P001 1.1.1 构建源码 00de0512b7ab19ca86ff6e1aec228653853c86d9 tree7eaa1b9014f5cea0657a057ef283f72dccf1369c；实际发布 index/child/config 由 pins.json 固定。Go local race 新字段验证、真实 SDK discovery/form、精确 GET、返回ID错误/缺失、optional 缺/null/无效字符串/bool、真实零、必选缺项、503恢复；独立 fixture 测试拒绝 POST、query、写路径。无真实设备和API。
测试专用分支的已注册 acceptance-public-digest-v1410 workflow 若获授权，使用原版1.4.10 Linux AMD64/CE1.4.9、官方未修改 Agent + 隔离 lab 签名目录，匿名验证并拉取实际 1.1.1 AMD64 immutable child，无生产镜像重建。保留正式 required CIDR、无默认与 /0 禁止、非root只读、10s绑定同步。两个精确新字段配置分别绑定两个独立合成充电器，第三独立 fixture 提供稀疏旧响应，真实租户 API 验证发现/绑定/当前/历史/在线/解绑及 optional 不产生数据，外租户设备详情拒绝。不是官方默认签名目录重新发布、真机、实际付款/控制或原生便携模板验收。CI 当前未触发。不得合并此测试分支至 main。
