#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
# Do not run on a workstation. This job uses a disposable GitHub-hosted runner.
[[ "${GITHUB_ACTIONS:-}" == true && "${RUNNER_OS:-}" == Linux && "${RUNNER_ARCH:-}" == X64 ]]
[[ "$(id -u)" == 0 ]]
[[ "$TP819_PROJECT" =~ ^tp819-ci-[0-9]+-[0-9]+$ ]]
[[ "$TP819_LAB_DIR" == "$RUNNER_TEMP/$TP819_PROJECT/stack" && "$TP819_EVIDENCE" == "$RUNNER_TEMP/$TP819_PROJECT/evidence" ]]
REPO=$(pwd -P)
CI="$REPO/ci/p081_phases"
BASELINE="$REPO/ci/v1410"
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
  (cd "$TP819_LAB_DIR" && python3 tools/scope_sync.py stop --state-dir "$PWD/.tp-agent") > /dev/null 2>&1 || true
  docker rm -f "$TP819_PROJECT-simulator" > /dev/null 2>&1 || true
  docker rm -f "tp-agent-$TP819_PROJECT" > /dev/null 2>&1 || true
  if [[ -f "$TP819_LAB_DIR/docker-compose.yml" && -f "$TP819_LAB_DIR/.env" ]]; then
    (cd "$TP819_LAB_DIR" && docker compose down --volumes --remove-orphans) > /dev/null 2>&1 || true
  fi
  rm -rf -- "$BASE/private" "$TP819_LAB_DIR"
  exit "$rc"
}
trap finish EXIT
note "P081 three-phase monitoring P0011.1.1 stock synthetic TLS acceptance: Linux x86_64 GitHub-hosted Docker Engine, no registry/market publication, synthetic fixtures only"
note "source $(git rev-parse HEAD)"
[[ "$GITHUB_REPOSITORY" == ThingsPanel/thingspanel-connector-http-poll ]]
note "P081 free monitoring only; exact P0011.1.1 app with synthetic CA overlay, no raw signed image or paid control claim"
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
step prepare-isolated-stack python3 "$BASELINE/prepare_stack.py" "$PWD"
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
step native-bootstrap python3 config/native/prepare.py --bootstrap
step start-official-stack docker compose up -d --pull never --wait --wait-timeout 360
step verify-official-platform python3 config/native/prepare.py --verify
STAGE=platform-version
python3 - <<'PY' > "$BASE/private/platform-version.log" 2>&1
import json,urllib.request
p='http://127.0.0.1:58140'
op=urllib.request.build_opener(urllib.request.ProxyHandler({}))
with op.open(p+'/api/v1/sys_version',timeout=15) as r: v=json.load(r)
assert v.get('data',v).get('version')=='v1.4.9'
with op.open(p+'/automation-core/v1/health',timeout=15) as r: h=json.load(r)
assert h['status']=='ok' and h['database']=='ok'
PY
note 'PASS actual platform Web/native APIs, scheduler, notification authentication, backend API v1.4.9'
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
# Approved exact current P0011.1.1 image, only test CA overlaid.
REF='ghcr.io/thingspanel/thingspanel-connector-http-poll@sha256:a5fa093f308951667188ebfae800ccaeea524e1cf44a4b9cf50973aa91d4dc9f'
step pull-exact-original docker pull --platform linux/amd64 "$REF"
[[ "$(docker image inspect "$REF" --format '{{.Id}}')" == sha256:2b75c4aa415e31dfc14585462644666034d27091ab042887e60f13d542bf55c7 ]]
docker tag "$REF" "$TP819_PROJECT-p081:base"
mkdir -m700 "$BASE/private/tls" "$BASE/private/tls-image"
step fixture-ca openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=TP819 synthetic-only CA' -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,keyCertSign,cRLSign' -keyout "$BASE/private/tls/ca-key.pem" -out "$BASE/private/tls-image/ca.crt"
step fixture-leaf-request openssl req -new -newkey rsa:2048 -nodes -subj '/CN=172.31.219.240' -keyout "$BASE/private/tls/leaf-key.pem" -out "$BASE/private/tls/leaf.csr"
printf '%s\n' 'basicConstraints=critical,CA:FALSE' 'keyUsage=critical,digitalSignature,keyEncipherment' 'extendedKeyUsage=serverAuth' 'subjectAltName=IP:172.31.219.240' > "$BASE/private/tls/leaf-ext.cnf"
step fixture-leaf openssl x509 -req -in "$BASE/private/tls/leaf.csr" -CA "$BASE/private/tls-image/ca.crt" -CAkey "$BASE/private/tls/ca-key.pem" -set_serial 1 -days 1 -extfile "$BASE/private/tls/leaf-ext.cnf" -out "$BASE/private/tls/leaf.pem"
step fixture-cert-check openssl verify -CAfile "$BASE/private/tls-image/ca.crt" -verify_ip 172.31.219.240 "$BASE/private/tls/leaf.pem"
chown 0:65534 "$BASE/private/tls/leaf-key.pem"; chmod 640 "$BASE/private/tls/leaf-key.pem"; chmod 644 "$BASE/private/tls/leaf.pem" "$BASE/private/tls-image/ca.crt"
cat > "$BASE/private/tls-image/Dockerfile" <<DOCKER
FROM $TP819_PROJECT-p081:base
USER root
COPY ca.crt /usr/local/share/ca-certificates/tp819-fixture.crt
RUN update-ca-certificates
USER 65534:65534
DOCKER
step build-test-ca-layer docker build --platform linux/amd64 -t "$TP819_PROJECT-p081:local" "$BASE/private/tls-image"
STAGE=exact-app-identity
BASE_CID=$(docker create "$TP819_PROJECT-p081:base"); CA_CID=$(docker create "$TP819_PROJECT-p081:local")
docker cp "$BASE_CID:/app" "$BASE/private/base-app.bin"; docker cp "$CA_CID:/app" "$BASE/private/ca-app.bin"
docker rm "$BASE_CID" "$CA_CID" >/dev/null
cmp "$BASE/private/base-app.bin" "$BASE/private/ca-app.bin"
printf '%s  %s\n' '0c909e22a25582a5c5be9fac38128ecf83d4bfd4e46442148f3f925f53d82837' "$BASE/private/base-app.bin" | sha256sum -c --status
IMAGE=$(docker image inspect "$TP819_PROJECT-p081:local" --format '{{.Id}}')
[[ "$(docker image inspect "$IMAGE" --format '{{.Config.User}}')" == '65534:65534' ]]
note 'PASS original P0011.1.1 app identity and UID preserved in disposable fixture CA overlay; not release image'
# Signed operator catalog with a unique key for this disposable runner only.
step lab-signing-key openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$BASE/private/trust/lab-only-key.pem"
step lab-public-root openssl pkey -in "$BASE/private/trust/lab-only-key.pem" -pubout -out "$BASE/private/trust/lab-only-root.pem"
python3 - "$CI/catalog-entry.json" "$BASE/private/catalog-entry.json" "$IMAGE" <<'PY'
import json,sys
p=json.load(open(sys.argv[1])); p['image_id']=sys.argv[3]; json.dump(p,open(sys.argv[2],'w'))
PY
step lab-sign-catalog python3 tools/plugin_catalog.py publish --key "$BASE/private/trust/lab-only-key.pem" --out "$BASE/private/catalog" --version "$TP819_PROJECT" --plugin-file "$BASE/private/catalog-entry.json"
step lab-verify-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/lab-only-root.pem" --catalog "$BASE/private/catalog/plugin-catalog.json"
# Simulator has no exposed port; P081/P084 use P001 egress allowlist is this one /32 fixture.
step build-simulator env CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$BASE/private/simulator" "$CI/simulator.go"
# Container runs nonroot, so make only binary and synthetic fixture directory readable. Mount the binary itself, not private root.
chmod 755 "$BASE/private/simulator"
mkdir -m755 "$BASE/private/fixture-state"
printf 'baseline\n' > "$BASE/private/fixture-state/phase"; chmod 644 "$BASE/private/fixture-state/phase"
step start-simulator docker run -d --name "$TP819_PROJECT-simulator" --network "${TP819_PROJECT}_thingspanel_network" --ip 172.31.219.240 --user 65534:65534 --read-only --cap-drop ALL --security-opt no-new-privileges --mount "type=bind,source=$BASE/private/simulator,target=/app,readonly" --mount "type=bind,source=$BASE/private/fixture-state,target=/fixture,readonly" --mount "type=bind,source=$BASE/private/tls/leaf.pem,target=/fixture-tls/leaf.pem,readonly" --mount "type=bind,source=$BASE/private/tls/leaf-key.pem,target=/fixture-tls/leaf-key.pem,readonly" --entrypoint /app alpine@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
step start-official-agent python3 tools/agent_host.py up --stack-dir "$PWD" --agent-dir "$PWD/.tp-agent" --agent-bin "$BASE/private/tp-agent-linux-amd64" --catalog "$BASE/private/catalog/plugin-catalog.json" --trust-root "$BASE/private/trust/lab-only-root.pem" --agent-image 'registry.cn-hangzhou.aliyuncs.com/thingspanel/thingspanel-go@sha256:eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281' --network "${TP819_PROJECT}_thingspanel_network" --defer-scope-watcher
for _ in {1..12}; do
 status=$(python3 tools/scope_sync.py ensure --stack-dir "$PWD" --state-dir "$PWD/.tp-agent" --interval 5)
 case "$status" in started|running) break;; busy) sleep 5;; *) exit 1;; esac
done
[[ "$status" == started || "$status" == running ]]
STAGE=actual-install
# Capture only fixed, non-secret install fields even on a failing activation.
set +e
python3 "$CI/install.py" > "$BASE/private/install.log" 2>&1
install_rc=$?
set -e
grep -Fx 'PASS P081 exact required CIDR and enabled original app synthetic TLS layer' "$BASE/private/install.log" >> "$E" || true
if ((install_rc)); then exit "$install_rc"; fi
note 'PASS official API install state enabled; not merely a health probe'
step runtime-identity python3 "$CI/runtime.py" "$IMAGE"
grep -Fx 'PASS exact P0011.1.1 app rootless CIDR ten-second and stock control disabled' "$BASE/private/runtime-identity.log" >> "$E"
step stop-scope-watcher python3 tools/scope_sync.py stop --state-dir "$PWD/.tp-agent"

STAGE=actual-tenant-discovery-bind
set +e
python3 "$CI/bind.py" > "$BASE/private/bind.log" 2>&1
bind_rc=$?
set -e
# Fixed task/phase/error categories only; never print raw API responses or credentials.
grep -E '^BIND_GATE (START|PASS|FAIL|CODE) (LAB|P081_CHARGING|P081_TRANSACTION) (lab-init|plugin-registry|voucher-form|access-create|device-discovery|discovery-identity|model-create|model-fields|device-config|device-bind)( (AssertionError|RuntimeError|KeyError|ValueError|TimeoutError|URLError|TypeError|StopIteration|OSError|HTTPError|OtherError|(none|[0-9]{3}) [0-9]{1,9}))?$' "$BASE/private/bind.log" >> "$E" || true
if ((bind_rc)); then exit "$bind_rc"; fi
grep -Fx 'PASS P081 independent binding IDs and full protected string form' "$BASE/private/bind.log" >> "$E"
note 'PASS actual-tenant-discovery-bind'
step refresh-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
STAGE=actual-readback-unbind
set +e
python3 "$CI/readback.py" > "$BASE/private/readback.log" 2>&1
readback_rc=$?
set -e
# Accept only the exact, fixed test-gate lines; no raw API payloads or tracebacks.
grep -E '^(PASS|FAIL_GATE) (P081_CHARGING|P081_TRANSACTION) (bound device discovery|exact current values through tenant API|exact history data through tenant API|online through tenant API|unbound device discovery|independent (current|history) during (charging missing|transaction denied)|(missing phase|authentication denied) no new measurements|recovery (current|history) through tenant API|online after recovery|normal plugin disable)$' "$BASE/private/readback.log" >> "$E" || true
if ((readback_rc)); then exit "$readback_rc"; fi
note 'PASS actual-readback-unbind'
note 'PASS independent P081 three-phase and transaction read-only fixtures: actual tenant identity, all phase data, endpoint-specific fault and recovery, unbind'
note 'PASS P081 stock synthetic monitoring with exact P0011.1.1 app and isolated test CA overlay; no physical, paid or control scope'
