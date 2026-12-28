#!/usr/bin/env python3
"""Assert actual product API data, not simulator or direct broker reads."""
from lab_api import *
from math import isclose
admin, tenant=init()
state=read_private('p001-bound-ids.json')
assert set(state)=={'T053','T039'}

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
# Only fixture files in the disposable runner change. The simulator mounts
# them read-only. Each invalid sample carries distinct poisoned telemetry.
import subprocess
fixture=pathlib.Path(os.environ['TP819_LAB_DIR']).parent/'private'/'fixture'
project=os.environ['TP819_PROJECT']
def replace(name, data):
    p=fixture/name
    temp=p.with_suffix('.tmp')
    temp.write_text(data)
    temp.chmod(0o444)
    temp.replace(p)
def served(line):
    p=subprocess.run(['docker','logs',project+'-simulator'],capture_output=True,text=True,check=True,timeout=15)
    return line in (p.stdout+'\n'+p.stderr).splitlines()
def snapshot(info):
    rows=api('GET','/api/v1/telemetry/datas/current/'+info['device_id'],tenant)
    selected={r['key']:r for r in rows if r.get('device_id')==info['device_id'] and r.get('ts') is not None}
    assert all(equal_number(selected[k]['value'],v) for k,v in info['expected'].items())
    return {k:selected[k]['ts'] for k in info['expected']}
def poison_absent(info, markers):
    for key in info['expected']:
        now=int(time.time())
        rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':info['device_id'],'key':key,'start_time':now-1200,'end_time':now+1200})
        if not isinstance(rows,list) or any(equal_number(r.get('value'),m) for r in rows for m in markers): return False
    return True

def negative(info, task, name, line, markers, last):
    wait_for(task+' actual plugin poll '+name,lambda:served(line),120)
    # Give the rejected sample a full polling interval to reach the product
    # if the guard were defective. Never infer acceptance from the simulator.
    time.sleep(8)
    now=snapshot(info)
    if last is None:
        # A baseline request could have been in flight at phase transition.
        time.sleep(8)
        assert snapshot(info)==now
    else: assert now==last
    assert poison_absent(info,markers)
    print('PASS '+task+' rejects '+name+' current timestamp/history unchanged',flush=True)
    return now

info=state['T053']
last=None
for phase in ('stale','future','missing','status'):
    replace('phase',phase+'\n')
    last=negative(info,'T053',phase,'T053_SYNTHETIC_POLL '+phase,[99999],last)
replace('phase','recovery\n')
wait_for('T053 actual plugin poll recovery',lambda:served('T053_SYNTHETIC_POLL recovery'),120)
info['expected']={'grid_import_power':0,'grid_export_power':250,'import_energy':124,'export_energy':2.3,'phase_voltage_1':231,'phase_voltage_2':232,'phase_voltage_3':230,'phase_current_1':2,'phase_current_2':3,'phase_current_3':4}
wait_for('T053 recovered current values',lambda:current(info))
assert snapshot(info)!=last
wait_for('T053 recovered history data',lambda:history(info))
wait_for('T053 recovered online state',lambda:online(info))

info=state['T039']
original=json.loads((fixture/'T039').read_text())
last=None
for n,(name,status) in enumerate([('stale',2),('error',3),('missing',None),('wrong-string','1'),('wrong-bool',True),('wrong-fraction',1.0),('null',None)]):
    invalid=dict(original)
    marker=98765+n
    invalid['w']=marker
    if name=='missing': invalid.pop('hm')
    else: invalid['hm']=status
    replace('T039',json.dumps(invalid))
    last=negative(info,'T039',name,'T039_SYNTHETIC_POLL '+str(marker),[marker],last)
recovery=dict(original); recovery['w']=-654
replace('T039',json.dumps(recovery))
wait_for('T039 actual plugin poll recovery',lambda:served('T039_SYNTHETIC_POLL -654'),120)
info['expected']={**info['expected'],'active_power':-654}
wait_for('T039 recovered current values',lambda:current(info))
assert snapshot(info)!=last
wait_for('T039 recovered history data',lambda:history(info))
wait_for('T039 recovered online state',lambda:online(info))

for task, info in state.items():
    api('DELETE','/api/v1/device/'+info['device_id'],tenant)
    wait_for(task+' unbound device discovery',lambda:discovered(info,False),90)
print('PASS all expected source-guard current/history/online/unbind gates')
