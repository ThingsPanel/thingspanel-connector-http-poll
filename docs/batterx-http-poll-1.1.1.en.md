# batterX Home / liveX local monitoring (HTTP Poll 1.1.1)

[简体中文](batterx-http-poll-1.1.1.md)

Use the existing free HTTP Poll connector; no separate batterX plugin is needed. It is intended for batterX Home equipment with the documented liveX CurrentState API, monitoring grid, solar and battery power plus state of charge. Verify the actual model, firmware and available fields before integration. This guide does not implement battery, inverter, grid or other control commands.

## Setup

1. Install HTTP Poll 1.1.1 from the official signed ThingsPanel catalog; see the [general installation guide](marketplace-1.1.1.md). Confirm with the device owner or authorized installer that the API is available and its use is permitted.
2. The manufacturer documents local HTTP with the fixed request **GET `/api.php?get=currentstate`**. Measurements update every five seconds, and the manufacturer recommends limiting total liveX API traffic to one request per second. This integration was tested at a ten-second polling interval; consider other monitoring tools, discovery operations and device load when checking aggregate traffic. Increase the interval if needed.
3. Keep the endpoint on an isolated, tenant-specific device network; never expose liveX HTTP to the Internet. Set `HTTP_POLL_ALLOWED_CIDRS` to only the explicitly authorized destination (a single IPv4 address uses /32). Enforce an owner-authorized gateway rule that permits only the precise destination address, port and GET path/query above, rejecting other paths, query parameters, methods, request bodies and redirects. A CIDR or a GET-only rule is insufficient: other GET queries can modify equipment state. Do not disable security controls or bypass authentication. Do not proceed if the network and application-level isolation cannot be enforced.
4. Create an HTTP Poll service access point. In the ordinary form select `auth_type=none` only for an owner-authorized, verified local endpoint without authentication. Enter a JSON object into the `poll_config` field; do not upload a template file. The following one-field illustration contains a reserved example address and is not a complete site configuration:

   ```json
   {
     "endpoint": "http://192.0.2.31/api.php?get=currentstate",
     "interval_seconds": 10,
     "static_device_id": "synthetic-batterx",
     "fields": [{"key":"grid_power_w","path":"/2913/0","unit":"W","required":true}]
   }
   ```

   Replace the example address with the permitted site gateway or endpoint and choose a stable identifier unique within the tenant; it is not hardware authentication. Create one access point for each real device, not both local- and external-PV variants for the same unit. See the [field configuration reference](../README.md).
5. Confirm the response fields below, create the matching tenant thing model, discover and bind the device. Compare current and historical readings, online status, grid direction and battery charge/discharge direction against known site conditions. Do not change equipment operating state to test monitoring.

## Field mapping and PV selection

| Field | JSON Pointer or calculation | Unit | Meaning |
|---|---|---|---|
| `grid_power_w` | `path=/2913/0` | W | Grid meter power; preserve the raw sign and verify import/export orientation on site |
| `pv_local_power_w` | `path=/1634/0` | W | Total local liveX solar power |
| `battery_power_w` | `path=/1121/1`, `scale=-1` | W | Normalized convention: positive charging, negative discharging; confirm direction on site |
| `soc_pct` | `path=/1074/1` | % | State of charge (manufacturer's Capacity Plus %) |
| `source_logtime` | `path=/logtime` | none | Original time string; not a ThingsPanel sample timestamp or freshness determination |
| `pv_external_power_w` | `path=/2913/3` | W | Include only when an additional PV inverter has a corresponding confirmed external meter |
| `pv_total_power_w` | Local only: `path=/1634/0`; external: `sum_paths=["/1634/0","/2913/3"]` | W | Choose local power or the sum based on actual wiring |

Set each selected numeric field to `required:true`. Scale defaults to 1; use -1 for battery power. For local PV only, omit the external field. For external PV, require both components. Missing or invalid data is not zero; an actual zero remains zero. Do not interpret the timezone-less `logtime` as UTC and do not treat platform observation time as device measurement time.

## Validation scope

[CI 52853961787](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52853961787) passed on signed catalog v117, Linux AMD64, stock ThingsPanel 1.4.10 (backend 1.4.9) with a synthetic external-PV device. It covered actual HTTP Poll 1.1.1 installation, exact query allowlist checks, discovery, binding, current and historical changing values, online status and unbinding. This is not physical-device or site-gateway acceptance. Confirm exact model, firmware, fields, network isolation and authorization before deployment.

References: [manufacturer CurrentState endpoint](https://github.com/batterX/LiveSmart-Home/wiki/Get-CurrentState), [field IDs and units](https://github.com/batterX/LiveSmart-Home/wiki/CurrentState-IDs), [manufacturer API guidance](https://batterx.gitbook.io/batterx-livex-api). Battery sign and external-PV calculation also follow the [pinned evcc monitoring mapping](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/meter/batterx.yaml); its control logic is not used.
