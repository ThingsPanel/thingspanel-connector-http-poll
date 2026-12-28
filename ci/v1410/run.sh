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
  1) note "harness source $(git rev-parse HEAD)"; note "image mode: exact public P001 1.1.0-rc.1 digest, published source 469240f7e83ebd493c1e26fa5d060961c802355d" ;;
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
  PUBLIC_REF='ghcr.io/thingspanel/thingspanel-connector-http-poll@sha256:759e77b76af9941b904c61cc953ec90aa2fbbf22f3e2404727827888d50504fd'
  PUBLIC_AMD64_CONFIG='sha256:c6526031d532662641febb80f669357f66766830579af6fd7b32b35dd5e64391'
  step verify-anonymous-public-manifests python3 "$CI/verify_public_manifest.py"
  step pull-exact-public-image docker pull --platform linux/amd64 "$PUBLIC_REF"
  STAGE=public-image-config-pin
  IMAGE=$(docker image inspect "$PUBLIC_REF" --format '{{.Id}}')
  [[ "$IMAGE" == "$PUBLIC_AMD64_CONFIG" ]]
  note "PASS exact public index $PUBLIC_REF"
  note 'PASS public linux/amd64 child manifest sha256:bc2670dfef072bda2681d0f6204ea559091b74d338f5a41807fb6e5b9291cf6e'
  note "PASS public linux/amd64 image config ID $IMAGE"
  if [[ "${TP819_UPGRADE_GATE:-0}" == 1 ]]; then
    NEW_IMAGE="$IMAGE"
    OLD_REF='ghcr.io/thingspanel/thingspanel-connector-http-poll@sha256:19a12d71a2304f053565dca6bb71601098677d6561a16878e0b1705693279c7b'
    step pull-old-public-image docker pull --platform linux/amd64 "$OLD_REF"
    IMAGE=$(docker image inspect "$OLD_REF" --format '{{.Id}}')
    [[ "$IMAGE" == 'sha256:dffd4eaac1ee47b0268441d29ffd5a9dc06c5c2f48b1198c03fb18f57ae74463' ]]
    note "PASS prior public 1.0.1 image config $IMAGE"
  fi
else
  step build-local-image docker build --platform linux/amd64 -t "$TP819_PROJECT-p001:local" "$REPO"
  IMAGE=$(docker image inspect "$TP819_PROJECT-p001:local" --format '{{.Id}}')
fi
if [[ "${TP819_SMARTTHINGS_GATE:-0}" == 1 ]]; then
  [[ "${TP819_COMMAND_CONTROL_GATE:-0}" == 1 && "${TP819_PUBLIC_DIGEST_SMOKE:-0}" == 1 && "${TP819_UPGRADE_GATE:-0}" != 1 ]]
  STAGE=lab-only-test-ca
  mkdir -m 700 "$BASE/private/st-tls" "$BASE/private/st-image"
  openssl req -x509 -newkey rsa:2048 -nodes -sha256 -days 1 -subj '/CN=Disposable synthetic test root' -keyout "$BASE/private/st-tls/root.key" -out "$BASE/private/st-tls/root.crt"
  openssl req -newkey rsa:2048 -nodes -sha256 -subj '/CN=api.smartthings.com' -keyout "$BASE/private/st-tls/fixture.key" -out "$BASE/private/st-tls/fixture.csr"
  printf '%s\n' 'subjectAltName=DNS:api.smartthings.com' 'extendedKeyUsage=serverAuth' > "$BASE/private/st-tls/fixture.ext"
  openssl x509 -req -in "$BASE/private/st-tls/fixture.csr" -CA "$BASE/private/st-tls/root.crt" -CAkey "$BASE/private/st-tls/root.key" -CAcreateserial -days 1 -sha256 -extfile "$BASE/private/st-tls/fixture.ext" -out "$BASE/private/st-tls/fixture.crt"
  chmod 644 "$BASE/private/st-tls/fixture.crt";chown 65534:65534 "$BASE/private/st-tls/fixture.key";chmod 400 "$BASE/private/st-tls/fixture.key"
  cp "$BASE/private/st-tls/root.crt" "$BASE/private/st-image/lab-root.crt"
  # Disposable test derivative: only append one lab trust anchor, preserve
  # app binary and every network/authorization guard; never push or publish.
  cat > "$BASE/private/st-image/Dockerfile" <<'DOCKERLAB'
FROM ghcr.io/thingspanel/thingspanel-connector-http-poll@sha256:759e77b76af9941b904c61cc953ec90aa2fbbf22f3e2404727827888d50504fd
USER 0
COPY lab-root.crt /usr/local/share/ca-certificates/lab-root.crt
RUN update-ca-certificates
USER 10001
DOCKERLAB
  step build-lab-ca-only-image docker build --pull=false --network=none --platform linux/amd64 -t "$TP819_PROJECT-p001:lab-ca-only" "$BASE/private/st-image"
  IMAGE=$(docker image inspect "$TP819_PROJECT-p001:lab-ca-only" --format '{{.Id}}')
  STAGE=unchanged-application
  [[ "$(docker run --rm --network none --entrypoint /usr/bin/sha256sum "$PUBLIC_REF" /app)" == "$(docker run --rm --network none --entrypoint /usr/bin/sha256sum "$IMAGE" /app)" ]]
  note 'PASS disposable TLS trust derivative, application bytes identical; NOT exact public image runtime'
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
p=json.load(open(sys.argv[1])); p['image_id']=sys.argv[3]
# For the separate stock CE compatibility test, install the public image at
# marketplace version 1.1.0 with the default control setting OFF.
import os
if os.environ.get('TP819_STOCK_COMPAT_GATE')=='1':
    assert os.environ.get('TP819_COMMAND_CONTROL_GATE','0')=='0'
    p['env']=[v for v in p['env'] if not v.startswith('HTTP_POLL_MANAGED_CONTROL_TEST=')]
    p['version']='1.0.1' if os.environ.get('TP819_UPGRADE_GATE')=='1' else '1.1.0'
json.dump(p,open(sys.argv[2],'w'))
PY
step lab-sign-catalog python3 tools/plugin_catalog.py publish --key "$BASE/private/trust/lab-only-key.pem" --out "$BASE/private/catalog" --version "$TP819_PROJECT" --plugin-file "$BASE/private/catalog-entry.json"
step lab-verify-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/lab-only-root.pem" --catalog "$BASE/private/catalog/plugin-catalog.json"
# Simulator has no exposed port; P001's egress allowlist is this one /32 fixture.
step build-simulator env CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$BASE/private/simulator" "$CI/simulator.go"
# Container runs nonroot, so make only binary and synthetic fixture directory readable. Mount the binary itself, not private root.
chmod 755 "$BASE/private/simulator"
SIM_EXTRA=()
if [[ "${TP819_SMARTTHINGS_GATE:-0}" == 1 ]]; then
  # Docker-internal DNS resolves only this canonical hostname to the isolated
  # synthetic fixture. The production connector's /32 denies real WAN IPs.
  SIM_EXTRA=(--network-alias api.smartthings.com --env SMARTTHINGS_SYNTHETIC_TLS=1
    --mount "type=bind,source=$BASE/private/st-tls/fixture.crt,target=/tls/fixture.crt,readonly"
    --mount "type=bind,source=$BASE/private/st-tls/fixture.key,target=/tls/fixture.key,readonly")
fi
step start-simulator docker run -d "${SIM_EXTRA[@]}" --name "$TP819_PROJECT-simulator" --network "${TP819_PROJECT}_thingspanel_network" --ip 172.31.219.240 --user 65534:65534 --read-only --cap-drop ALL --security-opt no-new-privileges --sysctl net.ipv4.ip_unprivileged_port_start=0 --mount "type=bind,source=$BASE/private/simulator,target=/app,readonly" --mount "type=bind,source=$CI/fixtures,target=/fixtures,readonly" --entrypoint /app alpine@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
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
  if [[ "${TP819_SMARTTHINGS_GATE:-0}" == 1 ]]; then
    note "PASS official Agent activated disposable lab CA derivative image config $IMAGE"
  else
    note "PASS official Agent activated container uses exact public image config $IMAGE"
  fi
fi
step actual-tenant-discovery-bind python3 "$CI/p001_bind.py"
step refresh-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
if [[ "${TP819_UPGRADE_GATE:-0}" == 1 ]]; then
  step capture-existing-1-0-1-bindings python3 "$CI/upgrade_check.py" before
  step verify-running-old-image python3 "$CI/verify_running_image.py" "$IMAGE"
  note 'PASS 1.0.1 bound devices and historical samples captured'
  sleep 2
  # Replace only the isolated lab's signed catalog, preserve Agent state,
  # database, tenant bindings and credentials, then use normal config API.
  python3 - "$BASE/private/catalog-entry.json" "$BASE/private/catalog-entry-upgrade.json" "$NEW_IMAGE" <<'PYUPG'
import json,sys,os,time,pathlib
p=json.load(open(sys.argv[1]));assert p['version']=='1.0.1'
p['version']='1.1.0';p['image_id']=sys.argv[3];assert not any(v.startswith('HTTP_POLL_MANAGED_CONTROL_TEST=') for v in p['env'])
json.dump(p,open(sys.argv[2],'w'))
cut=pathlib.Path(os.environ['TP819_LAB_DIR'])/'upgrade-cut.json';cut.write_text(json.dumps({'time':time.time()}));cut.chmod(0o600)
PYUPG
  step sign-updated-catalog python3 tools/plugin_catalog.py publish --key "$BASE/private/trust/lab-only-key.pem" --out "$BASE/private/catalog" --version "$TP819_PROJECT-upgraded" --plugin-file "$BASE/private/catalog-entry-upgrade.json"
  step verify-updated-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/lab-only-root.pem" --catalog "$BASE/private/catalog/plugin-catalog.json"
  step restart-agent-catalog python3 tools/agent_host.py up --stack-dir "$PWD" --agent-dir "$PWD/.tp-agent" --agent-bin "$BASE/private/tp-agent-linux-amd64" --catalog "$BASE/private/catalog/plugin-catalog.json" --trust-root "$BASE/private/trust/lab-only-root.pem" --agent-image 'registry.cn-hangzhou.aliyuncs.com/thingspanel/thingspanel-go@sha256:eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281' --network "${TP819_PROJECT}_thingspanel_network" --defer-scope-watcher
  step apply-1-1-0-config python3 "$CI/upgrade_check.py" apply
  step verify-exact-new-image python3 "$CI/verify_running_image.py" "$NEW_IMAGE"
  step refresh-upgraded-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
  step inspect-existing-device-history python3 "$CI/upgrade_check.py" after
  note 'PASS same installation ID, new generation, exact 1.1.0 image, same device IDs, old history and fresh telemetry'
fi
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
  if [[ "${TP819_AIRGRADIENT_GATE:-0}" == 1 ]]; then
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
  if [[ "${TP819_SMARTTHINGS_GATE:-0}" == 1 ]]; then
    step smartthings-native-binding python3 "$CI/smartthings_bind.py"
    step refresh-smartthings-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
    step smartthings-command-dispatch python3 "$CI/smartthings_dispatch.py"
    note 'PASS SmartThings canonical HTTPS fixture, switch on/off, platform ACK, duplicate fence and independent simulated readback; lab trust derivative only'
  fi
fi
