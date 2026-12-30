#!/usr/bin/env bash
# Hosted, disposable synthetic test only. No publication, actual gateway or privileged containers.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_OS:-} == Linux && ${TP_ENPHASE_REVIEW:-} == 1 ]]
network="enphase-review-${GITHUB_RUN_ID}-${GITHUB_RUN_ATTEMPT}"
fixture="$network-fixture"; connector="$network-connector"; img="$network:local"; work=$(mktemp -d)
cleanup(){ docker rm -f "$connector" "$fixture" >/dev/null 2>&1 || true; docker network rm "$network" >/dev/null 2>&1 || true; docker image rm "$img" >/dev/null 2>&1 || true; rm -rf -- "$work"; }
trap cleanup EXIT
mkdir "$work/fixture" "$work/probe"
cp ci/enphase-local-tls/fixture.py "$work/fixture/"; cp ci/enphase-local-tls/probe.py docs/webthings-gladys-profiles/enphase-iq-gateway-template/{production,inverters}.json "$work/probe/"
chmod 755 "$work/fixture" "$work/probe"
openssl req -x509 -nodes -newkey rsa:2048 -days 1 -subj /CN=synthetic-gateway.invalid -addext subjectAltName=IP:172.31.220.10 -addext basicConstraints=critical,CA:FALSE -keyout "$work/fixture/fixture.key" -out "$work/fixture/fixture.pem" >/dev/null 2>&1
openssl req -x509 -nodes -newkey rsa:2048 -days 1 -subj /CN=wrong-gateway.invalid -addext subjectAltName=IP:172.31.220.10 -addext basicConstraints=critical,CA:FALSE -keyout "$work/wrong.key" -out "$work/wrong.pem" >/dev/null 2>&1
# Only a disposable synthetic key, in a 0700 host temp directory. Fixture user needs read permission.
chmod 644 "$work/fixture/fixture.key" "$work/fixture/fixture.pem"
# External package network only for image build; validation network is internal.
docker build --pull -t "$img" .
docker pull python:3.12-alpine
docker network create --internal --subnet 172.31.220.0/24 "$network" >/dev/null
docker run -d --name "$fixture" --network "$network" --ip 172.31.220.10 --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 --sysctl net.ipv4.ip_unprivileged_port_start=0 --mount type=bind,src="$work/fixture",dst=/lab,readonly python:3.12-alpine python -B /lab/fixture.py >/dev/null
# Probe indirectly, preserving no public exposure; TLS handshake test is not a bearer.
for i in $(seq 1 20); do
 if docker run --rm --network "$network" python:3.12-alpine python -c 'import socket;s=socket.create_connection(("172.31.220.10",443),1);s.close()' >/dev/null 2>&1;then break;fi
 sleep 1
done
case_run(){
 local name=$1 expected=$2 roots=${3:-}
 local initial final; initial=$(docker logs "$fixture" 2>&1 | grep -c AUTHORIZED_SYNTHETIC_HTTP || true)
 local args=(); if [[ -n $roots ]]; then args+=( -e HTTP_POLL_LOCAL_TLS_ENDPOINT=172.31.220.10:443 -e "HTTP_POLL_LOCAL_TLS_CERT_B64=$(base64 -w0 "$roots")" ); fi
 docker rm -f "$connector" >/dev/null 2>&1 || true
 docker run -d --name "$connector" --network "$network" --network-alias connector --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 -e CONNECTOR_SERVICE_IDENTIFIER=http-poll -e CONNECTOR_INSTANCE_ID=synthetic-enphase -e CONNECTOR_LISTEN_ADDR=:9001 -e HTTP_POLL_ALLOWED_CIDRS=172.31.220.10/32 "${args[@]}" "$img" >/dev/null
 docker run --rm --network "$network" --read-only --cap-drop ALL --security-opt no-new-privileges --user 65534:65534 --mount type=bind,src="$work/probe",dst=/lab,readonly python:3.12-alpine python -B /lab/probe.py "$name" "$expected"
 final=$(docker logs "$fixture" 2>&1 | grep -c AUTHORIZED_SYNTHETIC_HTTP || true)
 if [[ "$expected" == true ]]; then [[ $((final-initial)) == 2 ]]; else [[ $((final-initial)) == 0 ]]; fi
 echo "PASS $name exact authorized HTTP count $((final-initial))"
}
case_run default-untrusted false
case_run pinned-trusted true "$work/fixture/fixture.pem"
case_run changed-pin false "$work/wrong.pem"
echo 'PASS candidate native nonroot read-only container, internal network; not stock Agent or physical gateway'
