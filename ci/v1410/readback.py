#!/usr/bin/env python3
"""Assert actual product API data, not simulator or direct broker reads."""
from lab_api import *
from math import isclose
admin, tenant=init()
state=read_private('p001-bound-ids.json')
assert set(state)=={'T053'}

def equal_number(v,w):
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
# Synthetic fixture only: no device endpoint to mutate, phase file is mounted
# read-only into the isolated simulator and only this runner changes it.
import subprocess
fixture=pathlib.Path(os.environ['TP819_LAB_DIR']).parent/'private'/'fixture'/'phase'
project=os.environ['TP819_PROJECT']
def phase_write(name):
    t=fixture.with_suffix('.tmp')
    t.write_text(name+'\n')
    t.chmod(0o444)
    t.replace(fixture)
def served(name):
    p=subprocess.run(['docker','logs',project+'-simulator'],capture_output=True,text=True,check=True,timeout=15)
    return 'T053_SYNTHETIC_POLL '+name in (p.stdout+'\n'+p.stderr).splitlines()
info=state['T053']
def snapshot(expected):
    rows=api('GET','/api/v1/telemetry/datas/current/'+info['device_id'],tenant)
    selected={r['key']:r for r in rows if r.get('device_id')==info['device_id'] and r.get('ts') is not None}
    assert all(equal_number(selected[k]['value'],v) for k,v in expected.items())
    return {k:selected[k]['ts'] for k in expected}
def poison_absent():
    for key in info['expected']:
        rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':info['device_id'],'key':key,'start_time':int(time.time())-600,'end_time':int(time.time())+2})
        if not isinstance(rows,list) or any(equal_number(r.get('value'),99999) for r in rows):return False
    return True
old_expected=info['expected'].copy()
last=None
for phase in ('stale','future','missing'):
    phase_write(phase)
    wait_for('T053 actual plugin poll '+phase,lambda:served(phase),120)
    time.sleep(8)
    current_ts=snapshot(old_expected)
    if last is None:
        # A baseline poll could have been in flight before phase swap.
        last=current_ts
        time.sleep(8)
        assert snapshot(old_expected)==last
    else:assert current_ts==last
    assert poison_absent()
    print('PASS T053 rejects '+phase+' current timestamp/history unchanged',flush=True)
phase_write('recovery')
wait_for('T053 actual plugin poll recovery',lambda:served('recovery'),120)
info['expected']={'grid_import_power':0,'grid_export_power':250,'import_energy':124,'export_energy':2.3,'phase_voltage_1':231,'phase_voltage_2':232,'phase_voltage_3':230,'phase_current_1':2,'phase_current_2':3,'phase_current_3':4}
wait_for('T053 recovered current values',lambda:current(info))
assert snapshot(info['expected'])!=last
wait_for('T053 recovered history data',lambda:history(info))
wait_for('T053 recovered online state',lambda:online(info))
# All device IDs here were created by this run in the fresh, isolated test tenant.
# Official deletion removes the test binding; validate independent discovery reports unbound.
for task,info in state.items():
    api('DELETE','/api/v1/device/'+info['device_id'],tenant)
    wait_for(task+' unbound device discovery',lambda:discovered(info,False),90)
print('PASS all expected current/history/online/unbind gates')
