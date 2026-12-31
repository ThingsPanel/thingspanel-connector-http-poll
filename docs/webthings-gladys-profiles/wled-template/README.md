# WLED 只读监测 · HTTP 主动采集（免费）

WLED 的本地 [JSON API](https://kno.wled.ge/interfaces/json-api/) 支持 `GET /json` 读取状态和信息。复用 HTTP Poll 1.1.1，不需要额外连接器，也不需要 Home Assistant 中转。资源中心已有 WLED 只读监测设备模板 1.0.0。

## 安装与配置

1. 管理员从官方签名安装目录安装 HTTP 主动采集 1.1.1，按照[插件安装说明](../../marketplace-1.1.1.md)在 `HTTP_POLL_ALLOWED_CIDRS` 仅允许实际获准的 WLED 局域网地址；共享部署另行落实租户网络隔离。
2. 在 ThingsPanel 的服务接入中选择 HTTP 主动采集。将 [配置示例](wled-voucher.json) 的内部 `poll_config` 复制到采集 JSON 字段。示例使用本地模拟地址，必须替换成现场设备的真实授权 `http://<WLED设备IP>/json`；按需设置认证及合理采集周期，认证不放入设备模板。
3. 从返回的 `/info/mac` 取得稳定设备标识，发现并绑定 WLED 只读物模型。升级或编辑时尽量保持既有设备标识与 endpoint 不变。
4. 检查当前、历史值及单位。布尔 `false` 是正常关灯读数；亮度为原始值 0–255，不是百分数。

| 字段标识 | JSON 路径 | 类型/意义 |
|---|---|---|
| on | /state/on | BOOL，开关状态（只读） |
| brightness_raw | /state/bri | INT，0–255 |
| led_count | /info/leds/count | INT，灯珠数量 |
| version | /info/ver | STRING，设备固件版本；缺失时不生成该项 |

## 验收与限制

在官方 ThingsPanel **1.4.11 Docker 公开预发布**中，真实签名 HTTP Poll 1.1.1 使用隔离合成设备验证了上述四项精确标识与字段类型、真实发现绑定、实时/历史读回及解绑：`false`、100、60、`0.14.4`，模拟设备写入次数为 0。[验收 CI](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/53013048310)。这是原仓配置从源码重建的测试，不代表对市场模板下载包原样导入或真实 WLED 硬件的验收。请核对现场固件和 JSON 字段。正式预发布不作为生产升级建议。

当前只读模板不发出开关、亮度、场景或效果控制。受管控制需要正式配套后端、权限和实机验收，不启用测试专用配置。若发现失败，请核对设备可达范围、`GET /json` 响应、MAC 字段以及物模型数据类型。
