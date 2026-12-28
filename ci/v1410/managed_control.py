from lab_api import *
import uuid
admin,tenant=init()
print('CHECK login',flush=True)
p=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'http-poll'})
print('CHECK plugin-info',flush=True)
cfg={'endpoint':'http://172.31.219.240:8080/json','control_profile':'wled','device_id_path':'/info/mac','interval_seconds':5,'timeout_seconds':5,'fields':[{'key':'on','path':'/state/on'},{'key':'brightness_raw','path':'/state/bri'}]}
voucher=json.dumps({'poll_config':cfg})
print('CHECK config-built',flush=True)
a=api('POST','/api/v1/service/access',tenant,{'name':'CONTROL-LAB-WLED','service_plugin_id':p['id'],'voucher':voucher})
print('CHECK service-access',flush=True)
dis=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})['list']
assert len(dis)==1
print('CHECK discovery',flush=True)
doc={'model':{'name':'CONTROL-LAB-WLED','fields':[{'identifier':'on','kind':'TELEMETRY','nameI18n':{'default':'on'},'access':{'read':True,'write':False,'observe':True},'valueType':{'kind':'BOOL'}},{'identifier':'set_power','kind':'COMMAND','nameI18n':{'default':'Set power'},'access':{'read':False,'write':True,'observe':False},'parameters':{'schemaVersion':1,'items':[{'identifier':'on','nameI18n':{'default':'on'},'valueType':{'kind':'BOOL'}}]}},{'identifier':'set_brightness','kind':'COMMAND','nameI18n':{'default':'Set brightness'},'access':{'read':False,'write':True,'observe':False},'parameters':{'schemaVersion':1,'items':[{'identifier':'brightness','nameI18n':{'default':'brightness'},'valueType':{'kind':'INT','constraint':{'min':1,'max':255}}}]}}]},'resources':{'profile':{'author':'ThingsPanel','brand':'WLED','modelNumber':'Fixture','tags':[],'cover':'','version':'1.1.0'},'webChartConfig':None,'appChartConfig':None}}
def native(method,path,body=None):
    return api(method,path,tenant,body,headers={'Authorization':'Bearer '+tenant,'Idempotency-Key':str(uuid.uuid4())})
created=native('POST','/api/v2/thing-model-commands/create',doc)
print('CHECK model-created',flush=True)
published=native('POST','/api/v2/thing-model-commands/publish',{'modelID':created['modelID'],'expectedDraftRevision':created['draftRevision'],'expectedResourcesRevision':created['resourcesRevision'],'changelog':'isolated synthetic command fixture'})
print('CHECK model-published',flush=True)
snapshot=native('GET',f"/api/v2/thing-models/{created['modelID']}/versions/{published['publishedRevision']}")
print('CHECK snapshot',flush=True)
config=api('POST','/api/v1/device_config',tenant,{'name':'CONTROL-LAB-WLED','device_type':'1','protocol_type':'MQTT','device_conn_type':'B'})
if isinstance(config,str):config={'id':config}
print('CHECK config-created',flush=True)
conf=api('GET','/api/v1/device_config/'+config['id'],tenant)
print('CHECK config-read',flush=True)
api('PUT','/api/v1/device_config',tenant,{'id':config['id'],'native_thing_model_id':snapshot['modelID'],'native_thing_model_snapshot_id':snapshot['snapshotID'],'native_thing_model_revision':snapshot['publishedRevision'],'native_binding_revision':conf.get('native_binding_revision',0)})
print('CHECK config-bound',flush=True)
result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':a['id'],'device_list':[{'device_name':'CONTROL-LAB-WLED','device_number':dis[0]['device_number'],'device_config_id':config['id'],'protocol_config':dis[0]['protocol_config']}]})
print('CHECK device-bound',flush=True)
if isinstance(result,list) and len(result)==1 and isinstance(result[0],dict) and result[0].get('id'):
    d=result[0]
else:
    d=None
    for _ in range(10):
        res=api('GET','/api/v1/device/list',tenant,query={'name':'CONTROL-LAB-WLED','page':1,'page_size':10})
        rows=res.get('list') if isinstance(res,dict) else res
        hits=[x for x in (rows or []) if isinstance(x,dict) and x.get('name')=='CONTROL-LAB-WLED']
        if len(hits)==1 and hits[0].get('id'):
            d=hits[0];break
        time.sleep(2)
    assert d is not None, 'fixture binding not visible'
save_private('command-fixture.json',{'device_id':d['id']})
print('PASS actual native model published and WLED synthetic service binding')
