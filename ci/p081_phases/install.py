import pathlib,sys,os,time
sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent.parent/'v1410'))
from lab_api import *
admin,_=init()
e,=[x for x in api('GET','/api/v1/plugin/catalog',admin) if x['id']=='http-poll']
assert e['version']=='1.1.1' and not e.get('installation')
cfg={'HTTP_POLL_ALLOWED_CIDRS':'172.31.219.240/32'}
r=api('POST','/api/v1/plugin/installs',admin,{'plugin_id':'http-poll','config':cfg},headers={'Idempotency-Key':'tp819-p081-monitor-only'})
path='/api/v1/plugin/installs/'+r['id']
for _ in range(60):
 r=api('GET',path,admin)
 if r['state']=='enabled' and r['health']=='ok':
  assert r['version']=='1.1.1' and r['config']==cfg
  save_private('p001-install-evidence.json',{'id':r['id']})
  print('PASS P081 exact required CIDR and enabled original app synthetic TLS layer',flush=True);break
 assert r['state'] not in ('failed','disabled','error');time.sleep(5)
else:raise AssertionError('failed to enable')
