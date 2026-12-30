#!/usr/bin/env python3
"""Assert actual product API data, not simulator or direct broker reads."""
import os,sys
sys.path.insert(0,os.path.join(os.path.dirname(__file__),"../v1410"))
from lab_api import *
from math import isclose
admin, tenant=init()
state=read_private('p084-monitor-bound-ids.json')
assert set(state)=={'P084_VOLTAGE','P084_POWER','P084_SPARSE'}

def equal_number(v,w):
    if isinstance(w,bool): return type(v) is bool and v==w
    if isinstance(w,str): return type(v) is str and v==w
    return not isinstance(v,bool) and isinstance(v,(float,int)) and isclose(v,w,rel_tol=0,abs_tol=1e-8)

def wait_for(label, fn, seconds=180):
    end=time.monotonic()+seconds
    while time.monotonic()<end:
        try:
            if fn():
                print('PASS',label,flush=True)
                return
        except (RuntimeError, TimeoutError, urllib.error.URLError):
            pass
        time.sleep(5)
    print("FAIL_GATE", label, flush=True)
    raise RuntimeError('Timed out: '+label)

def discovered(info,bound):
    result=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':info['voucher'],'page':1,'page_size':10})
    return any(r.get('device_number')==info['device_number'] and r.get('is_bind',False)==bound for r in result.get('list',[]))

def current(info):
    device=info['device_id']
    got=api('GET','/api/v1/telemetry/datas/current/'+device,tenant)
    if not isinstance(got,list): return False
    fields={row.get('key'):row.get('value') for row in got if row.get('device_id')==device and row.get('ts') is not None}
    return all(equal_number(fields.get(k),v) for k,v in info['expected'].items()) and all(k not in fields for k in info['missing'])

def history(info):
    # v1.4.9 GET /telemetry/datas/history multiplies requested times by 1000
    # before passing them to the milliseconds-based telemetry DAL. Unlike the
    # paging/statistics endpoints, this particular endpoint accepts Unix seconds.
    device=info['device_id']; now=int(time.time())
    for key,value in info['expected'].items():
        rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':device,'key':key,'start_time':now-600,'end_time':now+2})
        if not isinstance(rows,list) or not any(r.get('device_id')==device and r.get('key')==key and r.get('ts') is not None and equal_number(r.get('value'),value) for r in rows): return False
    for key in info['missing']:
        rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':device,'key':key,'start_time':now-600,'end_time':now+2})
        if not isinstance(rows,list) or any(r.get('device_id')==device and r.get('key')==key for r in rows): return False
    return True

def online(info):
    status=api('GET','/api/v1/device/online/status/'+info['device_id'],tenant)
    return status.get('is_online')==1 and status.get('device_status')==1

for task,info in state.items():
    wait_for(task+' bound device discovery',lambda:discovered(info,True))
    wait_for(task+' exact current values through tenant API',lambda:current(info))
    wait_for(task+' exact history data through tenant API',lambda:history(info))
    wait_for(task+' online through tenant API',lambda:online(info))
# Cross-tenant platform resource authority; do not let this unrelated tenant
# discover or read other tenant's binding. Does not assert LAN device auth.
other={'email':'tp819-p084-other@example.invalid','password':'Aa9!'+secrets.token_hex(9)}
api('POST','/api/v1/user',admin,{**other,'name':'TP819 P084 Isolated Other Tenant','phone_number':'2025550191','remark':'synthetic tenant authority probe'})
other_token=login(other)
for info in state.values():
    try:api('GET','/api/v1/device/detail/'+info['device_id'],other_token)
    except RuntimeError as exc:assert 'HTTP ' in str(exc) or 'returned code ' in str(exc)
    else:raise AssertionError('foreign tenant device detail admitted')
print('PASS foreign tenant device detail denied',flush=True)
# All device IDs here were created by this run in the fresh, isolated test tenant.
# Official deletion removes the test binding; validate independent discovery reports unbound.
for task,info in state.items():
    api('DELETE','/api/v1/device/'+info['device_id'],tenant)
    wait_for(task+' unbound device discovery',lambda:discovered(info,False),90)
print('PASS all expected current/history/online/unbind gates')
