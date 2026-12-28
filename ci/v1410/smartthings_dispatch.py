from lab_api import *
import subprocess
admin,tenant=init()
device=read_private('smartthings-fixture.json')['device_id']
def fixture():
    out=subprocess.check_output(['docker','exec',os.environ['TP819_PROJECT']+'-simulator','wget','-qO-','http://127.0.0.1:8080/smartthings-fixture-state'])
    return json.loads(out)
assert fixture()=={'on':False,'writes':0}
time.sleep(75)
def execute(method,v,key):
    body={'device_id':device,'identify':method,'value':json.dumps({'on':v}), 'idempotency_key':key,'ack_timeout_seconds':30,'expires_at':int((time.time()+90)*1000)}
    mid=api('POST','/api/v1/command/datas/pub',tenant,body)['message_id']
    for _ in range(50):
        status=api('GET','/api/v1/command/datas/status/'+mid,tenant)
        if status.get('status')=='device_reported_success': break
        if status.get('status') in ('failed','device_reported_failure','expired','cancelled'): raise RuntimeError('isolated command failed: '+status['status'])
        time.sleep(1)
    else: raise RuntimeError('isolated command receipt timed out')
    return body,mid
body,mid=execute('set_power',True,'st-on-once')
assert fixture()=={'on':True,'writes':1}
assert api('POST','/api/v1/command/datas/pub',tenant,body)['message_id']==mid
assert fixture()['writes']==1
print('PASS SmartThings synthetic switch on, readback and duplicate fence')
time.sleep(3)
execute('set_power',False,'st-off-once')
assert fixture()=={'on':False,'writes':2}
print('PASS SmartThings synthetic switch off and actual platform ACK')
