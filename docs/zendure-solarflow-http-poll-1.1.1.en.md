# Local monitoring for Zendure SolarFlow 2400 AC / 2400 Pro (HTTP Poll 1.1.1)

[中文](zendure-solarflow-http-poll-1.1.1.md)

Use the existing free HTTP Poll connector to ingest local battery reports from SolarFlow **2400 AC (not AC+) and 2400 Pro** into ThingsPanel. It provides separate charging and discharging power, state of charge (SOC), battery voltage, and reported battery pack count for residential energy-storage monitoring. No separate Zendure connector is required. This profile does not access Zendure cloud services or change battery settings, dispatch energy, or send control commands.

## Setup

1. Install HTTP Poll 1.1.1 from the official signed installation catalog. See the [installation guide](marketplace-1.1.1.md). The equipment owner or authorized installer must independently confirm the exact model, firmware, and permission to use the enabled local interface. The [current vendor integration instructions](https://github.com/Zendure/zenSDK/blob/main/README.md) note that newer affected firmware disables local HTTP by default; the owner enables it through the official app HEMS flow and exits to apply the setting. Only the equipment owner should perform this step; the connector does not enable HEMS, change equipment configuration or bypass permissions.
2. The manufacturer-documented local HTTP report uses fixed **GET `/properties/report`** for data retrieval. Use only a trusted, tenant-isolated equipment network. Include only the explicitly authorized equipment address (IPv4 /32) in `HTTP_POLL_ALLOWED_CIDRS`. Enforce the exact destination address, actual port, GET method and path on the equipment-side network or owner-authorized gateway; reject other queries, request bodies, writes and redirects. Never expose an unauthenticated equipment endpoint to the public network or other tenants.
3. Create an ordinary HTTP Poll service access point. If the owner confirms this local interface requires no authentication, select `auth_type=none` and enter the following JSON **object** into the `poll_config` field, rather than importing a template. Replace the placeholder endpoint and identifiers with authorized site values. Keep the actual serial number private in the access configuration.

   ```json
   {
     "endpoint": "http://owner-approved.example.invalid/properties/report",
     "auth": {"type": "none"},
     "interval_seconds": 30,
     "timeout_seconds": 8,
     "records_path": "",
     "static_device_id": "owner-asset-alias",
     "success_path": "/sn",
     "success_value": "REPLACE-WITH-OWNER-SERIAL",
     "fields": [
       {"key": "pack_input_power_w", "path": "/properties/packInputPower", "unit": "W"},
       {"key": "output_pack_power_w", "path": "/properties/outputPackPower", "unit": "W"},
       {"key": "battery_soc_pct", "path": "/properties/electricLevel", "unit": "%"},
       {"key": "battery_voltage_v", "path": "/properties/BatVolt", "unit": "V", "scale": 0.01, "required": false},
       {"key": "battery_pack_count", "path": "/properties/packNum", "unit": "", "scale": 1, "required": false}
     ]
   }
   ```

   The 30-second period and 8-second timeout are example values, not an OEM frequency guarantee. Use a longer period when site-specific limits require it. The static alias must be tenant-unique and stable. A report is accepted only when its `/sn` exactly matches the owner-confirmed serial string; this is not a password or cryptographic device authentication and cannot replace model, firmware and network authorization checks. Before saving, verify that the actual outer voucher, including escaped JSON and real address/serial/alias, fits the 999-byte budget; never truncate values.

4. Create the corresponding telemetry fields in the tenant's own thing model, then discover and bind normally. Verify current and historical values, units and online status. Do not bind an old and new configuration to the same device simultaneously. Never actively change equipment operation to test monitoring.

## Five reported fields

| Identifier | JSON Pointer | Unit | Meaning |
|---|---|---|---|
| `pack_input_power_w` | `/properties/packInputPower` | W | OEM field corresponding to battery discharge power; required |
| `output_pack_power_w` | `/properties/outputPackPower` | W | OEM field corresponding to battery charge power; required |
| `battery_soc_pct` | `/properties/electricLevel` | % | Reported average battery SOC; required |
| `battery_voltage_v` | `/properties/BatVolt`, scale 0.01 | V | Battery voltage; optional |
| `battery_pack_count` | `/properties/packNum`, scale 1 | none | Reported battery pack count; optional |

Keep charge and discharge readings separate; do not infer net power, cumulative generation or cost. Missing or invalid required values must not be substituted with zero; omit invalid optional fields, preserve genuine zero. This generic mapping does not validate physical ranges. Collector observation time is not the physical device sample time. Do not configure guessed timestamps or freshness rules when the manufacturer does not establish a source timestamp.

## Verification and references

[CI 52882636156](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52882636156) used synthetic equipment reports with the official signed catalog v117, Linux AMD64, and stock ThingsPanel 1.4.10 (backend 1.4.9). The actual HTTP Poll 1.1.1 installation verified discovery/binding, all five current and historical fields, online status, rejection of wrong/missing serial numbers, HTTP 503 with no telemetry contamination, recovery with zero discharge and nonzero charge, and unbinding. This was an isolated synthetic-report acceptance; confirm actual equipment firmware, interface and authorization at the installation site. It does not establish hardware compatibility or control capability.

References: manufacturer [zenSDK pinned source](https://github.com/Zendure/zenSDK/tree/9b683892e84b8ffeb905ed52c066ea9b3ebc42c8), its [reported-field documentation](https://github.com/Zendure/zenSDK/blob/9b683892e84b8ffeb905ed52c066ea9b3ebc42c8/docs/en_properties.md), and the manufacturer [MIT Zendure-HA pinned source](https://github.com/Zendure/Zendure-HA/tree/0b7b848fbcc77fe6335f2b319cc9930ac7393b8c) for AC/Pro model and state mapping. Only interface and field facts are referenced; vendor code is not copied, and equipment interface-use authorization remains necessary.
