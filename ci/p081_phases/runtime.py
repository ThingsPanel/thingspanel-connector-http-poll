import json,os,re,subprocess,sys,hashlib
image=sys.argv[1];assert re.fullmatch(r'sha256:[0-9a-f]{64}',image)
p=os.environ['TP819_PROJECT']
def run(*args):return subprocess.check_output(args,stderr=subprocess.DEVNULL,timeout=30)
ledger=json.loads(run('docker','exec','tp-agent-'+p,'cat','/run/agent/state/state.json.activation'))
r=ledger['instances']['http-poll'];cid=r['container_id'];assert re.fullmatch(r'[0-9a-f]{64}',cid) and r['started'] is True and r['start_intent'] is True and r['revoked'] is False
x=json.loads(run('docker','inspect',cid))[0];h=x['HostConfig'];c=x['Config'];assert x['Image']==image and x['State']['Running'] and c['User']=='65534:65534' and c['Entrypoint']==['/app']
assert h['ReadonlyRootfs'] and 'ALL' in h['CapDrop'] and not h.get('CapAdd') and h['Privileged'] is False
assert any(s.startswith('no-new-privileges') for s in h['SecurityOpt'])
env=dict(s.split('=',1) for s in c['Env'] if '=' in s)
assert env['HTTP_POLL_ALLOWED_CIDRS']=='172.31.219.240/32' and env['SERVICE_SYNC_INTERVAL']=='10s'
assert env.get('HTTP_POLL_MANAGED_CONTROL_TEST')!='true'
assert hashlib.sha256(run('docker','exec',cid,'cat','/app')).hexdigest()=='0c909e22a25582a5c5be9fac38128ecf83d4bfd4e46442148f3f925f53d82837'
print('PASS exact P0011.1.1 app rootless CIDR ten-second and stock control disabled',flush=True)
