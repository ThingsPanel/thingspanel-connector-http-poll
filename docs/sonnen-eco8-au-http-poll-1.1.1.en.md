# Local monitoring configuration example for sonnen eco 8 single-phase (Australia)

[中文](sonnen-eco8-au-http-poll-1.1.1.md)

Use the existing free HTTP Poll 1.1.1 connector to map an owner-authorized local status interface to four telemetry values: household consumption, PV power, battery power and SOC. No additional brand connector is needed. The scope is limited to the interface described on pages 2–3 of the manufacturer's Australian [TN007 single-phase eco 8 technical note](https://www.sonnensupportaustralia.com.au/uploads/2/9/8/5/29857561/tn007_-_sonnen_-_1-ph_-_drm_-_option_b.pdf#page=2), which does not specify a firmware version. This generic configuration path does not imply manufacturer distribution permission, all-model compatibility or battery control.

## Setup

1. The owner or authorized installer must verify the actual nameplate model, region, firmware, current Dashboard Read API document, units, sign direction, access permission and lawful activation. The manufacturer's [release notes](https://www.sonnen.de/rln-sb) indicate that REST API documentation can change with the Dashboard. Do not enable the Write API or use write tokens. If the device requires authentication, use the documented read authorization and secure transport for its actual firmware instead of this unauthenticated example.
2. Install [HTTP Poll 1.1.1 from the official signed catalog](marketplace-1.1.1.md). The administrator must restrict `HTTP_POLL_ALLOWED_CIDRS` to the actual owner-approved device address (IPv4 /32). Tenant-dedicated network isolation and the owner-authorized application gateway must enforce the exact destination and port 8080, sole **GET `/api/v1/status`**, no query or request body, other paths, writes or redirects. Never expose it publicly or permit cross-tenant or management-network access. Plain HTTP is neither encrypted nor authenticated; use only on a trusted authorized isolated LAN, never bypass TLS verification.
3. After confirming the local status endpoint legitimately requires no token, select `none` for `auth_type` and enter this JSON object in `poll_config` (not a device-template import). Replace the nonfunctional hostname with the verified actual address and use a unique stable owner asset alias.

```json
{
  "endpoint": "http://owner-approved.example.invalid:8080/api/v1/status",
  "auth": {"type": "none"},
  "interval_seconds": 15,
  "timeout_seconds": 5,
  "records_path": "",
  "static_device_id": "owner-asset-alias",
  "success_path": "/IsSystemInstalled",
  "success_value_integer": 1,
  "fields": [
    {"key": "house_consumption_w", "path": "/Consumption_W", "unit": "W"},
    {"key": "pv_power_w", "path": "/Production_W", "unit": "W"},
    {"key": "battery_power_w", "path": "/Pac_total_W", "unit": "W"},
    {"key": "soc_percent", "path": "/USOC", "unit": "%"}
  ]
}
```

   The 15-second interval and 5-second timeout are examples, not a manufacturer rate entitlement. Increase the interval as required. The outer example voucher is 608 bytes; the actual complete serialized form, with address and any authorization, must not exceed 999 bytes. Never truncate. Neither a static alias nor `IsSystemInstalled=1` authenticates a device; the owner must verify the actual asset and network identity.
4. Create four corresponding tenant ThingModel telemetry fields, discover and bind normally, and check current values, history, online status, units and power direction. Do not bind the same device twice or actively change equipment state to test collection.

| Field | JSON Pointer | Unit | Meaning |
|---|---|---|---|
| `house_consumption_w` | `/Consumption_W` | W | Household consumption |
| `pv_power_w` | `/Production_W` | W | PV production |
| `battery_power_w` | `/Pac_total_W` | W | Signed battery power: positive discharge, negative charge |
| `soc_percent` | `/USOC` | % | Reported state of charge |

All fields are required. Invalid, missing or null values and a status other than integer 1 are not written; real zero is kept. Do not configure a guessed `Timestamp` or freshness rule (the example lacks an explicit timezone). Platform observation time is not physical sample time; do not infer grid power or use this for billing or control decisions. The generic mapping is not a physical range check; verify on site.

## Verified scope

[CI 52901899762](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52901899762) passed the actual isolated stock ThingsPanel 1.4.10 platform (backend 1.4.9), official signed default v120, Linux AMD64 with the existing 1.1.1 connector and synthetic endpoint: discovery/binding, all four current and historical values, online status, required-null/not-installed/HTTP503 rejection, a fresh rejection request via independently persisted authorized unbound probe, probe removal, zero and discharge recovery, and unbinding. No actual sonnen device, cloud or manufacturer account was contacted; real model/firmware and site authentication remain to be verified. No grid metering, other region/model, device control or paid function is included. Only public interface facts were referenced, not manufacturer code. Owners must confirm permission for third-party access and use of the applicable device/API.
