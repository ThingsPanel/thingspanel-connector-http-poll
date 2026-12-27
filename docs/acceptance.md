# TP-819-v2 P001 验收记录（2026-12-27）

## 查重与认领

- 对 ThingsPanel 实时 GitHub repository list（251 个仓库）核对，无 thingspanel-connector-http-poll 同名仓；50 个当前 open PR 全表与 HTTP+poll PR 搜索未见新通用主动 GET 采集；对现有两个 HTTP 仓 REST PR 列表未返回匹配条目。
- 读取 [thingspanel-adapter-http](https://github.com/ThingsPanel/thingspanel-adapter-http) README 和本地检出 f87e259：设备 POST /api/v1/uplink 上报、设备向插件 GET long poll 下行、向设备 POST command/control；不是平台主动 GET 遥测。读取 [http-protocol-plugin](https://github.com/ThingsPanel/http-protocol-plugin) README，旧设备 POST 上报。现有专业 MTConnect/IEEE2030.5/OpenADR 等仅为专用接口，不复制。SQL 数据源连接器不是 HTTP GET 通用轮询。
- Kit 的 docs/marketplace-plugin-inventory-2026-12-01.md 、docs/marketplace-maintainer-handoff-2026-12-01.md 现有 HTTP Adapter 条目同一结论；不声称该历史清单覆盖所有市场私有条目。资源中心实时查重由 TP-819 总表记录。
- 本地相邻目录、connector-kit/connectors 及既有分工任务清单查找，无同名/同功能通用轮询器。新增 P001 独立本地仓，不更改旧 HTTP 插件。仅本地 commit，无远程操作。

## 已检验（本地代码及模拟）

| 项目 | 结果 / 记录 |
|---|---|
| 编译、race、vet | 见 test-results.txt |
| HTTP GET/认证 | none、Basic、Bearer、自定义 Header；无重定向；无效凭据拒绝，不将错误零化 |
| 分页与限流 | page/cursor 两页模拟、max_pages 上限、Retry-After、同配置缓存和凭据隔离 |
| 映射 | JSON Pointer 及 sum_paths、真 0、负值、倍率、可选空值/必选异常、UTC/Unix 毫秒、根响应业务成功谓词 |
| SDK 入口 | health、form、CFG、device list、无下行命令 |
| 模拟对账 | 携带专用平台身份访问 ServiceAccessList；覆盖设备配置注入时仅信接入点；新增、凭据轮换、离线失败不写遥测、恢复、解绑、旧 generation 禁止发布 |
| MQTT | 可选真实 loopback mosquitto broker 验证 QoS1 wire payload、online 状态，非实际平台 ACL |
| T001 及 T007 | 从实际交付 JSON 读取 13 profile（T001=1、T007=12），HTTP mock 回放；P001 生产映射逻辑验证期望值；真机型号未验 |
| 运维出口 | 显式 CIDR 拒绝非允许目标、抑制跳转/链路本地等地址；未在真实平台验证网络 ACL |

合成样本：examples 对应 APsystems local getOutputData、IAMMETER monitorjson；vendor API 字段与方向由独立模板核对厂商文档及 evcc 固定版本。所有值为构造的模拟数据，不是真机抓包。独立测试脚本、期待值及测试输出可复现。

## 不得混同的验收状态

| 关口 | 状态 |
|---|---|
| 代码完成 | 本地实现及提交 |
| 模拟验证 | 通过本地测试、模拟 HTTP 及 mock 管理平台、loopback broker |
| 正式平台安装、发现绑定、对账、读回与 ACL | **未执行**；任务书不授权安装部署，且没有确认隔离验收环境。真实 SDK legacy form 渲染、安装器身份、网络出口、租户/设备 ACL 仍须验收。 |
| 真机（各型号/固件、真实采集与可靠性） | **未执行**；设备样本不是实际采集 |
| 下行控制 | **不支持**，未验命令回执、状态变更、读回 |
| 正式镜像、远程仓库、定价/资源中心发布 | **未执行**；候选材料中的参考 image ID/CIDR 不是正式可安装签名目录。 |

阻塞/后续：指定许可、隔离验收平台与真实设备；运维填有效出口允许名单并校验网络隔离（共享平台未经网络控制禁止部署），SDK service identifier 与目录及 broker 前缀核对；生成多架构镜像、锁定摘要、实际平台安装和真机核对，最后由维护者评审批准发布。

2026-12-27 v1.4.10 实验安装发现：固定 Agent (prepare.go `safePreparationImage`) 会拒绝 Docker Image Config.Labels 非空、Volumes、OnBuild。实验镜像增加 OCI labels 后被正确拒绝，故发布 workflow 不传 labels；提交和镜像摘要记录在 GitHub workflow summary/外部清单。无标签镜像仍须通过实际安装测试，不声称已完成平台验收。
