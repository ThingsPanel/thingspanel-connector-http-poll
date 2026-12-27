# P003 batterX configuration reuse validation

**Dedicated validation branch only: tp819/p003-batterx-validation. Do not merge
its branch-specific workflow replacement or dispatch publish-image.** Base
P001 production source cb80cab0f874824e4af2f2d309614c023914072f is unchanged.
The workflow_dispatch path matches the existing workflow in default branch so
GitHub can run the alternate branch without updating P001 main. It is not a
separate plugin and does not generate or publish a release version.

Official v1.4.10 exact immutable native installer pin and image indexes,
original signed amd64 Agent, isolated Linux x86_64 GitHub-hosted runner.
Normal P001 local image signed only with per-run lab catalog key and no
registry push. Fixture has no host port and accepts exactly
GET /api.php?get=currentstate; all other methods, query strings, paths or
authorization rejected. No contact to actual batterX IP/device/network/cloud.
P001 vendor GET-only is not itself an assurance against a mutating vendor
query; actual deployment MUST route through a static owner-authorized
read-only query allowlist. No control support.

Two synthetic virtual access points exercise alternate model configurations
(local-PV only, external+local total); actual platform P001 installed enabled
and healthy, raw discovery protocol_config.device_number matches external
identifier, independent real tenant model/config/binding. Current exact
values (negative grid power, positive charging, negative discharging, true
zeros, external summed total, raw timezone-less logtime string), changing
historical values (epoch seconds API), native online state, delete exact
fixture IDs and rediscover unbound. Every gate must succeed to report actual
platform synthetic acceptance. This does not test real hardware, date/time
interpretation, actual gateway policy, market listing or release.

Fixture configs same as Connector Kit P003 owned artifact:
artifacts/tp819-v2/batch02/reuse/P003-batterx/P003-batterx.json.
