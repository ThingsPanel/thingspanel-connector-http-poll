#!/usr/bin/env python3
"""Assert actual product API data, not simulator or direct broker reads."""
import os,sys
sys.path.insert(0,os.path.join(os.path.dirname(__file__),"../v1410"))
from lab_api import *
from math import isclose
admin, tenant=init()
state=read_private('p081-phases-bound-ids.json')
assert set(state)=={'P081_CHARGING','P081_TRANSACTION'}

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
    return all(equal_number(fields.get(k),v) for k,v in info['expected'].items())

def history(info):
    # v1.4.9 GET /telemetry/datas/history multiplies requested times by 1000
    # before passing them to the milliseconds-based telemetry DAL. Unlike the
    # paging/statistics endpoints, this particular endpoint accepts Unix seconds.
    device=info['device_id']; now=int(time.time())
    for key,value in info['expected'].items():
        rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':device,'key':key,'start_time':now-600,'end_time':now+2})
        if not isinstance(rows,list) or not any(r.get('device_id')==device and r.get('key')==key and r.get('ts') is not None and equal_number(r.get('value'),value) for r in rows): return False
    return True

def online(info):
    status=api('GET','/api/v1/device/online/status/'+info['device_id'],tenant)
    return status.get('is_online')==1 and status.get('device_status')==1

for task,info in state.items():
    wait_for(task+' bound device discovery',lambda:discovered(info,True))
    wait_for(task+' exact current values through tenant API',lambda:current(info))
    wait_for(task+' exact history data through tenant API',lambda:history(info))
    wait_for(task+' online through tenant API',lambda:online(info))
# Prove each endpoint fails independently while the other reports new data.
fixture=ROOT.parent/'private'/'fixture-state'/'phase'
def setphase(name):
    tmp=fixture.with_suffix('.tmp');tmp.write_text(name);tmp.chmod(0o644);tmp.replace(fixture)
def snapshot(info):
    did=info['device_id'];now=int(time.time())
    c=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
    h={k:api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':did,'key':k,'start_time':now-600,'end_time':now+2}) for k in info['expected']}
    return sorted(json.dumps(x,sort_keys=True) for x in c),{k:sorted(json.dumps(x,sort_keys=True) for x in rows) for k,rows in h.items()}
charge,txn=state['P081_CHARGING'],state['P081_TRANSACTION']
setphase('charge_missing');txn['expected']={'state':'SuspendedEV','vehicle_status':'B','controller_status':'B1'}
wait_for('P081_TRANSACTION independent current during charging missing',lambda:current(txn))
wait_for('P081_TRANSACTION independent history during charging missing',lambda:history(txn))
time.sleep(12);before=snapshot(charge);time.sleep(15);assert snapshot(charge)==before and current(charge)
print('PASS P081_CHARGING missing phase no new measurements',flush=True)
setphase('txn_denied');charge['expected']={'power':800.5,'energy':12.345,'frequency':49.99,'voltage_l1':230.2,'voltage_l2':231.3,'voltage_l3':232.4,'current_l1':0.8,'current_l2':1.8,'current_l3':2.8}
wait_for('P081_CHARGING independent current during transaction denied',lambda:current(charge))
wait_for('P081_CHARGING independent history during transaction denied',lambda:history(charge))
time.sleep(12);before=snapshot(txn);time.sleep(15);assert snapshot(txn)==before and current(txn)
print('PASS P081_TRANSACTION authentication denied no new measurements',flush=True)
setphase('recovery')
for task,info in state.items():
    info['expected']=info['recovery']
    wait_for(task+' recovery current through tenant API',lambda:current(info))
    wait_for(task+' recovery history through tenant API',lambda:history(info))
    wait_for(task+' online after recovery',lambda:online(info))
# All device IDs here were created by this run in the fresh, isolated test tenant.
# Official deletion removes the test binding; validate independent discovery reports unbound.
for task,info in state.items():
    api('DELETE','/api/v1/device/'+info['device_id'],tenant)
    wait_for(task+' unbound device discovery',lambda:discovered(info,False),90)
install=read_private('p001-install-evidence.json')
ep='/api/v1/plugin/installs/'+install['id']
api('POST',ep+'/disable',admin,{})
def disabled():
    r=api('GET',ep,admin)
    return r.get('desired')=='disabled' and r.get('state')=='installed'
wait_for('P081_CHARGING normal plugin disable',disabled,90)
print('PASS all expected current/history/online/unbind gates')
