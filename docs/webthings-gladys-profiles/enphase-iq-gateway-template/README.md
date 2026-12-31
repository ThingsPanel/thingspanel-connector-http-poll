# Enphase IQ Gateway 接入模板（复用 HTTP 主动采集，免费）

无需新增二进制插件。适用厂家已经启用的本地 HTTPS IQ Gateway API，基于 [2025-06 官方 TEB-00060-2.0-EN](https://enphase.com/download/iq-gateway-local-apis-or-ui-access-using-token) Appendix E/G。两个配置使用已上架 `http-poll` v1.1.1 的租户接入点，均只读；按型号、固件、权限现场确认，未实机验收。

- `production.json`：生产电表已安装启用时使用，固定 GET `/api/v1/production`。今日/七日/累计单位 Wh，瞬时功率 W；返回无设备时间时使用采集时间。占位域名和静态标识分别替换为目标网关可信 HTTPS 地址和核对过的网关序列号。
- `inverters.json`：GET `/api/v1/production/inverters`，按实际 serialNumber 发现每个微逆变器，lastReportDate Unix 秒作为设备观测时间。厂家称数据约每五分钟更新；示例启用 1.1.1 的时间有效期门（600 秒，本模板策略）。过期、未来或缺失的设备时间拒绝上报测量；真实零值有效。重复的采样时间不是新的设备测量，须以实际设备时间判断。
- 两份文件为完整示例接入点 voucher，不是平台直接导入物模型包。创建两个独立接入点（不同 endpoint），表单 `poll_config` 填内层对象，独立 auth_type=bearer、auth_token 由设备所有者通过厂家合法方式签发后填入，示例占位绝不可直接使用。使用对应字段创建物模型并绑定发现设备。
- 运维按 `http-poll` README 配置精确 `HTTP_POLL_ALLOWED_CIDRS`、租户网络隔离及合法 CA 信任；TLS 验证不能关闭；正式签名 1.1.1 未提供自行导入网关证书的 Agent 参数。仅在已有受信 CA 并匹配主机名时使用原版；厂家自签现场网关应等待经审核的独立可信证书支持（[候选边界](TLS-REVIEW.zh-CN.md)），不接受不安全跳转、不向公网开放内网网关。厂商 API token 到期时由所有者轮换；不自动获取 token，不绕过权限、不执行控制。
- 仅验证具备生产电表 API 和微逆变器 API 两个明确定义的只读路径；不宣称其他型号、消费计量、电池控制或云 API 支持。实际 401/403、空数组、未绑定设备、不完整字段不得产生正常测量。模拟回归不代表正式 ThingsPanel 整链验收。
- 商业策略：模板免费；多站点经过实机验证的交付与维护服务另行收费，不销售厂家 API 凭据。
