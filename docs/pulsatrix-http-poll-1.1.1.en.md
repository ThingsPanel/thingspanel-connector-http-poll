# Pulsatrix three-phase monitoring with HTTP Poll 1.1.1

[简体中文](pulsatrix-http-poll-1.1.1.md)

Reuse the free HTTP Poll connector (P001) for owner-authorized Pulsatrix charging measurements and transaction status. No new connector or template is required.

## Connection and authentication

Install HTTP Poll 1.1.1 following the [installation guide](marketplace-1.1.1.md). The owner administrator must enable the official [REST/WS API](https://docs.pulsatrix.com/docs/rest-ws-api) and authorize authentication. Use an authorized HTTPS endpoint with a valid trusted certificate; if the device offers only HTTP, the owner must provide a legitimate protected HTTPS gateway. Never bypass certificate verification or expose plaintext credentials publicly. Set the required `HTTP_POLL_ALLOWED_CIDRS` to the smallest approved destination range, not a wildcard. Use two independent devices and access vouchers in the appropriate tenant with distinct stable device IDs. Only allow the two literal GET paths below, without query or body. Do not enable control, configuration or limits routes.

On stock CE 1.4.10 (backend 1.4.9), ordinary access vouchers and password widgets are not a secret store. The Basic/Bearer instructions below are for synthetic credentials in an isolated fixture only. Do not put real Pulsatrix administrator passwords or API tokens in a voucher or `poll_config`. An authenticated site needs a separately verified owner-operated credential path that keeps upstream secrets outside the voucher. For example, an isolated, dedicated gateway may present only the two exact authorized GET routes to the connector, with one fixed upstream, no queries, bodies, writes, redirects or other routes, normal certificate validation and tenant/egress isolation. Select `auth_type=none` only if the owner explicitly authorizes such an isolated endpoint without connector-side authentication; never disable the device's own authentication or expose it publicly. If this boundary cannot be verified, do not configure real authenticated access.

Paste the following compact single-line JSON into each ordinary `poll_config` text field. The example hostname and asset identities are placeholders, not deployable addresses.

### Charging

```json
{"endpoint":"https://operator-approved.example.invalid/api/v1/charging","interval_seconds":10,"static_device_id":"OWNER-REPLACE-P081-CHARGING","fields":[{"key":"power","path":"/lastActivePower","unit":"W"},{"key":"energy","path":"/energyImported","unit":"kWh"},{"key":"frequency","path":"/frequency","unit":"Hz"},{"key":"voltage_l1","path":"/voltage/0","unit":"V"},{"key":"current_l1","path":"/amperage/0","unit":"A"},{"key":"voltage_l2","path":"/voltage/1","unit":"V"},{"key":"current_l2","path":"/amperage/1","unit":"A"},{"key":"voltage_l3","path":"/voltage/2","unit":"V"},{"key":"current_l3","path":"/amperage/2","unit":"A"}],"auth":{"type":"none"}}
```

For the isolated synthetic fixture only, select `auth_type=basic` and enter a dummy username and password; leave other authentication fields empty. Follow the credential boundary above for a real site. Nine measurements are total active power (W), imported energy (kWh), frequency (Hz), and L1/L2/L3 voltage (V) and current (A). See the official [Charging API](https://docs.pulsatrix.com/docs/controller/rest-ws-api/v1-charging). A missing required phase value invalidates the sample; valid zeros remain zeros.

### Transaction

```json
{"endpoint":"https://operator-approved.example.invalid/api/v1/transaction","interval_seconds":10,"static_device_id":"OWNER-REPLACE-P081-TRANSACTION","fields":[{"key":"state","path":"/state"},{"key":"vehicle_status","path":"/vehicleStatus"},{"key":"controller_status","path":"/chargeControllerStatus"}],"auth":{"type":"none"}}
```

For the isolated synthetic fixture only, select `auth_type=bearer` and provide a dummy token; leave other authentication fields empty. Follow the credential boundary above for a real site. Preserve the three manufacturer status strings; do not infer charging control or billing status. See the official [Transaction API](https://docs.pulsatrix.com/docs/controller/rest-ws-api/v1-transaction).

## Full-form size and security

The ordinary serialized form has a 999 length limit. With the example hostname and IDs, including all six form fields, a 9-character Basic username and 64-character ASCII password give 965 bytes for Charging. A 128-character ASCII Bearer token gives 610 bytes for Transaction. Using that token for Charging instead would give 1021 bytes and is outside the verified combination. Recheck both character and UTF-8 byte counts with authorized addresses/IDs and synthetic credentials where applicable. In real deployment enter only non-secret configuration in the ordinary voucher. Use authorized shorter hostnames/IDs if needed; never truncate credentials or drop required points. Do not copy secrets or complete vouchers to logs, tickets, public templates or documentation.

## Acceptance scope

Ten seconds is the synthetic sampling interval, not a manufacturer rate guarantee. The endpoints are independent. One endpoint's invalid sample or HTTP error does not update its telemetry while the other can continue; both recover independently. Without a source timestamp the connector cannot guarantee source freshness, lossless events or atomic cross-endpoint readings.

[CI 52864721898](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52864721898) passed isolated ThingsPanel 1.4.10 (backend 1.4.9) synthetic acceptance using the exact published 1.1.1 app binary, with a disposable fixture CA overlay and locally signed test catalog. Both actual tenant bindings, current values, history, online status, short phase array and HTTP 401 isolation, zero-value recovery, unbind and normal disable passed. This does not establish native trust of the fixture CA in the original signed release image, secure storage of real credentials in ordinary vouchers, real Pulsatrix hardware/firmware acceptance or paid control. Site owners must verify their actual endpoint, identity, certificate and authorization before use.
