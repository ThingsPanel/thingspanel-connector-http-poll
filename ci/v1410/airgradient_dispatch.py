from lab_api import *
import subprocess
admin,tenant=init()
device=read_private('airgradient-fixture.json')['device_id']
def fixture():
    out=subprocess.check_output(['docker','exec',os.environ['TP819_PROJECT']+'-simulator','wget','-qO-','http://127.0.0.1/fixture-state'])
    return json.loads(out)
assert fixture()=={'display':80,'led':80,'writes':0}
time.sleep(75)
def execute(method,v,key):
    body={'device_id':device,'identify':method,'value':json.dumps({'brightness':v}), 'idempotency_key':key,'ack_timeout_seconds':30,'expires_at':int((time.time()+90)*1000)}
    mid=api('POST','/api/v1/command/datas/pub',tenant,body)['message_id']
    for _ in range(50):
        status=api('GET','/api/v1/command/datas/status/'+mid,tenant)
        if status.get('status')=='device_reported_success': break
        if status.get('status') in ('failed','device_reported_failure','expired','cancelled'): raise RuntimeError('isolated command failed: '+status['status'])
        time.sleep(1)
    else: raise RuntimeError('isolated command receipt timed out')
    return body,mid
body,mid=execute('set_display_brightness',35,'ag-display-once')
assert fixture()=={'display':35,'led':80,'writes':1}
assert api('POST','/api/v1/command/datas/pub',tenant,body)['message_id']==mid
assert fixture()['writes']==1
print('PASS AirGradient display brightness readback and duplicate fence')
time.sleep(3)
execute('set_led_brightness',50,'ag-led-once')
assert fixture()=={'display':35,'led':50,'writes':2}
print('PASS AirGradient LED brightness readback and actual platform ACK')
