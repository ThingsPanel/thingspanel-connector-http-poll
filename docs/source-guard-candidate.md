# Optional HTTP polling source guards — unreleased candidate

This is an unreleased test candidate reconciled onto owner main fdc64346; no release or published image changes. Existing vouchers without a `freshness` property keep
the previous behavior. Opt in only after confirming the exact device contract,
clock synchronization and a site-appropriate maximum age.

Timestamp example (Cozify HAN documented `/meter`, receipt timestamp in epoch ms):
```json
{
  "timestamp_path": "/ts",
  "timestamp_mode": "unix_ms",
  "freshness": {"mode": "timestamp", "max_age_seconds": 20}
}
```
This is a fragment of an existing poll_config, not a complete voucher. The
numeric source value must be a nonnegative JSON integer (not a string); explicit
`unix` seconds or `unix_ms` milliseconds; `rfc3339` accepts explicit UTC only
(`Z` or `+00:00`, optional 1–9 fractional second digits). Missing, null, wrong
type, overflow, future and older-than-maximum timestamps reject that sample
without publishing telemetry. Exact equality at the threshold is accepted at
validation, but a sample whose deadline expires before dispatch is rejected.

Age example (only if manufacturer explicitly documents integer seconds):
```json
{
  "freshness": {
    "mode": "age",
    "age_path": "/documented_age",
    "age_unit": "seconds",
    "max_age_seconds": 20
  }
}
```
Use `milliseconds` only when explicitly documented; no inferred unit or
conversion of age to a fabricated source timestamp. Age mode publishes the
existing collector poll time as observed_at, not an inferred device time.
The entire request duration counts against the remaining age budget.
Timestamp mode preserves the reported source time exactly. Max age is an
integer 1..86400 seconds; all paths are JSON pointers relative to each record.
No pagination or combined timestamp/age mode in this narrow candidate. An
invalid sample retains discovery identity, produces offline status but no
telemetry, and cannot overwrite last-known values. Cached data is rechecked
before sending, including after MQTT connection. The gate is not an
authentication or anti-replay guarantee; it trusts the authorized device's
documented timestamp/age contract and cannot guarantee transport delivery
time or the physical sensor measurement time. Existing GET/CIDR/auth and
payload mapping limits remain unchanged.

Cozify HAN public [OpenAPI](https://cozify.github.io/docs/files/han-1.0.yaml)
documents the exact reader receipt timestamp as an integer in milliseconds.
The lab threshold 20 seconds is synthetic only, not a manufacturer freshness
recommendation. A real installation must configure the threshold for its actual
meter update interval and only use an endpoint authorized by its owner.

## Integer status gate

The existing optional string status guard remains unchanged. For a vendor-documented JSON integer status, set both `success_path` and `success_value_integer` (not `success_value`). The matched value must be a JSON integer token, not a number encoded as a string, a boolean, a fractional/exponent token, or null. Missing, wrong, or malformed status rejects the sample. When used together, both freshness and status guards must pass. This is not an authentication or control feature.

## Historical acceptance and current boundary

The former PR #3 branch head [e2364180](https://github.com/ThingsPanel/thingspanel-connector-http-poll/commit/e2364180da9819f1523f6927dd6a91a78179f6aa) was based on the stock-UID 1.0.1 test branch 3f4a5f41, not the present owner main. Its T053 Cozify synthetic stock v1.4.10 run [52206918195](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52206918195) succeeded at that historical source, artifact 18014761933; archive SHA256 ce5ac19f6157a4e853cc6c183ae87bc569ed314b88ae22312153791bafb46c27 and acceptance.txt SHA256 267ae8324ba0821e5a6e9b6a3edcdd2cc4657284be4b876966d7faab954a2477. Stale/future/missing values did not overwrite current/history and recovery passed. The exact compact T053 voucher measured 932 bytes.

T039 historical integer-gate branch [52c1cf93](https://github.com/ThingsPanel/thingspanel-connector-http-poll/commit/52c1cf93cfd082ea54ef90cc3cf6dd3ef57e7ac2) succeeded in stock v1.4.10 synthetic grid run [52198974789](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52198974789), artifact 18011192958; archive SHA256 9d47422439bcd69e7af8980630e1e123e713d45654b9ad09571dffbcca59d967 and acceptance.txt SHA256 0317e0d47e883bbae828617e91f125063d5cc37ae2be73bc81c462dc47aa36fe. Historical PV/charge profiles were offline-only; customer-device use and firmware/rights are not validated.

The historical test runner/fixtures remain reproducible from their exact source commits. This normal merge retains PR3 ancestry but deliberately preserves the current owner's active CI, Dockerfile, signed-catalog assumptions, model candidates, and managed-control implementation. The former stock compatibility branch's UID, catalog, simulator and bind/readback runner must not overwrite those active files. The existing manual stock acceptance workflow now offers an opt-in `source_guards=true` test mode, default false. It keeps baseline and managed-control modes unchanged, uses a separate historic vendor simulator, read-only binding/current/history/online/unbind, explicit fixture CIDR, fresh/stale/future/missing/status/recovery and strict integer positive/negative gates, and verifies the exact activated candidate image. This mode rejects combination with public-digest or candidate-backend/managed-control modes. It must actually pass before claiming acceptance of the combined candidate. Synthetic acceptance is not physical hardware or portable template import. Market 1.1.0 and signed default 1.0.1 are distinct unchanged versions. No new device template or market release is produced here.

The open independent PR #1 weighted-mapping candidate is not included; it requires a separate owner reconciliation.
