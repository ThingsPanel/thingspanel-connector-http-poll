from lab_api import *
import uuid
admin,tenant=init()
p=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'http-poll'})
cfg={'endpoint':'http://172.31.219.240:8080/json','control_profile':'wled','device_id_path':'/info/mac','interval_seconds':5,'timeout_seconds':5,'fields':[{'key':'on','path':'/state/on'},{'key':'brightness_raw','path':'/state/bri'}]}
voucher=json.dumps({'poll_config':cfg})
a=api('POST','/api/v1/service/access',tenant,{'name':'CONTROL-LAB-WLED','service_plugin_id':p['id'],'voucher':voucher})
dis=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})['list']
assert len(dis)==1
doc={'model':{'name':'CONTROL-LAB-WLED','fields':[{'identifier':'on','kind':'TELEMETRY','nameI18n':{'default':'on'},'access':{'read':True,'write':False,'observe':True},'valueType':{'kind':'BOOL'}},{'identifier':'set_power','kind':'COMMAND','nameI18n':{'default':'Set power'},'access':{'read':False,'write':True,'observe':False},'parameters':{'schemaVersion':1,'items':[{'identifier':'on','nameI18n':{'default':'on'},'valueType':{'kind':'BOOL'}}]}},{'identifier':'set_brightness','kind':'COMMAND','nameI18n':{'default':'Set brightness'},'access':{'read':False,'write':True,'observe':False},'parameters':{'schemaVersion':1,'items':[{'identifier':'brightness','nameI18n':{'default':'brightness'},'valueType':{'kind':'INT','constraint':{'min':1,'max':255}}}]}}]},'resources':{'profile':{'author':'ThingsPanel','brand':'WLED','modelNumber':'Fixture','tags':[],'cover':'','version':'1.1.0'},'webChartConfig':None,'appChartConfig':None}}
def native(method,path,body=None):
    return api(method,path,tenant,body,headers={'Authorization':'Bearer '+tenant,'Idempotency-Key':str(uuid.uuid4())})
created=native('POST','/api/v2/thing-model-commands/create',doc)
published=native('POST','/api/v2/thing-model-commands/publish',{'modelID':created['modelID'],'expectedDraftRevision':created['draftRevision'],'expectedResourcesRevision':created['resourcesRevision'],'changelog':'isolated synthetic command fixture'})
snapshot=native('GET',f"/api/v2/thing-models/{created['modelID']}/versions/{published['publishedRevision']}")
config=api('POST','/api/v1/device_config',tenant,{'name':'CONTROL-LAB-WLED','device_type':'1','protocol_type':'http-poll','device_conn_type':'A'})
if isinstance(config,str):config={'id':config}
conf=api('GET','/api/v1/device_config/'+config['id'],tenant)
api('PUT','/api/v1/device_config',tenant,{'id':config['id'],'native_thing_model_id':snapshot['modelID'],'native_thing_model_snapshot_id':snapshot['snapshotID'],'native_thing_model_revision':snapshot['publishedRevision'],'native_binding_revision':conf.get('native_binding_revision',0)})
api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':a['id'],'device_list':[{'device_name':'CONTROL-LAB-WLED','device_number':dis[0]['device_number'],'device_config_id':config['id'],'protocol_config':dis[0]['protocol_config']}]})
rows=api('GET','/api/v1/device/list',tenant,query={'name':'CONTROL-LAB-WLED','page':1,'page_size':10})['list'];r=[x for x in rows if x['name']=='CONTROL-LAB-WLED'];assert len(r)==1
save_private('command-fixture.json',{'device_id':r[0]['id']})
print('PASS actual native model published and WLED synthetic service binding')
