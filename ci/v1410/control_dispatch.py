from lab_api import *
import subprocess
admin,tenant=init();device=read_private('command-fixture.json')['device_id']
def fixture():
    s=subprocess.check_output(['docker','exec',os.environ['TP819_PROJECT']+'-simulator','wget','-qO-','http://127.0.0.1:8080/fixture-state'])
    return json.loads(s)
assert fixture()=={'on':False,'writes':0,'brightness':100}
# Existing service reconciliation is periodic. Wait for actual fresh owner registration.
time.sleep(75)
body={'device_id':device,'identify':'set_power','value':'{"on":true}', 'idempotency_key':'fixture-power-one','ack_timeout_seconds':30,'expires_at':int((time.time()+90)*1000)}
r=api('POST','/api/v1/command/datas/pub',tenant,body)
mid=r['message_id']
for _ in range(50):
    status=api('GET','/api/v1/command/datas/status/'+mid,tenant)
    if status.get('status')=='device_reported_success':break
    if status.get('status') in ('failed','device_reported_failure','expired','cancelled'):raise RuntimeError('isolated command failed: '+status['status'])
    time.sleep(1)
else:raise RuntimeError('isolated command receipt timed out')
assert fixture()=={'on':True,'writes':1,'brightness':100}
print('PASS broker owner-routed exact command, synthetic WLED POST and readback, actual platform success ACK')
repeat=api('POST','/api/v1/command/datas/pub',tenant,body)
# Exact same body and expiry; API idempotency should return original command.
assert repeat['message_id']==mid
assert fixture()['writes']==1
print('PASS durable API duplicate command ID and no extra fixture write')

# The connector intentionally rate-limits commands to one per endpoint per two seconds.
# A new distinct command is not a retry; wait beyond the production limit.
time.sleep(3)
brightness=api('POST','/api/v1/command/datas/pub',tenant,{'device_id':device,'identify':'set_brightness','value':'{"brightness":155}', 'idempotency_key':'fixture-brightness-one','ack_timeout_seconds':30,'expires_at':int((time.time()+90)*1000)})
for _ in range(50):
    status=api('GET','/api/v1/command/datas/status/'+brightness['message_id'],tenant)
    if status.get('status')=='device_reported_success':break
    if status.get('status') in ('failed','device_reported_failure','expired','cancelled'):raise RuntimeError('isolated brightness command failed: '+status['status'])
    time.sleep(1)
else:raise RuntimeError('isolated brightness command receipt timed out')
assert fixture()=={'on':True,'writes':2,'brightness':155}
print('PASS real CE WLED brightness command and fixture state changed')
