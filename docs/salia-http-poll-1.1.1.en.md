# Hardy Barth Salia basic monitoring (HTTP Poll 1.1.1)
[简体中文](salia-http-poll-1.1.1.md)

Use the existing free HTTP Poll connector for three metering points on cPH2 Salia and cPµ2 Pro Salia. This guide covers the synthetic acceptance scope for standard Salia firmware 2.5.1 only, not other hardware or firmware. No separate Hardy Barth plugin is needed. Advanced charging control, load management, pricing, RFID, billing and other commercial extensions are outside this free basic monitoring scope. No charger control commands are used.

## Safe setup

1. Install HTTP Poll 1.1.1 from the official signed ThingsPanel catalog; see the [installation guide](marketplace-1.1.1.md). Obtain owner authorization and have the installer confirm the actual model, Salia controller, firmware, meter units and access permission. Older cPH1/eCB1, non-Pro cPµ2, firmware 2.5.0 or earlier, and 2.90.x are out of scope. The [vendor security advisory](https://docs.echarge.de/firmware/security-advisories/echarge-sa-2026-001) identifies version 2.5.1 as a corresponding security fix; do not expose the device HTTP endpoint to the public Internet.
2. The [manufacturer Snapshot API](https://docs.echarge.de/api/salia/snapshot) supports reading the metering subtree. Use only the exact **GET `/api/?path=secc%2Fport0%2Fmetering&reset=`**. According to the manufacturer, `reset` requests a fresh read of existing measurements from the internal MQTT broker (about two seconds); it does not restart the charger or change settings.
3. **Use an independent, owner-approved application-layer gateway.** Give each metering pole one fixed upstream device address and port, permit only the exact method, raw path and complete query above, and reject request bodies, other query parameters, writing methods, redirects and unauthorized credentials. The same API route also accepts writes; a GET-only or CIDR-only rule is insufficient. In the tenant's isolated network, restrict `HTTP_POLL_ALLOWED_CIDRS` to the approved gateway address (IPv4 /32) and deny direct connector access to the charger, other tenants and platform management networks. Do not disable security protections. If this isolation cannot be enforced, do not deploy this configuration.
4. In the ordinary service access form choose `auth_type=none` only for an explicitly owner-authorized monitoring gateway endpoint without authentication. Enter the acquisition JSON in the `poll_config` text field. The following partial one-field illustration uses a reserved test address and is not a complete site configuration:

   ```json
   {
     "endpoint": "http://192.0.2.77/api/?path=secc%2Fport0%2Fmetering&reset=",
     "interval_seconds": 15,
     "static_device_id": "synthetic-salia",
     "success_path": "/meter/available",
     "success_value": "1",
     "timestamp_path": "/timestamp",
     "timestamp_mode": "rfc3339",
     "freshness": {"mode":"timestamp","max_age_seconds":60},
     "fields": [{"key":"active_power","path":"/power/active_total/actual","scale":0.1,"unit":"W","required":true}]
   }
   ```

   Replace the example with the authorized gateway address and a stable unique local asset identifier, then add the other two fields below. The fifteen-second polling interval and sixty-second freshness limit are synthetic test parameters, not vendor recommendations. For a site deployment determine actual measurement time, clock reliability, gateway load and permitted request rates. Enable the timestamp check only after confirming the meter reports an explicit UTC measurement timestamp; never invent timestamps.
5. Discover and bind the device to a matching monitoring-only thing model in the tenant. Compare current and historical readings with actual meter units. Do not change charging behavior to test monitoring.

## Three metering points

| Field | JSON Pointer | Scale | Unit |
|---|---|---:|---|
| `active_power` | `/power/active_total/actual` | 0.1 | W |
| `meter_energy` | `/energy/active_total/actual` | 0.001 | kWh |
| `current_l1` | `/current/ac/l1/actual` | 0.001 | A |

Raw units are deci-watts, watt-hours and milliamps, respectively. Energy is the meter's total active-energy reading, not a charging-session total or billing record. All three fields are required; the availability predicate must be string `"1"`. Missing, invalid or expired readings are not written as telemetry; an actual zero remains zero. The timestamp is the last meter reading's source time. Confirm site gateway and actual metering units.

## Validation scope

[CI 52860939642](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52860939642) passed with signed catalog v117, Linux AMD64, stock ThingsPanel 1.4.10 (backend 1.4.9), and actual HTTP Poll 1.1.1 installation for the two synthetic models. Each passed exact query allowlist, discovery and binding, current and historical readings. At least two stale responses per pole were not written into current or historical data; fresh readings subsequently recovered with actual zero values preserved. Online and unbind checks passed. These are synthetic acceptance results, not validation of real equipment, an actual site gateway, production authorization or billing compliance.

References: [manufacturer Salia REST API](https://docs.echarge.de/api/salia), [Snapshot requests](https://docs.echarge.de/api/salia/snapshot), [metering fields and units](https://docs.echarge.de/api/salia/metering), [2.5.1 security advisory](https://docs.echarge.de/firmware/security-advisories/echarge-sa-2026-001). General form configuration is in the [connector documentation](../README.md).
