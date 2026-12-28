# AirGradient profile for existing HTTP poll connector
No duplicate repository. Existing thingspanel-connector-http-poll supports GET JSON with explicit static_device_id, JSON pointer mapping, TLS/allowlist and platform binding.
Reference: AirGradient local API [Gladys reference](https://github.com/guim31/gladys-airgradient); vendor [local API](https://www.airgradient.com/documentation/local-api/).
Model assumption: monitor supporting legacy GET /measures/current JSON. Monitor owner supplies exact endpoint and stable serial; no autodiscovery or calibration. Use specific device firmware schema to select corrected values where present.
Candidate mapping:
No fresh template installation or hardware test. Validate exact firmware and actual field schema before publication; no new image needed.

No direct mDNS required. Existing HTTP-poll schema accepts all fields mapped here, but firmware-specific casing needs verified vendor samples. No independent plugin/image or resource-center claim.
