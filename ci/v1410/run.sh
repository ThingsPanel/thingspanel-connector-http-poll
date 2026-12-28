#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
# Do not run on a workstation. This job uses a disposable GitHub-hosted runner.
[[ "${GITHUB_ACTIONS:-}" == true && "${RUNNER_OS:-}" == Linux && "${RUNNER_ARCH:-}" == X64 ]]
[[ "$(id -u)" == 0 ]]
[[ "$TP819_PROJECT" =~ ^tp819-ci-[0-9]+-[0-9]+$ ]]
[[ "$TP819_LAB_DIR" == "$RUNNER_TEMP/$TP819_PROJECT/stack" && "$TP819_EVIDENCE" == "$RUNNER_TEMP/$TP819_PROJECT/evidence" ]]
REPO=$(pwd -P)
CI="$REPO/ci/v1410"
BASE=$(dirname "$TP819_LAB_DIR")
mkdir -m 700 -p "$TP819_LAB_DIR" "$TP819_EVIDENCE" "$BASE/private"
# Only fixed stage statements and validated identifiers reach the uploaded artifact.
E="$TP819_EVIDENCE/acceptance.txt"
: > "$E"
STAGE=initialization
note(){ printf '%s\n' "$*" | tee -a "$E"; }
step(){ STAGE="$1"; shift; note "START $STAGE"; "$@" > "$BASE/private/$STAGE.log" 2>&1; note "PASS $STAGE"; }
finish(){
  rc=$?; set +e
  if ((rc)); then note "FAIL $STAGE exit=$rc (private logs withheld; no later acceptance gates claimed)"; fi
  if [[ -f "$TP819_LAB_DIR/docker-compose.yml" && -f "$TP819_LAB_DIR/.env" ]]; then
    if [[ "$STAGE" == start-official-stack ]]; then
      (cd "$TP819_LAB_DIR" && python3 - <<'PYDIAG'
import subprocess,re
# Classify only fixed error categories. Do not echo log lines or payloads.
for service in ('broker-owner','notification-core','notification-smtp','notification-gateway','encore-api','backend','mosquitto','thingsvis-studio'):
 p=subprocess.run(['docker','compose','logs','--no-color','--tail','100',service],stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,text=True,timeout=12)
 for category,pattern in [('file-permission-denied',r'permission denied|operation not permitted'),('file-missing',r'no such file or directory'),('db-auth-failure',r'password authentication failed'),('connection-refused',r'connection refused'),('tls-error',r'x509:|tls:')]:
  if re.search(pattern,p.stdout,re.I): print(f'DIAG {service} {category}')
PYDIAG
      ) 2>/dev/null >> "$E" || true
    fi
    (cd "$TP819_LAB_DIR" && docker compose ps --format '{{.Service}} {{.State}} {{.Health}}') 2>/dev/null >> "$E"
  fi
  # Runner is ephemeral; stopping only this uniquely named disposable stack.
  docker rm -f "$TP819_PROJECT-simulator" > /dev/null 2>&1 || true
  docker rm -f "tp-agent-$TP819_PROJECT" > /dev/null 2>&1 || true
  if [[ -f "$TP819_LAB_DIR/docker-compose.yml" && -f "$TP819_LAB_DIR/.env" ]]; then
    (cd "$TP819_LAB_DIR" && docker compose down --volumes --remove-orphans) > /dev/null 2>&1 || true
  fi
  rm -rf -- "$BASE/private" "$TP819_LAB_DIR"
  exit "$rc"
}
trap finish EXIT
note "P001 real platform acceptance: Linux x86_64 GitHub-hosted Docker Engine, no registry/market publication, synthetic fixtures only"
# A separate manual workflow fixes the published image to a previously verified
# public index. Default source acceptance remains unchanged.
case "${TP819_PUBLIC_DIGEST_SMOKE:-0}" in
  0) note "source $(git rev-parse HEAD)" ;;
  1) note "harness source $(git rev-parse HEAD)"; note "image mode: exact public P001 v1.0.0 digest, published source cb80cab0f874824e4af2f2d309614c023914072f" ;;
  *) exit 2 ;;
esac
note "installer v1.4.10 commit a2c8b50b8caea78b704056494ee2a0445151c03b (frontend 1.4.10; backend/encore/broker 1.4.9)"
# codeload gzip bytes can differ across regions; verify the actual immutable Git
# object and release tag, then archive just the verified tree.
STAGE=release-source
git init -q "$BASE/private/installer-source"
git -C "$BASE/private/installer-source" remote add origin https://github.com/ThingsPanel/thingspanel-installer.git
step fetch-official-release git -C "$BASE/private/installer-source" fetch --depth=1 origin refs/tags/v1.4.10
STAGE=release-commit
actual=$(git -C "$BASE/private/installer-source" rev-parse 'FETCH_HEAD^{commit}')
[[ "$actual" == 'a2c8b50b8caea78b704056494ee2a0445151c03b' ]]
git -C "$BASE/private/installer-source" archive --format=tar "$actual" | tar -xf - -C "$TP819_LAB_DIR"
note "PASS pinned release tag/commit $actual"
cd "$TP819_LAB_DIR"
step prepare-isolated-stack python3 "$CI/prepare_stack.py" "$PWD"
step native-prepare python3 config/native/prepare.py
# Rendered Compose includes credentials, never write it into evidence.
STAGE=compose-isolation
python3 - <<'PY' > "$BASE/private/compose-isolation.log" 2>&1
import json,subprocess
x=json.loads(subprocess.check_output(['docker','compose','config','--format','json']))
assert not x['services']['postgres'].get('ports') and not x['services']['redis'].get('ports')
for service in x['services'].values():
 for p in service.get('ports',[]): assert p.get('host_ip')=='127.0.0.1'
assert x['networks']['thingspanel_network']['ipam']['config'][0]['subnet']=='172.31.219.0/24'
PY
note 'PASS Compose isolation (loopback only; private DB/Redis/network)'
STAGE=native-private-file-ownership
python3 - <<'PYOWN' > "$BASE/private/native-private-file-ownership.log" 2>&1
import pathlib, stat
root=pathlib.Path('config/native')
b=root/'broker'
s=b.stat()
assert s.st_uid==0 and s.st_gid==1883 and stat.S_IMODE(s.st_mode)==0o750
for name in ('owner.pem','plugin-token','services.json','owner-tokens.json'):
 s=(b/name).stat()
 assert (s.st_uid,s.st_gid,stat.S_IMODE(s.st_mode))==(1883,1883,0o440), name
for p in [*root.glob('notification-*.pem'),root/'internal.key']:
 s=p.stat()
 assert s.st_uid==0 and stat.S_IMODE(s.st_mode)==0o600,p.name
PYOWN
note 'PASS native Linux private file ownership (broker 1883:1883; root-only notification identities)' 
step pull-official-images docker compose pull
if [[ "${TP819_COMMAND_CONTROL_GATE:-0}" == 1 ]]; then
  STAGE=candidate-backend-image
  [[ "${TP819_CANDIDATE_BACKEND_IMAGE:-}" == "$TP819_PROJECT-backend:owner" ]]
  docker image inspect "$TP819_CANDIDATE_BACKEND_IMAGE" >/dev/null
  # Replace the backend service only; all other services use the pinned official images.
  python3 - "$TP819_CANDIDATE_BACKEND_IMAGE" <<'PYCAND'
import pathlib,sys
p=pathlib.Path('docker-compose.yml'); s=p.read_text()
old='  backend:\n    image: ${TP_BACKEND_IMAGE:-registry.cn-hangzhou.aliyuncs.com/thingspanel/thingspanel-go@sha256:eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281}'
assert s.count(old)==1
p.write_text(s.replace(old,'  backend:\n    image: '+sys.argv[1],1))
PYCAND
  note 'PASS candidate backend image selected (not a stock CE control test)'
fi
step native-bootstrap python3 config/native/prepare.py --bootstrap
if [[ "${TP819_COMMAND_CONTROL_GATE:-0}" == 1 ]]; then
  STAGE=owner-schema
  docker compose exec -T postgres psql -U postgres -d ThingsPanel -Atqc "SELECT to_regclass('public.broker_plugin_command_executions') IS NOT NULL" | grep -qx t
  note 'PASS candidate owner schema installed by official bootstrap'
fi
step start-official-stack docker compose up -d --pull never --wait --wait-timeout 360
step verify-official-platform python3 config/native/prepare.py --verify
STAGE=platform-version
TP819_COMMAND_CONTROL_GATE="${TP819_COMMAND_CONTROL_GATE:-0}" python3 - <<'PY' > "$BASE/private/platform-version.log" 2>&1
import json,urllib.request,os
p='http://127.0.0.1:58140'
op=urllib.request.build_opener(urllib.request.ProxyHandler({}))
with op.open(p+'/api/v1/sys_version',timeout=15) as r: v=json.load(r)
assert v.get('data',v).get('version')==('v1.4.9-owner' if os.environ['TP819_COMMAND_CONTROL_GATE']=='1' else 'v1.4.9')
with op.open(p+'/automation-core/v1/health',timeout=15) as r: h=json.load(r)
assert h['status']=='ok' and h['database']=='ok'
PY
note 'PASS actual platform Web/native APIs, scheduler, notification authentication, exact expected backend API version'
# Validate the exact official AMD64 Agent binary against the signed release catalog, not a patched candidate.
mkdir -m 700 "$BASE/private/trust" "$BASE/private/catalog"
STAGE=official-agent-verification
python3 - <<'PY' > "$BASE/private/trust-material.log" 2>&1
import pathlib,sys
sys.path.insert(0,str(pathlib.Path('config/native').resolve()))
import update
p=pathlib.Path('../private/trust/official.pem').resolve(); p.write_bytes(update.PLUGIN_TRUST_PEM)
PY
OFFICIAL_CATALOG="$PWD/plugins/connectors/catalog-linux-amd64.json"
step official-signed-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/official.pem" --catalog "$OFFICIAL_CATALOG"
STAGE=official-catalog-pin
python3 - "$OFFICIAL_CATALOG" <<'PY' > "$BASE/private/catalog-pin.log" 2>&1
import json,sys
c=json.load(open(sys.argv[1])); assert c['release_tag']=='plugin-connectors-v1.0.2' and c['target_platform']=='linux/amd64'
assert c['agent_sha256']=='baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656'
PY
step official-agent-download curl --proto '=https' --tlsv1.2 -fLsS --retry 3 --max-time 180 'https://github.com/ThingsPanel/thingspanel-installer/releases/download/plugin-connectors-v1.0.2/tp-agent-linux-amd64' -o "$BASE/private/tp-agent-linux-amd64"
STAGE=official-agent-checksum
printf '%s  %s\n' 'baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656' "$BASE/private/tp-agent-linux-amd64" | sha256sum -c --status
chmod 700 "$BASE/private/tp-agent-linux-amd64"
note 'PASS official unmodified linux/amd64 Agent SHA256 baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656 (release plugin-connectors-v1.0.2; architecture-specific binary, no embedded VCS revision)'
# No registry login, push, publication, or marketplace calls. In the
# dedicated smoke job use a content-addressed public image, never rebuild it.
if [[ "${TP819_PUBLIC_DIGEST_SMOKE:-0}" == 1 ]]; then
  PUBLIC_REF='ghcr.io/thingspanel/thingspanel-connector-http-poll@sha256:266edf92fdd7b0104afc40176ef2ff5b7d3c683fee127dd9fbe21eba9aae77ed'
  PUBLIC_AMD64_CONFIG='sha256:8d39861c6c558ccc4b2f45a308a5ebff877abedb209693a746953ef8e9127cf8'
  step verify-anonymous-public-manifests python3 "$CI/verify_public_manifest.py"
  step pull-exact-public-image docker pull --platform linux/amd64 "$PUBLIC_REF"
  STAGE=public-image-config-pin
  IMAGE=$(docker image inspect "$PUBLIC_REF" --format '{{.Id}}')
  [[ "$IMAGE" == "$PUBLIC_AMD64_CONFIG" ]]
  note "PASS exact public index $PUBLIC_REF"
  note 'PASS public linux/amd64 child manifest sha256:bf95223a2ff306dff2bdc051372cda624a3bc8a23c877b182f3f015238a1347c'
  note "PASS public linux/amd64 image config ID $IMAGE"
else
  step build-local-image docker build --platform linux/amd64 -t "$TP819_PROJECT-p001:local" "$REPO"
  IMAGE=$(docker image inspect "$TP819_PROJECT-p001:local" --format '{{.Id}}')
fi
STAGE=image-policy
[[ "$IMAGE" =~ ^sha256:[0-9a-f]{64}$ ]]
python3 - "$IMAGE" <<'PY' > "$BASE/private/image-policy.log" 2>&1
import json,subprocess,sys
x=json.loads(subprocess.check_output(['docker','image','inspect',sys.argv[1]]))[0]; assert x['Os']=='linux' and x['Architecture']=='amd64'
c=x['Config']; assert not c.get('Labels') and not c.get('Volumes') and not c.get('OnBuild')
PY
note "PASS image $IMAGE linux/amd64; no labels/volumes/onbuild"
# Signed operator catalog with a unique key for this disposable runner only.
step lab-signing-key openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$BASE/private/trust/lab-only-key.pem"
step lab-public-root openssl pkey -in "$BASE/private/trust/lab-only-key.pem" -pubout -out "$BASE/private/trust/lab-only-root.pem"
python3 - "$CI/catalog-entry.json" "$BASE/private/catalog-entry.json" "$IMAGE" <<'PY'
import json,sys
p=json.load(open(sys.argv[1])); p['image_id']=sys.argv[3]; json.dump(p,open(sys.argv[2],'w'))
PY
step lab-sign-catalog python3 tools/plugin_catalog.py publish --key "$BASE/private/trust/lab-only-key.pem" --out "$BASE/private/catalog" --version "$TP819_PROJECT" --plugin-file "$BASE/private/catalog-entry.json"
step lab-verify-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/lab-only-root.pem" --catalog "$BASE/private/catalog/plugin-catalog.json"
# Simulator has no exposed port; P001's egress allowlist is this one /32 fixture.
step build-simulator env CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$BASE/private/simulator" "$CI/simulator.go"
# Container runs nonroot, so make only binary and synthetic fixture directory readable. Mount the binary itself, not private root.
chmod 755 "$BASE/private/simulator"
step start-simulator docker run -d --name "$TP819_PROJECT-simulator" --network "${TP819_PROJECT}_thingspanel_network" --ip 172.31.219.240 --user 65534:65534 --read-only --cap-drop ALL --security-opt no-new-privileges --mount "type=bind,source=$BASE/private/simulator,target=/app,readonly" --mount "type=bind,source=$CI/fixtures,target=/fixtures,readonly" --entrypoint /app alpine@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
step start-official-agent python3 tools/agent_host.py up --stack-dir "$PWD" --agent-dir "$PWD/.tp-agent" --agent-bin "$BASE/private/tp-agent-linux-amd64" --catalog "$BASE/private/catalog/plugin-catalog.json" --trust-root "$BASE/private/trust/lab-only-root.pem" --agent-image 'registry.cn-hangzhou.aliyuncs.com/thingspanel/thingspanel-go@sha256:eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281' --network "${TP819_PROJECT}_thingspanel_network" --defer-scope-watcher
STAGE=actual-install
# Capture only fixed, non-secret install fields even on a failing activation.
set +e
python3 "$CI/lab_install_p001.py" > "$BASE/private/install.log" 2>&1
install_rc=$?
set -e
python3 "$CI/install_evidence.py" "$BASE/private/install.log" >> "$E"
python3 "$CI/activation_evidence.py" >> "$E"
if ((install_rc)); then exit "$install_rc"; fi
note 'PASS official API install state enabled; not merely a health probe'
if [[ "${TP819_PUBLIC_DIGEST_SMOKE:-0}" == 1 ]]; then
  step running-exact-public-image python3 "$CI/verify_running_image.py" "$IMAGE"
  note "PASS official Agent activated container uses exact public image config $IMAGE"
fi
step actual-tenant-discovery-bind python3 "$CI/p001_bind.py"
step refresh-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
STAGE=actual-readback-unbind
set +e
python3 "$CI/readback.py" > "$BASE/private/readback.log" 2>&1
readback_rc=$?
set -e
# Accept only the exact, fixed test-gate lines; no raw API payloads or tracebacks.
grep -E '^(PASS|FAIL_GATE) (T001|T007) (bound device discovery|exact current values through tenant API|exact history data through tenant API|online through tenant API|unbound device discovery)$' "$BASE/private/readback.log" >> "$E" || true
if ((readback_rc)); then exit "$readback_rc"; fi
note 'PASS actual-readback-unbind'
note 'PASS both fixture profiles: real tenant discovery and device binding, current & history data, online status, unbind verified'
note 'PASS baseline TELEMETRY acceptance (synthetic); control requires separately passing owner gate'
if [[ "${TP819_COMMAND_CONTROL_GATE:-0}" == 1 ]]; then
 STAGE=actual-wled-command-binding
 set +e
 python3 "$CI/managed_control.py" > "$BASE/private/$STAGE.log" 2>&1
 rc=$?
 set -e
 grep -E '^(CHECK (login|plugin-info|config-built|service-access|discovery|model-created|model-published|snapshot|config-created|config-read|config-bound|device-bound)|PASS actual native model published and WLED synthetic service binding)
 step refresh-control-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
 STAGE=actual-wled-command-dispatch
 set +e
 python3 "$CI/control_dispatch.py" > "$BASE/private/$STAGE.log" 2>&1
 rc=$?
 set -e
 grep -E '^(PASS (broker owner-routed exact command, synthetic WLED POST and readback, actual platform success ACK|durable API duplicate command ID and no extra fixture write|real CE WLED brightness command and fixture state changed)|RuntimeError: isolated (command|brightness command) (failed: (failed|device_reported_failure|expired|cancelled)|receipt timed out))
 note 'PASS actual isolated candidate backend + WLED plugin command and readback gates (synthetic)'
fi
 "$BASE/private/$STAGE.log" >> "$E" || true
 # lab_api emits only fixed HTTP method/path, numeric HTTP status and application code.
 grep -E '^RuntimeError: (GET|POST|PUT) /api/v[12]/[a-zA-Z0-9_/-]+: (HTTP [0-9]{3}, code (None|[0-9]+)|returned code [0-9]+)
 step refresh-control-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
 step actual-wled-command-dispatch python3 "$CI/control_dispatch.py"
 note 'PASS actual isolated candidate backend + WLED plugin command and readback gates (synthetic)'
fi
 "$BASE/private/$STAGE.log" | sed -E 's@[0-9a-f]{8}-[0-9a-f-]{27,36}@<id>@g' >> "$E" || true
 if ((rc)); then exit "$rc"; fi
 note "PASS $STAGE"
 step refresh-control-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
 step actual-wled-command-dispatch python3 "$CI/control_dispatch.py"
 note 'PASS actual isolated candidate backend + WLED plugin command and readback gates (synthetic)'
fi
 "$BASE/private/$STAGE.log" >> "$E" || true
 if ((rc)); then exit "$rc"; fi
 note "PASS $STAGE"
 note 'PASS actual isolated candidate backend + WLED plugin command and readback gates (synthetic)'
fi
 "$BASE/private/$STAGE.log" >> "$E" || true
 # lab_api emits only fixed HTTP method/path, numeric HTTP status and application code.
 grep -E '^RuntimeError: (GET|POST|PUT) /api/v[12]/[a-zA-Z0-9_/-]+: (HTTP [0-9]{3}, code (None|[0-9]+)|returned code [0-9]+)
 step refresh-control-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
 step actual-wled-command-dispatch python3 "$CI/control_dispatch.py"
 note 'PASS actual isolated candidate backend + WLED plugin command and readback gates (synthetic)'
fi
 "$BASE/private/$STAGE.log" | sed -E 's@[0-9a-f]{8}-[0-9a-f-]{27,36}@<id>@g' >> "$E" || true
 if ((rc)); then exit "$rc"; fi
 note "PASS $STAGE"
 step refresh-control-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
 step actual-wled-command-dispatch python3 "$CI/control_dispatch.py"
 note 'PASS actual isolated candidate backend + WLED plugin command and readback gates (synthetic)'
fi
