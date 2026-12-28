# SmartThings read-only status template, not independent connector
W04 candidate reuses ThingsPanel HTTP-poll 1.0.0. The official API offers fixed per-device GET /v1/devices/{deviceId}/status with tenant-authorized bearer scope for that specific device. References:
- https://developer.smartthings.com/docs/service-integrations/query-and-list-devices
- https://developer.smartthings.com/docs/getting-started/authorization-and-permissions
- https://developer.smartthings.com/docs/service-integrations/token-management

Import the poll_config JSON; replace both all-zero UUID values with your authorized device ID. In existing HTTP-poll tenant configuration choose auth_type=bearer and enter auth_token separately as a protected field. No usable token is part of the template. Restrict egress to SmartThings API and standard TLS, and ensure authorized destination CIDR configuration is effective. A production service integration must manage OAuth consent and refresh tokens atomically and securely; PATs created under current policy expire in 24h. This template neither obtains nor refreshes tokens, does not discover devices automatically, and handles single 'main' component snapshots only. No commands or security-device state. Actual upstream access/API availability and ThingsPanel platform install remain untested.

Fields are reported in vendor units; temperature/power unit emitted separately if present, do not assume Celsius or watts when unit absent. observed_at is retrieval time because capability attributes may have different source timestamps. Missing optional fields omitted; no valid fields means failure in current HTTP-poll. This template must be adapted to actual authorized device capability list. No real device/cloud requests in synthetic test.
