# HTTP 主动采集 1.1.1（未发布候选）

免费基础插件，Apache-2.0 第一方代码；保留 NOTICE 及所有第三方/SDK
许可声明。适用于授权 HTTP/HTTPS JSON 设备接口主动采集。现网页市场
1.1.0 已审核、镜像摘要不变；本候选未生成/发布镜像，未进入正式签名目录，
正式默认安装仍为 1.0.1。正式发布时才填写实际不可变镜像摘要，不能复制
旧版本或实验室镜像摘要作为本版本。

## 安装与升级

保持 connectorKey、service_identifier、回调、MQTT prefix、租户/运行身份
不变。由管理员按 Connector Kit 签名安装规范选择已核验双架构镜像，
明确配置真实获准设备/API 网段 HTTP_POLL_ALLOWED_CIDRS（无默认、不允许 /0）。
固定 10s 绑定对账。采集保持原有认证、JSON Pointer、分页、缩放与限流，
凭据只在服务接入配置维护，禁止加入管理网、容器或云元数据地址。
老模板未配置新选项时保持原行为，不强制重做模板。

可选 source guards：`success_value_integer` 仅匹配 JSON 整数状态，不能
同时配置字符串 success_value；`freshness` 根据厂商文档选择 timestamp
或 age，超过门限、未来、缺失、类型不符或缓存过期均拒绝遥测。
真实零值保留。不得凭采集器时间假装物理测量时间；真实设备/现场有效期
由运营方确认。详见 [配置及历史验收](source-guard-candidate.md)。

## 监测与控制边界

现行正式 CE 1.4.10（后端 1.4.9）默认采集、不启用下行。新控制依赖包含
后端 PR [#323](https://github.com/ThingsPanel/thingspanel-backend-community/pull/323)
与迁移 028 的正式发行版及平台配置受管身份、租户隔离和对应控制模型。
旧平台不执行控制，不能使用实验环境开关强行开启。不允许任意 HTTP 写入，
不更改能源并网、校准、电池、安全或其他未验证参数。

现有候选范围：WLED 开关和亮度；AirGradient ONE 旧 3.x 适用型号显示和
LED 亮度。已在隔离真实平台配合合成设备验证独立读回与实际 ACK，保留
重复命令防护。SmartThings main switch 仅通过隔离协议/本地测试;
未完成真实设备验收或所有型号认证。

## 目前验收状态（代码候选，不是发行镜像）

- [stock CE 合成 source guards CI52322608508](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52322608508)
  精确源码 bc550d7，T039 grid 与 T053 ten-field 绑定、当前/历史、异常拒绝、
  恢复、在线、解绑成功。使用实验室本地构建镜像，不能宣称本版本正式镜像已验。
- [owner 候选后端控制 CI52326016969](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52326016969)
  精确源码 46892c2，后端 4bcf5604 构建、原版 Agent、WLED/AirGradient
  原有范围通过；T001/T007 基础监测回归通过。非正式 stock 后端控制。
- 本候选保留程序代码，容器采用已审旧签名安装 UID/GID 65534:65534
  配置；仍需实际双架构镜像、真实镜像摘要、精确该镜像 stock 监测及
  同一候选后端控制复验，再进入签名目录和市场审批。

T039 真实固件/认证/权益及其余 PV/charge 配置、T053 真实现场来源和原生
portable 模板验收仍需验证；T058 的 DSMR 原生时间和 999 字节容量问题
不在本次交付。未经验证不发布这些设备模板。
