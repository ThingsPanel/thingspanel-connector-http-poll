# V2C Trydan basic monitoring (HTTP Poll 1.1.1)

[中文](trydan-http-poll-1.1.1.md)

Use the existing free HTTP Poll connector for an owner-authorized V2C Trydan. The basic fields are charging state, power, session energy, charging time and error code. Optionally add charger-reported phase voltage, or reported household consumption and photovoltaic generation. No additional plugin is required. Paid advanced functions, billing, charging control, current limits and configuration writes are excluded.

## Safe connection

1. Install HTTP Poll 1.1.1 from the official signed directory ([instructions](marketplace-1.1.1.md)). V2C [local API](https://v2charge.com/support/integrations-api-mcp/) and [HTTP field reference](https://docs.google.com/spreadsheets/d/e/2PACX-1vQGA_7Z4YaSMZeHRTnAP6z_82dVPmM33NxJhvsDBEFn8LyWjX-RX_fkR7KCErqAE4aGFvPrUufooHoM/pubhtml#gid=1147522182) specify **GET `/RealTimeData`** without arguments from firmware 2.1.16. Newer fields depend on firmware. Confirm the original Trydan model and firmware on site; do not infer compatibility with Trydan Pro, Alva or bidirectional products.
2. The local HTTP interface has no verifiable password-level authentication. Use an owner-authorized, isolated application-layer gateway with one fixed upstream address. Permit only the exact raw GET method/path `/RealTimeData` without query or body; reject encoded variants, write routes, redirects and other paths. Other vendor GET routes can modify settings; neither GET nor a CIDR alone is a read-only guarantee. Restrict `HTTP_POLL_ALLOWED_CIDRS` to the dedicated gateway /32, block direct device access and other tenants or platform networks, and never expose the interface publicly or change device protection or existing charging control. Do not connect if these conditions cannot be met.
3. Choose `auth_type=none` only for that approved unauthenticated gateway, leaving the other authentication fields blank. Paste **one** compact JSON example below into the `poll_config` text field. Replace the reserved example address with the approved gateway, `static_device_id` with a unique stable tenant asset name, and `success_value` with the exact device-reported `ID`. ID matching is not cryptographic authentication. The default polling interval is 15 seconds; confirm permissible device/gateway load.
4. The complete serialized service-access configuration, including the `poll_config` string and all authentication fields, must fit the stock 999-byte limit. The examples are 882 and 765 bytes respectively; recheck the real address, asset ID, escaping and serialization. If too long, use fewer points, never truncate or remove numeric/identity checks. Choose only one profile per physical charger to avoid duplicate polling.

## Profile A: charger-reported phase voltage

```json
{"endpoint":"http://192.0.2.10/RealTimeData","static_device_id":"trydan-owner","success_path":"/ID","success_value":"OWNER-ID-PLACEHOLDER","fields":[{"key":"charge_state","path":"/ChargeState","scale":1},{"key":"power","path":"/ChargePower","unit":"W"},{"key":"session_energy","path":"/ChargeEnergy","unit":"kWh"},{"key":"charge_time","path":"/ChargeTime","unit":"s"},{"key":"slave_error","path":"/SlaveError","scale":1},{"key":"voltage_l1","path":"/VoltageMeasure_L1","unit":"V","required":false},{"key":"voltage_l2","path":"/VoltageMeasure_L2","unit":"V","required":false},{"key":"voltage_l3","path":"/VoltageMeasure_L3","unit":"V","required":false}]}
```

## Profile B: household and photovoltaic power

```json
{"endpoint":"http://192.0.2.10/RealTimeData","static_device_id":"trydan-owner","success_path":"/ID","success_value":"OWNER-ID-PLACEHOLDER","fields":[{"key":"charge_state","path":"/ChargeState","scale":1},{"key":"power","path":"/ChargePower","unit":"W"},{"key":"session_energy","path":"/ChargeEnergy","unit":"kWh"},{"key":"charge_time","path":"/ChargeTime","unit":"s"},{"key":"slave_error","path":"/SlaveError","scale":1},{"key":"house_w","path":"/HousePower","unit":"W","required":false},{"key":"pv_w","path":"/FVPower","unit":"W","required":false}]}
```

Both retain `charge_state` (raw numeric state), `power` (W), `session_energy` (kWh for the current session, not lifetime/billing), `charge_time` (s) and `slave_error` (raw numeric error code). Profile A adds `voltage_l1/l2/l3` (V, voltage offered/reported by the charge point as described by V2C, not independent grid voltage measurement). Profile B adds `house_w` (W, reported household consumption) and `pv_w` (W, reported photovoltaic generation); do not infer net power, grid direction or settlement. Confirm the actual metering chain and direction. Additional fields are `required:false`: missing, null or invalid numeric fields create no sample, and a valid zero remains zero. Never invent measurements or source timestamps. Bind the corresponding monitoring model and verify the fields, units and readings on site.

## Verification scope

[CI 52864717081](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52864717081) installed the exact existing approved 1.1.1 image on stock ThingsPanel 1.4.10 (CE 1.4.9), Linux AMD64, with the unmodified Agent and an isolated test-signed directory. Three distinct synthetic devices passed tenant discovery, binding, current/history, online status and unbinding for both extended profiles and sparse prior fields; absent optional data was not generated and foreign-tenant device-detail access was denied. This does not re-release the official default directory or certify physical chargers, on-site gateways or portable native templates. Monitoring does not require operating the charger for verification.

Generic configuration: [connector documentation](../README.md).
