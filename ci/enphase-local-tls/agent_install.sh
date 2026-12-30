#!/usr/bin/env bash
# Unmodified official Agent, exact release bytes; only a disposable lab root and candidate image.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_OS:-} == Linux && ${TP_ENPHASE_REVIEW:-} == 1 ]]
arch=amd64; [[ $(uname -m) != aarch64 ]] || arch=arm64
case $arch in amd64) agent_sha=baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656;; arm64) agent_sha=99882cf93a7d7e090ee0d76aa637538bc1a2d9590a690adae927149b63329c64;; esac
netname="enphase-agent-${GITHUB_RUN_ID}-${GITHUB_RUN_ATTEMPT}"; fixture="$netname-fixture"; img="$netname:local"; work=$(mktemp -d); pid=; candidate_id=
cleanup(){ if [[ -z $candidate_id && -f $work/candidate.id ]]; then candidate_id=$(cat "$work/candidate.id"); fi; [[ -z $pid ]] || { kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; }; [[ -z $candidate_id ]] || docker rm -f "$candidate_id" >/dev/null 2>&1 || true; docker rm -f "$fixture" >/dev/null 2>&1 || true; docker network rm "$netname" >/dev/null 2>&1 || true; docker image rm "$img" >/dev/null 2>&1 || true; rm -rf -- "$work"; }
trap cleanup EXIT
base=https://github.com/ThingsPanel/thingspanel-installer/releases/download/plugin-connectors-v1.0.17
curl -fsSL --retry 2 "$base/tp-agent-linux-$arch" -o "$work/agent"
printf '%s  %s\n' "$agent_sha" "$work/agent" | sha256sum -c -; chmod 700 "$work/agent"
mkdir "$work/fixture" "$work/probe"; chmod 755 "$work/fixture" "$work/probe"
cp ci/enphase-local-tls/fixture.py "$work/fixture/"; cp ci/enphase-local-tls/probe.py docs/webthings-gladys-profiles/enphase-iq-gateway-template/{production,inverters}.json "$work/probe/"
openssl req -x509 -nodes -newkey rsa:2048 -days 1 -subj /CN=synthetic-gateway.invalid -addext subjectAltName=IP:172.31.220.10 -addext basicConstraints=critical,CA:FALSE -keyout "$work/fixture/fixture.key" -out "$work/fixture/fixture.pem" >/dev/null 2>&1
chmod 644 "$work/fixture/fixture.key" "$work/fixture/fixture.pem" # artificial test key only; private parent dir
# Use actual source image; no publish or tag in remote registry.
docker build -t "$img" .; docker pull python:3.12-alpine
image_id=$(docker image inspect --format '{{.Id}}' "$img")
# Preserve the official on-demand entry contract, even with an already locally loaded lab image.
# A real tar of the exact local candidate is hashed; no remote asset is claimed or fetched.
docker save -o "$work/candidate.tar" "$img"
archive_sha=$(sha256sum "$work/candidate.tar" | awk '{print $1}')
archive_size=$(stat -c %s "$work/candidate.tar")
# Internal network; fixture and device connector only; no production credentials or endpoints.
docker network create --internal --subnet 172.31.220.0/24 "$netname" >/dev/null
docker run -d --name "$fixture" --network "$netname" --ip 172.31.220.10 --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 --sysctl net.ipv4.ip_unprivileged_port_start=0 --mount type=bind,src="$work/fixture",dst=/lab,readonly python:3.12-alpine python -B /lab/fixture.py >/dev/null
# Lab-only signed candidate entry. Source official catalog shape and explicitly add only the two reviewed values.
python - "$image_id" "$work/catalog.json" "$arch" "$agent_sha" "$archive_sha" "$archive_size" <<'PY'
import json,sys,time
from pathlib import Path
src=json.load(open('plugin-catalog-entry.example.json'));src['image_id']=sys.argv[1];src['version']='0.0.1';src['image_platform']='linux/'+sys.argv[3];src['image_archive_sha256']=sys.argv[5];src['image_archive_size']=int(sys.argv[6]);src['env']=['CONNECTOR_SERVICE_IDENTIFIER=http-poll','CONNECTOR_INSTANCE_ID=synthetic-agent','CONNECTOR_LISTEN_ADDR=:9001'];src['platform']['network_alias']='connector'
extras=json.load(open('docs/webthings-gladys-profiles/enphase-iq-gateway-template/local-tls-env.review-only.json'))['env_user_additions'];src['env_user'].update(extras)
Path(sys.argv[2]).write_text(json.dumps({'schema':'thingspanel.plugin-catalog.v1','version':'0.0.1-lab','target_platform':'linux/'+sys.argv[3],'agent_sha256':sys.argv[4],'published_at':int(time.time()),'release_tag':'plugin-connectors-v0.0.0','expires_at':int(time.time()+3600),'plugins':[src]}))
PY
openssl ecparam -name prime256v1 -genkey -noout -out "$work/lab-sign.key"; openssl ec -in "$work/lab-sign.key" -pubout -out "$work/lab-root.pem" >/dev/null 2>&1; openssl dgst -sha256 -sign "$work/lab-sign.key" -out "$work/catalog.json.sig" "$work/catalog.json"; rm -f "$work/lab-sign.key"; openssl dgst -sha256 -verify "$work/lab-root.pem" -signature "$work/catalog.json.sig" "$work/catalog.json"
# Agent rejects world-writable Docker socket; runner has normal Docker access.
openssl rand -hex 32 > "$work/token"; chmod 600 "$work/token"; "$work/agent" -state "$work/state.json" -init "$netname"
"$work/agent" -state "$work/state.json" -socket "$work/agent.sock" -token-file "$work/token" -catalog "$work/catalog.json" -trust-root "$work/lab-root.pem" -network "$netname" -secrets "$work/secrets.json" -docker-socket /var/run/docker.sock > "$work/agent.log" 2>&1 & pid=$!
for n in $(seq 1 30); do [[ ! -S "$work/agent.sock" ]] || break; sleep .2; done
[[ -S "$work/agent.sock" ]]
# keep synthetic secrets out of process args and logs; API requests are local Unix only.
python - "$work" <<'PY'
import base64,json,os,sys,subprocess
from pathlib import Path
w=Path(sys.argv[1]);token=(w/'token').read_text().strip();cert=base64.b64encode((w/'fixture/fixture.pem').read_bytes()).decode();identity='pri_'+'a'*16+'.'+'b'*32
# use curl header via stdin config, body via separate 0600 file
header=w/'curl.conf';header.write_text('header = "Authorization: Bearer '+token+'"\nheader = "Content-Type: application/json"\n');header.chmod(0o600)
body=w/'request.json'
def call(path,payload,ok=True):
 body.write_text(json.dumps(payload));body.chmod(0o600)
 r=subprocess.run(['curl','-sS','--unix-socket',str(w/'agent.sock'),'--config',str(header),'--data-binary','@'+str(body),'http://localhost/v1/'+path],capture_output=True,check=True);obj=json.loads(r.stdout)
 if bool(obj.get('ok'))!=ok:raise RuntimeError('Agent step '+path+' result unexpected: '+str(obj.get('error','')))
 print('PASS Agent',path,'ok='+str(ok),flush=True);return obj
base={'instance':'http-poll','generation':1,'request_key':'enphase-lab-1'}
catalog=call('catalog',{})
entries=catalog.get('catalog') or []; print('Agent catalog entries:',[(e.get('id'), sorted((e.get('env_user') or {}).keys())) for e in entries],flush=True)
entry=next((e for e in entries if e.get('id')=='http-poll'),None)
assert entry is not None, 'candidate entry was filtered from signed catalog'
fields=entry.get('env_user') or {};assert fields.get('HTTP_POLL_LOCAL_TLS_CERT_B64',{}).get('secret') is True, 'candidate secret field was filtered'
call('config-put',{'instance':'http-poll','key':'SSL_CERT_FILE','value':'not-allowed'},False)
# Distinguish field declaration from value policy; a syntactically valid short artificial value is temporarily stored, then atomically replaced before preparation.
print('synthetic public cert b64 length:', len(cert), 'linebreak:', any(x in cert for x in '\r\n'),flush=True)
call('config-put',{'instance':'http-poll','key':'HTTP_POLL_LOCAL_TLS_CERT_B64','value':'VEVTVA=='})
call('config-put',{'instance':'http-poll','key':'HTTP_POLL_LOCAL_TLS_CERT_B64','value':cert})
call('accept-generation',base)
q=call('prepare',dict(base,profile='http-poll',identity_token=identity,values={'HTTP_POLL_ALLOWED_CIDRS':'172.31.220.10/32','HTTP_POLL_LOCAL_TLS_ENDPOINT':'172.31.220.10:443'}))
assert q['preparation']['state']=='prepared';cid=q['preparation']['container_id'];(w/'candidate.id').write_text(cid)
state=(w/'state.json').read_text();assert cert not in state and identity not in state
assert (w/'secrets.json').stat().st_mode&0o777==0o600
call('grant',dict(base,grant_id='enphase-grant-1',ttl_seconds=300));call('activate',base)
print('PASS Agent private journal secret absent and secret store mode 0600',flush=True)
PY
candidate_id=$(cat "$work/candidate.id")
python - "$candidate_id" "$image_id" <<'PY'
import json,subprocess,sys
q=json.loads(subprocess.check_output(['docker','inspect',sys.argv[1]]))[0];h=q['HostConfig'];c=q['Config'];assert q['Image']==sys.argv[2] and q['State']['Running'] and c['User']=='65534:65534' and h['ReadonlyRootfs'] and not h['Binds'] and not q['Mounts'];assert not h['Privileged'] and h['CapDrop']==['ALL'];print('PASS actual Agent created exact candidate nonroot/read-only/no mounts')
PY
docker run --rm --network "$netname" --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 --mount type=bind,src="$work/probe",dst=/lab,readonly python:3.12-alpine python -B /lab/probe.py agent-installed true
[[ $(docker logs "$fixture" 2>&1 | grep -c AUTHORIZED_SYNTHETIC_HTTP || true) == 2 ]]
# No live secrets: cleanup only named lab resources, never production. Revoke before cleanup.
curl -fsS --unix-socket "$work/agent.sock" --config "$work/curl.conf" -d '{"instance":"http-poll","generation":1,"reason":"synthetic-review-complete"}' http://localhost/v1/revoke | python -c 'import json,sys; assert json.load(sys.stdin)["ok"]'
[[ $(docker inspect --format '{{.State.Running}}' "$candidate_id") == false ]]
echo 'PASS actual signed lab Agent install, two reads, revoke and stopped; no production root, device or tenant proof'
