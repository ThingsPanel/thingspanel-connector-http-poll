from lab_api import *
import uuid
admin,tenant=init()
print('CHECK login',flush=True)
p=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'http-poll'})
print('CHECK plugin-info',flush=True)
cfg={'endpoint':'http://172.31.219.240/measures/current','control_profile':'airgradient-one','device_id_path':'/serialno','interval_seconds':5,'timeout_seconds':5,'fields':[{'key':'co2_ppm','path':'/rco2'}]}
voucher=json.dumps({'poll_config':cfg})
print('CHECK config-built',flush=True)
a=api('POST','/api/v1/service/access',tenant,{'name':'CONTROL-LAB-AIRGRADIENT','service_plugin_id':p['id'],'voucher':voucher})
print('CHECK service-access',flush=True)
dis=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})['list']
assert len(dis)==1
print('CHECK discovery',flush=True)
doc=json.loads("{\"model\":{\"name\":\"CONTROL-LAB-AIRGRADIENT\",\"fields\":[{\"kind\":\"TELEMETRY\",\"identifier\":\"co2_ppm\",\"nameI18n\":{\"default\":\"co2_ppm\"},\"access\":{\"read\":true,\"write\":false,\"observe\":true},\"valueType\":{\"kind\":\"FLOAT\"},\"unit\":\"ppm\"},{\"kind\":\"TELEMETRY\",\"identifier\":\"pm25_ugm3\",\"nameI18n\":{\"default\":\"pm25_ugm3\"},\"access\":{\"read\":true,\"write\":false,\"observe\":true},\"valueType\":{\"kind\":\"FLOAT\"},\"unit\":\"ug/m3\"},{\"kind\":\"TELEMETRY\",\"identifier\":\"temperature_c\",\"nameI18n\":{\"default\":\"temperature_c\"},\"access\":{\"read\":true,\"write\":false,\"observe\":true},\"valueType\":{\"kind\":\"FLOAT\"},\"unit\":\"C\"},{\"kind\":\"TELEMETRY\",\"identifier\":\"humidity_pct\",\"nameI18n\":{\"default\":\"humidity_pct\"},\"access\":{\"read\":true,\"write\":false,\"observe\":true},\"valueType\":{\"kind\":\"FLOAT\"},\"unit\":\"%\"},{\"kind\":\"COMMAND\",\"identifier\":\"set_display_brightness\",\"nameI18n\":{\"default\":\"显示亮度\"},\"access\":{\"read\":false,\"write\":true,\"observe\":false},\"parameters\":{\"schemaVersion\":1,\"items\":[{\"identifier\":\"brightness\",\"nameI18n\":{\"default\":\"亮度 (%)\"},\"valueType\":{\"kind\":\"INT\",\"constraint\":{\"min\":0,\"max\":100}}}]}},{\"kind\":\"COMMAND\",\"identifier\":\"set_led_brightness\",\"nameI18n\":{\"default\":\"LED亮度\"},\"access\":{\"read\":false,\"write\":true,\"observe\":false},\"parameters\":{\"schemaVersion\":1,\"items\":[{\"identifier\":\"brightness\",\"nameI18n\":{\"default\":\"亮度 (%)\"},\"valueType\":{\"kind\":\"INT\",\"constraint\":{\"min\":0,\"max\":100}}}]}}]},\"resources\":{\"profile\":{\"author\":\"ThingsPanel\",\"brand\":\"AirGradient\",\"modelNumber\":\"ONE I-9PSL / I-9PSL-DE (3.0.10+ legacy 3.x only)\",\"tags\":[],\"cover\":\"\",\"version\":\"1.1.0\"},\"webChartConfig\":null,\"appChartConfig\":null}}")
def native(method,path,body=None):
    return api(method,path,tenant,body,headers={'Authorization':'Bearer '+tenant,'Idempotency-Key':str(uuid.uuid4())})
created=native('POST','/api/v2/thing-model-commands/create',doc)
print('CHECK model-created',flush=True)
published=native('POST','/api/v2/thing-model-commands/publish',{'modelID':created['modelID'],'expectedDraftRevision':created['draftRevision'],'expectedResourcesRevision':created['resourcesRevision'],'changelog':'isolated synthetic command fixture'})
print('CHECK model-published',flush=True)
snapshot=native('GET',f"/api/v2/thing-models/{created['modelID']}/versions/{published['publishedRevision']}")
print('CHECK snapshot',flush=True)
config=api('POST','/api/v1/device_config',tenant,{'name':'CONTROL-LAB-AIRGRADIENT','device_type':'1','protocol_type':'MQTT','device_conn_type':'B'})
if isinstance(config,str):config={'id':config}
print('CHECK config-created',flush=True)
conf=api('GET','/api/v1/device_config/'+config['id'],tenant)
print('CHECK config-read',flush=True)
api('PUT','/api/v1/device_config',tenant,{'id':config['id'],'native_thing_model_id':snapshot['modelID'],'native_thing_model_snapshot_id':snapshot['snapshotID'],'native_thing_model_revision':snapshot['publishedRevision'],'native_binding_revision':conf.get('native_binding_revision',0)})
print('CHECK config-bound',flush=True)
result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':a['id'],'device_list':[{'device_name':'CONTROL-LAB-AIRGRADIENT','device_number':dis[0]['device_number'],'device_config_id':config['id'],'protocol_config':dis[0]['protocol_config']}]})
print('CHECK device-bound',flush=True)
if isinstance(result,list) and len(result)==1 and isinstance(result[0],dict) and result[0].get('id'):
    d=result[0]
else:
    d=None
    for _ in range(10):
        res=api('GET','/api/v1/device/list',tenant,query={'name':'CONTROL-LAB-AIRGRADIENT','page':1,'page_size':10})
        rows=res.get('list') if isinstance(res,dict) else res
        hits=[x for x in (rows or []) if isinstance(x,dict) and x.get('name')=='CONTROL-LAB-AIRGRADIENT']
        if len(hits)==1 and hits[0].get('id'):
            d=hits[0];break
        time.sleep(2)
    assert d is not None, 'fixture binding not visible'
save_private('airgradient-fixture.json',{'device_id':d['id']})
print('PASS AirGradient native model and service binding')
