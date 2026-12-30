# LEKTRI.CO basic monitoring with HTTP Poll 1.1.1

[简体中文](lektrico-http-poll-1.1.1.md)

Reuse the existing free HTTP Poll connector for owner-authorized 1P7K and 3P22K charging stations to display instantaneous power, session energy, charging time, raw charger state, and board temperature reading. No independent connector installation is required. Paid advanced features, billing, RFID, load management, charging control and station configuration changes are outside this integration.

## Safe connection

1. Install HTTP Poll 1.1.1 from the official signed ThingsPanel catalog, following the [installation guide](marketplace-1.1.1.md). With the owner's authorization, have the installer verify the actual model, firmware, local interface and authentication requirements.
2. The [1P7K RPC documentation §6.5](https://cloud.lektri.co/docs/firmware/1p7k/) and [3P22K RPC documentation §6.5](https://cloud.lektri.co/docs/firmware/3p22k/) define a parameterless Charger_info.Get operation. The [manufacturer SDK](https://github.com/Lektrico/lektricowifi/tree/a687d9472a5a35a8da55a14161c513ccc33008f2) confirms the exact request **GET `/rpc/charger_info.get`**, with no query or body.
3. Use a dedicated owner-authorized application gateway on an isolated network. Bind each device to one unique fixed upstream address. Allow only the exact method and raw path; reject all other paths, queries, bodies, write methods, redirects and unauthorized credentials. Set `HTTP_POLL_ALLOWED_CIDRS` to permit only the corresponding isolated gateway address (IPv4 /32) and block the connector's direct access to the charging station, other tenants and platform management networks. Never expose the station or gateway publicly or disable device protections. Do not connect if these requirements cannot be enforced.
4. In the ordinary service access form, select `auth_type=none` only when the local gateway explicitly provides an owner-authorized unauthenticated monitoring entry. Enter JSON into the `poll_config` text field. This single-field illustration uses a reserved test address and cannot be deployed as shown:

   ```json
   {
     "endpoint": "http://192.0.2.78/rpc/charger_info.get",
     "static_device_id": "synthetic-lektrico",
     "interval_seconds": 15,
     "fields": [{"key":"power","path":"/instant_power","unit":"W","required":true}]
   }
   ```

   Replace the address and asset identifier with the authorized gateway and a stable unique identifier. Add the remaining four fields below. The 15-second interval is a synthetic acceptance setting, not a manufacturer-specified polling rate. Set the actual interval according to the permissible device and gateway load.
5. Bind the discovered device to its corresponding monitoring model. Compare current and historical readings and units with the actual equipment without actively changing charging state for the test.

## Five monitoring points

| Identifier | JSON Pointer | Unit |
|---|---|---|
| `power` | `/instant_power` | W |
| `session_energy` | `/session_energy` | Wh |
| `charge_time` | `/charging_time` | s |
| `state` | `/charger_state` | raw A–F state |
| `temperature` | `/temperature` | raw board temperature (unit unconfirmed) |

All fields are required and the scaling factor is 1. Keep the state as a string and the temperature as a number; do not label it °C. Session energy is not lifetime energy or a billing record. The documented response has no device-source timestamp, so it cannot establish source-reading freshness; do not invent a source timestamp. Missing fields and HTTP errors do not write readings, and valid zero values are preserved.

## Verification scope

[CI 52863355014](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52863355014) installed HTTP Poll 1.1.1 from signed catalog v117 on Linux AMD64 with unmodified ThingsPanel 1.4.10 (backend 1.4.9). Both synthetic models passed the exact request allowlist, discovery and binding, five current and historical readings, online state and unbinding gates. Each model actually returned missing-required-field and HTTP 503 fault responses; neither contaminated current or historical data. Recovery produced new data and correctly preserved valid zero values. The acceptance used isolated simulated devices, not physical charging stations or deployed site gateways.

See the [connector guide](../README.md) for general configuration fields.
