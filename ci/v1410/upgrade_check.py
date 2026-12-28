#!/usr/bin/env python3
from lab_api import *
from math import isclose
import datetime
admin,tenant=init(); state=read_private('p001-bound-ids.json'); assert set(state)=={'T001','T007'}
phase=__import__('sys').argv[1]
def ts(v):
 if isinstance(v,(int,float)):return v/1000 if v>1e11 else v
 return datetime.datetime.fromisoformat(v.replace('Z','+00:00')).timestamp()
def matches(info):
 d=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':info['voucher'],'page':1,'page_size':10})
 assert any(r.get('device_number')==info['device_number'] and r.get('is_bind') for r in d.get('list',[]))
 d=api('GET','/api/v1/telemetry/datas/current/'+info['device_id'],tenant)
 rows={r.get('key'):r for r in d if r.get('device_id')==info['device_id'] and r.get('ts') is not None}
 assert all(isinstance(rows[k]['value'],(int,float)) and not isinstance(rows[k]['value'],bool) and isclose(rows[k]['value'],v,rel_tol=0,abs_tol=1e-8) for k,v in info['expected'].items())
 return rows
def history(info,key):
 now=int(time.time());return api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':info['device_id'],'key':key,'start_time':now-900,'end_time':now+2})
def until(f):
 for _ in range(40):
  try:return f()
  except (AssertionError,RuntimeError,KeyError,TypeError,urllib.error.URLError):time.sleep(5)
 raise RuntimeError('upgrade gate deadline')
def entry():
 c=api('GET','/api/v1/plugin/catalog',admin);return next(i for i in c if i['id']=='http-poll')
if phase=='before':
 e=entry();old=e['installation'];assert old['state']=='enabled' and old['version']=='1.0.1';prior={'installation_id':old['id'],'generation':old['generation'],'samples':{}}
 for task,info in state.items():
  def get():
   rows=matches(info);samples={}
   for k,r in rows.items():
    h=history(info,k); valid=[i for i in h if i.get('device_id')==info['device_id'] and i.get('key')==k and i.get('ts') is not None];assert valid;samples[k]=max(valid,key=lambda i:ts(i['ts']))['ts']
   return samples
  prior['samples'][task]=until(get)
 save_private('upgrade-prior.json',prior);print('PASS 1.0.1 real binding, values and historical samples',flush=True)
elif phase=='apply':
 old=read_private('upgrade-prior.json');e=until(lambda: entry() if entry()['version']=='1.1.0' else (_ for _ in ()).throw(AssertionError()))
 assert e['installation']['id']==old['installation_id'];r=api('PUT','/api/v1/plugin/installs/'+old['installation_id']+'/config',admin,{'config':{}});assert r['id']==old['installation_id'];
 def installed():
  r=api('GET','/api/v1/plugin/installs/'+old['installation_id'],admin);assert r['state']=='enabled' and r['version']=='1.1.0' and r['generation']>old['generation'];return r
 until(installed);print('PASS same installation ID switched to 1.1.0 and new generation',flush=True)
elif phase=='after':
 old=read_private('upgrade-prior.json');cut=read_private('upgrade-cut.json')['time'];
 for task,info in state.items():
  def check():
   rows=matches(info)
   for k,t in old['samples'][task].items():
    assert ts(rows[k]['ts'])>max(ts(t),cut)
    assert any(i.get('device_id')==info['device_id'] and i.get('key')==k and i.get('ts') is not None and abs(ts(i['ts'])-ts(t))<0.001 for i in history(info,k))
   return True
  until(check)
 print('PASS same bound device IDs, preserved old history and fresh samples after 1.1.0 update',flush=True)
else: raise ValueError('invalid phase')
