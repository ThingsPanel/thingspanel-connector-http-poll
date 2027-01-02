import json,sys,time
from pathlib import Path
from urllib.request import urlopen
from urllib.parse import urlencode
name,want=sys.argv[1:];want=want=='true'
for i in range(60):
 try:
  with urlopen('http://connector:9001/health',timeout=2) as r:
   if json.load(r)['serviceIdentifier']=='http-poll':break
 except OSError:time.sleep(.3)
else:raise RuntimeError('connector not ready')
for profile in ('production','inverters'):
 v=json.loads(Path('/lab/'+profile+'.json').read_text());v['auth_token']='SYNTHETIC-ONLY'
 v['poll_config']['endpoint']='https://172.31.220.10/api/v1/production'+('/inverters' if profile=='inverters' else '')
 if profile=='production':v['poll_config']['static_device_id']='SYNTHETIC-GW'
 q=urlencode({'voucher':json.dumps(v),'page':1,'page_size':10})
 with urlopen('http://connector:9001/api/v1/plugin/device/list?'+q,timeout=15) as r:
  obj=json.load(r);success=obj.get('code')==200 and obj.get('data',{}).get('total')==1
  assert success==want,(name,profile,obj.get('code'),success)
 print('PASS',name,profile,'discovery',success)
