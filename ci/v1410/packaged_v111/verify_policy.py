"""Check actual activated official Agent container, print no secrets."""
import json, os, re, subprocess, sys
expected=sys.argv[1]
owner=sys.argv[2]
assert owner in ('0','1')
assert re.fullmatch(r'sha256:[0-9a-f]{64}',expected)
def run(*args):
    return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=30)
ledger=json.loads(run('docker','exec','tp-agent-'+os.environ['TP819_PROJECT'],'cat','/run/agent/state/state.json.activation'))
row=ledger['instances']['http-poll']; cid=row['container_id']
assert row['started'] is True and row['revoked'] is False
assert re.fullmatch(r'[0-9a-f]{64}',cid)
assert re.fullmatch(r'tp-agent-prepared-[0-9a-f]{40}',row['container_name'])
x=json.loads(run('docker','inspect','--format','{{json .}}',cid))
assert x['Id']==cid and x['State']['Running'] is True and x['Image']==expected
assert x['Config']['User']=='65534:65534'
assert x['Config']['Entrypoint']==['/app']
assert run('docker','exec',cid,'id','-u').strip()=='65534'
assert run('docker','exec',cid,'id','-g').strip()=='65534'
hc=x['HostConfig']
assert hc['ReadonlyRootfs'] is True and 'ALL' in hc['CapDrop']
assert hc['Privileged'] is False and not hc.get('CapAdd')
assert any(o in ('no-new-privileges','no-new-privileges:true','no-new-privileges=true') for o in hc['SecurityOpt'])
assert [x for x in x['Config']['Env'] if x.startswith('HTTP_POLL_ALLOWED_CIDRS=')]==['HTTP_POLL_ALLOWED_CIDRS=172.31.219.240/32']

assert [v for v in x['Config']['Env'] if v.startswith('SERVICE_SYNC_INTERVAL=')]==['SERVICE_SYNC_INTERVAL=10s']
assert [v for v in x['Config']['Env'] if v.startswith('HTTP_POLL_MANAGED_CONTROL_TEST=')]==(['HTTP_POLL_MANAGED_CONTROL_TEST=true'] if owner=='1' else [])
assert not any(v.startswith('HTTP_POLL_ALLOW_CONTROL_TEST=') for v in x['Config']['Env'])
