"""Verify the exact synthetic endpoint from the activated lab container."""
import os,re,subprocess,json,pathlib
ledger=json.loads(subprocess.check_output(['docker','exec','tp-agent-'+os.environ['TP819_PROJECT'],'cat','/run/agent/state/state.json.activation']))
cid=ledger['instances']['http-poll']['container_id'];assert re.fullmatch('[0-9a-f]{64}',cid)
root=pathlib.Path(__file__).resolve().parent
for task,port in [('T039',8080)]:
 payload=subprocess.check_output(['docker','exec',cid,'wget','-qO-','-T','5',f'http://172.31.219.240:{port}/data.json'],timeout=20)
 assert json.loads(payload)==json.loads((root/'fixtures'/task).read_text())
print('PASS isolated synthetic payload reachable from actual active plugin container')
