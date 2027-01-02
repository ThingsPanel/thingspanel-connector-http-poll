# AirGradient ONE 原始环境监测 · HTTP 主动采集（免费）

适用于支持旧版 `GET /measures/current` 本地 JSON 接口及以下字段的 AirGradient ONE。复用 HTTP Poll 1.1.1，原资源中心已提供 AirGradient 原始环境监测模板；不另建协议插件或依赖 Home Assistant 中转。参考 [AirGradient 官方本地 API](https://www.airgradient.com/documentation/local-api/) 和 [固件接口资料](https://github.com/airgradienthq/arduino/blob/master/docs/local-server.md)。不同固件会提供不同原始/补偿字段，请按实际型号和响应确认；本例不声称 Open Air 的硬件兼容。

## 安装与配置

1. 管理员从官方签名安装目录安装 HTTP 主动采集 1.1.1。按照[插件安装说明](../../marketplace-1.1.1.md)将 `HTTP_POLL_ALLOWED_CIDRS` 限定为设备所有者明确授权的地址，共享部署另外实施租户设备网络隔离。
2. 创建 HTTP Poll 服务接入点，将 [配置示例](airgradient-voucher.example.json) 内部 `poll_config` 复制到采集 JSON 字段；把文档保留地址 `192.0.2.10` 替换为实际 AirGradient 设备的授权地址。根据现场返回确认 `/measures/current`。
3. 把 `static_device_id` 替换为设备所有者核对的稳定序列号或监测设备标识。若选 `device_id_path`，只能在实际响应提供稳定标识时使用；两者二选一。不要把同一静态标识复用于不同设备。
4. 发现设备并绑定对应只读模板、检查当前数据、历史、时间及物理单位；建议初始间隔 60 秒并按厂商固件上报周期调整。

| 字段标识 | JSON 路径 | 单位 |
|---|---|---|
| co2_ppm | /rco2 | ppm，必选 |
| pm25_ugm3 | /pm02 | µg/m³，可缺失 |
| temperature_c | /atmp | °C，可缺失 |
| humidity_pct | /rhum | % RH，可缺失 |

这四项是原始读数，不等同于修正后的环境数据。缺失的可选字段不应当填 0，实际零值正常；对照现场固件与校准政策。采集时间为接收样本的时间（没有厂商观测时间时），不要将它描述为独立设备校准时间。当前不做自动校准/显示亮度/LED 写入。

## 验收范围

官方 ThingsPanel **1.4.11 Docker 公开预发布**采用原仓 HTTP Poll 1.1.1 正式签名镜像，隔离合成 ONE 接口以真实服务接入完成发现、绑定、四个精确字段 ID 实时和历史回读（500 ppm、12 µg/m³、22 °C、48% RH），解绑成功且整套测试无设备写入。[验收 CI](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/53013048310)。没有使用真实硬件，也没有将市场下载包原样导入；暂不宣称任何写入控制。若现场无读数，确认实际型号/固件、网络授权和响应字段，不放宽 TLS 或网络限制。
