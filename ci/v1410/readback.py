#!/usr/bin/env python3
"""Assert actual product API data, not simulator or direct broker reads."""
from lab_api import *
from math import isclose
admin, tenant=init()
state=read_private('p001-bound-ids.json')
assert set(state)=={'T039'}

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
# Reject changed stale/error/missing samples and accept an explicit fresh sample on recovery.
# The fixture bind mount is read-only in the simulator; only this isolated host test updates it.
from pathlib import Path
import subprocess,os,re
project=os.environ["TP819_PROJECT"]
ledger=json.loads(subprocess.check_output(["docker","exec","tp-agent-"+project,"cat","/run/agent/state/state.json.activation"]))
cid=ledger["instances"]["http-poll"]["container_id"]
assert re.fullmatch("[0-9a-f]{64}",cid)
def verify_fixture(name,want):
    try:
        seen=subprocess.check_output(["docker","exec",cid,"wget","-qO-","-T","5","http://172.31.219.240:8080/data.json"],timeout=20)
        assert json.loads(seen)==want
    except (subprocess.SubprocessError,ValueError,AssertionError):
        print("FAIL_GATE T039 fixture visibility "+name,flush=True)
        raise
    print("GATE_HTTP T039 fixture-visible "+name,flush=True)
def real_poll_marker(marker):
    log=subprocess.run(["docker","logs",project+"-simulator"],capture_output=True,text=True,timeout=15,check=True)
    return re.search(r"T039_SYNTHETIC_POLL status=[^ ]+ marker="+str(marker)+r"(?:\s|$)",log.stdout+"\n"+log.stderr) is not None
fixture=Path(__file__).resolve().parent/'fixtures'/'T039'
def replace_synthetic_sample(sample):
    # run.sh intentionally uses umask 077, but this exact public synthetic
    # fixture is read by the UID 65534 simulator. Do not relax private files.
    temp=fixture.with_suffix(".tmp")
    temp.write_text(json.dumps(sample))
    temp.chmod(0o644)
    temp.replace(fixture)
    assert (fixture.stat().st_mode & 0o777)==0o644
original=json.loads(fixture.read_text())
info=state['T039']
old=info['expected'].copy()
for name,status in [('stale',2),('error',3),('missing',None)]:
    invalid=dict(original)
    marker=98765+ (status or 4)
    invalid['w']=marker
    if status is None: invalid.pop('hm')
    else: invalid['hm']=status
    replace_synthetic_sample(invalid)
    verify_fixture(name,invalid)
    wait_for("T039 actual plugin poll "+name,lambda:real_poll_marker(marker),120)
    time.sleep(5)
    assert current(info), 'invalid numeric status changed current values'
    now=int(time.time())
    rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':info['device_id'],'key':'active_power','start_time':now-600,'end_time':now+2})
    assert isinstance(rows,list) and not any(equal_number(x.get('value'),marker) for x in rows), 'invalid numeric status entered history'
    print('PASS T039 rejected '+name+' status current/history',flush=True)
recovery=dict(original);recovery['w']=-654
replace_synthetic_sample(recovery)
verify_fixture("recovery",recovery)
wait_for("T039 actual plugin poll recovery",lambda:real_poll_marker(-654),120)
info["expected"]={**old,"active_power":-654}
try:
    wait_for("T039 fresh recovery current values",lambda:current(info),180)
except RuntimeError:
    status=api("GET","/api/v1/device/online/status/"+info["device_id"],tenant)
    got=api("GET","/api/v1/telemetry/datas/current/"+info["device_id"],tenant)
    vals=[x.get("value") for x in got if x.get("key")=="active_power"] if isinstance(got,list) else []
    marker=next((v for v in vals if isinstance(v,(int,float))),None)
    print("DIAG T039 recovery online="+str(status.get("is_online"))+" device_status="+str(status.get("device_status"))+" marker="+str(marker),flush=True)
    raise
wait_for('T039 fresh recovery history data',lambda:history(info))
# All device IDs here were created by this run in the fresh, isolated test tenant.
# Official deletion removes the test binding; validate independent discovery reports unbound.
for task,info in state.items():
    api('DELETE','/api/v1/device/'+info['device_id'],tenant)
    wait_for(task+' unbound device discovery',lambda:discovered(info,False),90)
print('PASS all expected current/history/online/unbind gates')
