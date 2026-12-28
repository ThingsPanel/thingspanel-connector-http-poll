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
GUARDS="${TP819_SOURCE_GUARDS_GATE:-0}"
FULL_OWNER="${TP819_OWNER_FULL_REGRESSION:-0}"
PACKAGED="${TP819_PACKAGED_V111:-0}"
[[ "$PACKAGED" == 0 || "$PACKAGED" == 1 ]]
if [[ "$PACKAGED" == 1 ]]; then
  [[ "${TP819_PUBLIC_DIGEST_SMOKE:-0}" == 0 ]]
  [[ "$GUARDS" == 1 && "$FULL_OWNER" == 0 && "${TP819_COMMAND_CONTROL_GATE:-0}" == 0 || "$GUARDS" == 0 && "$FULL_OWNER" == 1 && "${TP819_COMMAND_CONTROL_GATE:-0}" == 1 ]]
fi
[[ "$FULL_OWNER" == 0 || "$FULL_OWNER" == 1 ]]
if [[ "$FULL_OWNER" == 1 ]]; then
  [[ "$GUARDS" == 0 && "${TP819_COMMAND_CONTROL_GATE:-0}" == 1 && "${TP819_PUBLIC_DIGEST_SMOKE:-0}" == 0 ]]
fi
[[ "$GUARDS" == 0 || "$GUARDS" == 1 ]]
if [[ "$GUARDS" == 1 ]]; then
  [[ "${TP819_PUBLIC_DIGEST_SMOKE:-0}" == 0 && "${TP819_COMMAND_CONTROL_GATE:-0}" == 0 ]]
fi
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
if [[ "$PACKAGED" == 1 ]]; then
  note "exact packaged candidate version 1.1.1 source 00de0512b7ab19ca86ff6e1aec228653853c86d9 (test harness $(git rev-parse HEAD)); no rebuild"
fi
if [[ "$GUARDS" == 1 ]]; then
  note 'source guard acceptance T053 + T039, no control/backend override'
  step owner-regression-tests go test -count=1 ./...
fi
if [[ "$FULL_OWNER" == 1 ]]; then
  note "owner full regression: merged CE candidate 4bcf56047e6b23dde80d98cec42243771ad200a0; NOT stock CE control; WLED + AirGradient synthetic only"
fi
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
if [[ "$PACKAGED" == 1 ]]; then
  PACKAGED_PINS="$CI/packaged_v111/pins.json"
  step verify-exact-v111-registry python3 "$CI/packaged_v111/verify_registry.py"
  CHILD=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["amd64"])' "$PACKAGED_PINS")
  INDEX=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["index_digest"])' "$PACKAGED_PINS")
  EXPECTED=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["amd64_config"])' "$PACKAGED_PINS")
  [[ "$CHILD" =~ ^sha256:[0-9a-f]{64}$ && "$INDEX" =~ ^sha256:[0-9a-f]{64}$ && "$EXPECTED" =~ ^sha256:[0-9a-f]{64}$ ]]
  PACKAGED_REF="ghcr.io/thingspanel/thingspanel-connector-http-poll@$CHILD"
  step pull-exact-v111-child docker pull --platform linux/amd64 "$PACKAGED_REF"
  STAGE=packaged-image-config-pin
  IMAGE=$(docker image inspect "$PACKAGED_REF" --format '{{.Id}}')
  [[ "$IMAGE" == "$EXPECTED" ]]
  note "PASS actual immutable v111 index $INDEX child $CHILD config $IMAGE"
elif [[ "${TP819_PUBLIC_DIGEST_SMOKE:-0}" == 1 ]]; then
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
CATALOG_ENTRY="$CI/catalog-entry.json"
if [[ "$PACKAGED" == 1 ]]; then
  CATALOG_ENTRY="$REPO/plugin-catalog-entry.example.json"
fi
python3 - "$CATALOG_ENTRY" "$BASE/private/catalog-entry.json" "$IMAGE" "$GUARDS" "$PACKAGED" "$FULL_OWNER" <<'PY'
import json,sys
p=json.load(open(sys.argv[1])); p['image_id']=sys.argv[3]
if sys.argv[5]=='1':
    assert p['version']=='1.1.1' and p['env_user']['HTTP_POLL_ALLOWED_CIDRS']['required'] is True
    assert 'default' not in p['env_user']['HTTP_POLL_ALLOWED_CIDRS']
    assert 'SERVICE_SYNC_INTERVAL=10s' in p['env']
    assert not any(v.startswith(('HTTP_POLL_ALLOWED_CIDRS=','HTTP_POLL_MANAGED_CONTROL_TEST=','HTTP_POLL_ALLOW_CONTROL_TEST=')) for v in p['env'])
    p['image_platform']='linux/amd64'
    # Lab-only operator catalog installs already-pulled image; delivery archive
    # remains a separate official signing/Pages gate.
    p.pop('delivery',None)
    if sys.argv[6]=='1':
        p['env'].append('HTTP_POLL_MANAGED_CONTROL_TEST=true')
elif sys.argv[4]=='1':
    p['env']=[v for v in p['env'] if not v.startswith('HTTP_POLL_MANAGED_CONTROL_TEST=')]
    assert 'HTTP_POLL_ALLOWED_CIDRS=172.31.219.240/32' in p['env']
json.dump(p,open(sys.argv[2],'w'))
PY
step lab-sign-catalog python3 tools/plugin_catalog.py publish --key "$BASE/private/trust/lab-only-key.pem" --out "$BASE/private/catalog" --version "$TP819_PROJECT" --plugin-file "$BASE/private/catalog-entry.json"
step lab-verify-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/lab-only-root.pem" --catalog "$BASE/private/catalog/plugin-catalog.json"
# Simulator has no exposed port; P001's egress allowlist is this one /32 fixture.
SIM="$CI/simulator.go"
FIXTURE="$CI/fixtures"
if [[ "$FULL_OWNER" == 1 ]]; then
  SIM="$CI/owner_regression/simulator.go"
fi
if [[ "$GUARDS" == 1 ]]; then
  SIM="$CI/source_guards/simulator.go"
  FIXTURE="$BASE/private/fixture"
  mkdir -m 755 "$FIXTURE"
  printf 'baseline\n' > "$FIXTURE/phase"
  cp "$CI/source_guards/T039-baseline.json" "$FIXTURE/T039"
  chmod 444 "$FIXTURE/phase" "$FIXTURE/T039"
fi
step build-simulator env CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$BASE/private/simulator" "$SIM"
# Container runs nonroot, so make only binary and synthetic fixture directory readable. Mount the binary itself, not private root.
chmod 755 "$BASE/private/simulator"
step start-simulator docker run -d --name "$TP819_PROJECT-simulator" --network "${TP819_PROJECT}_thingspanel_network" --ip 172.31.219.240 --user 65534:65534 --read-only --cap-drop ALL --security-opt no-new-privileges --mount "type=bind,source=$BASE/private/simulator,target=/app,readonly" --mount "type=bind,source=$FIXTURE,target=/fixtures,readonly" --entrypoint /app alpine@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
step start-official-agent python3 tools/agent_host.py up --stack-dir "$PWD" --agent-dir "$PWD/.tp-agent" --agent-bin "$BASE/private/tp-agent-linux-amd64" --catalog "$BASE/private/catalog/plugin-catalog.json" --trust-root "$BASE/private/trust/lab-only-root.pem" --agent-image 'registry.cn-hangzhou.aliyuncs.com/thingspanel/thingspanel-go@sha256:eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281' --network "${TP819_PROJECT}_thingspanel_network" --defer-scope-watcher
STAGE=actual-install
# Capture only fixed, non-secret install fields even on a failing activation.
set +e
if [[ "$PACKAGED" == 1 ]]; then
  PYTHONPATH="$CI" python3 "$CI/packaged_v111/install.py" > "$BASE/private/install.log" 2>&1
else
  python3 "$CI/lab_install_p001.py" > "$BASE/private/install.log" 2>&1
fi
install_rc=$?
set -e
python3 "$CI/install_evidence.py" "$BASE/private/install.log" >> "$E"
if [[ "$PACKAGED" == 1 ]]; then
  grep -E '^PASS (catalog exposes required CIDR operator field without default|missing CIDR stays pending_config without starting plugin|invalid CIDR and IPv4/IPv6 /0 rejected by platform form|explicit isolated fixture CIDR accepted via official config API)$' "$BASE/private/install.log" >> "$E" || true
fi
python3 "$CI/activation_evidence.py" >> "$E"
if ((install_rc)); then exit "$install_rc"; fi
note 'PASS official API install state enabled; not merely a health probe'
if [[ "$PACKAGED" == 1 ]]; then
  step exact-v111-runtime-policy python3 "$CI/packaged_v111/verify_policy.py" "$IMAGE" "$FULL_OWNER"
  note "PASS exact activated v111 UID/GID65534:65534, read-only rootfs, explicit CIDR, 10s reconcile, owner mode $FULL_OWNER"
fi
if [[ "${TP819_PUBLIC_DIGEST_SMOKE:-0}" == 1 ]]; then
  step running-exact-public-image python3 "$CI/verify_running_image.py" "$IMAGE"
  note "PASS official Agent activated container uses exact public image config $IMAGE"
fi
if [[ "$FULL_OWNER" == 1 ]]; then
  step running-exact-owner-regression-source-image python3 "$CI/verify_running_image.py" "$IMAGE"
  note "PASS exact activated owner regression candidate image config $IMAGE"
fi
if [[ "$GUARDS" == 1 ]]; then
  step running-exact-source-image python3 "$CI/verify_running_image.py" "$IMAGE"
  STAGE=source-guard-runtime-policy
  python3 - "$IMAGE" <<'PYGUARD' > "$BASE/private/source-guard-runtime-policy.log" 2>&1
import json,os,subprocess,sys
def run(*args):
    return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=30)
ledger=json.loads(run('docker','exec','tp-agent-'+os.environ['TP819_PROJECT'],'cat','/run/agent/state/state.json.activation'))
cid=ledger['instances']['http-poll']['container_id']
x=json.loads(run('docker','inspect','--format','{{json .}}',cid))
assert x['Image']==sys.argv[1] and x['State']['Running']
env=dict(v.split('=',1) for v in x['Config']['Env'])
assert env.get('HTTP_POLL_ALLOWED_CIDRS')=='172.31.219.240/32'
assert env.get('HTTP_POLL_MANAGED_CONTROL_TEST','').lower() not in ('1','true')
PYGUARD
  note "PASS exact activated candidate image config $IMAGE; explicit fixture CIDR; managed control disabled"
  STAGE=actual-tenant-discovery-bind
  note "START $STAGE"
  rc=0
  PYTHONPATH="$CI" python3 "$CI/source_guards/bind.py" > "$BASE/private/bind.log" 2>&1 || rc=$?
  grep -E '^PASS (source-guards registry and voucher form|T0(39|53) bind (voucher within 999 bytes|exact template config|service access|external identity discovery|read-only model fields|model config|actual device))$' "$BASE/private/bind.log" >> "$E" || true
  if ((rc)); then exit "$rc"; fi
  note "PASS $STAGE"
else
  step actual-tenant-discovery-bind python3 "$CI/p001_bind.py"
fi
step refresh-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
STAGE=actual-readback-unbind
set +e
if [[ "$GUARDS" == 1 ]]; then
  PYTHONPATH="$CI" python3 "$CI/source_guards/readback.py" > "$BASE/private/readback.log" 2>&1
else
  python3 "$CI/readback.py" > "$BASE/private/readback.log" 2>&1
fi
readback_rc=$?
set -e
# Accept only the exact, fixed test-gate lines; no raw API payloads or tracebacks.
if [[ "$GUARDS" == 1 ]]; then
  grep -E '^(PASS|FAIL_GATE) (T039|T053) (bound device discovery|exact current values through tenant API|exact history data through tenant API|online through tenant API|unbound device discovery|actual plugin poll (stale|future|missing|status|error|wrong-string|wrong-bool|wrong-fraction|null|recovery)|rejects (stale|future|missing|status|error|wrong-string|wrong-bool|wrong-fraction|null) current timestamp/history unchanged|recovered current values|recovered history data|recovered online state)$' "$BASE/private/readback.log" >> "$E" || true
else
  grep -E '^(PASS|FAIL_GATE) (T001|T007) (bound device discovery|exact current values through tenant API|exact history data through tenant API|online through tenant API|unbound device discovery)$' "$BASE/private/readback.log" >> "$E" || true
fi
if ((readback_rc)); then exit "$readback_rc"; fi
note 'PASS actual-readback-unbind'
if [[ "$GUARDS" == 1 ]]; then
  note 'PASS source guards T039 and T053: exact current/history, rejection, recovery, online, unbind; synthetic only'
else
  note 'PASS both fixture profiles: real tenant discovery and device binding, current & history data, online status, unbind verified'
fi
if [[ "$GUARDS" == 1 ]]; then
  note 'PASS source-guard TELEMETRY acceptance (synthetic); control not exercised'
else
  note 'PASS baseline TELEMETRY acceptance (synthetic); control requires separately passing owner gate'
fi
if [[ "${TP819_COMMAND_CONTROL_GATE:-0}" == 1 ]]; then
  for phase in actual-wled-command-binding actual-wled-command-dispatch; do
    STAGE="$phase"
    case "$phase" in
      actual-wled-command-binding) fixture=managed_control.py ;;
      actual-wled-command-dispatch)
        step refresh-control-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
        STAGE="$phase"; fixture=control_dispatch.py ;;
    esac
    note "START $STAGE"
    rc=0
    python3 "$CI/$fixture" > "$BASE/private/$STAGE.log" 2>&1 || rc=$?
    python3 "$CI/control_evidence.py" "$BASE/private/$STAGE.log" >> "$E"
    if ((rc)); then exit "$rc"; fi
    note "PASS $STAGE"
  done
  note 'PASS actual isolated candidate backend + WLED plugin command and readback gates (synthetic)'
  if [[ "$FULL_OWNER" == 1 ]]; then
    for phase in airgradient-native-binding airgradient-command-dispatch; do
      STAGE="$phase"
      case "$phase" in
        airgradient-native-binding) fixture=airgradient_bind.py ;;
        airgradient-command-dispatch)
          step refresh-airgradient-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
          STAGE="$phase"; fixture=airgradient_dispatch.py ;;
      esac
      note "START $STAGE"
      rc=0
      python3 "$CI/$fixture" > "$BASE/private/$STAGE.log" 2>&1 || rc=$?
      python3 "$CI/control_evidence.py" "$BASE/private/$STAGE.log" >> "$E"
      if ((rc)); then exit "$rc"; fi
      note "PASS $STAGE"
    done
  fi
fi
