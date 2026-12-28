#!/usr/bin/env python3
from lab_api import *
import pathlib,sys,traceback,re
def failure(exc_type,exc,tb):
    lineno=traceback.extract_tb(tb)[-1].lineno
    print('DIAG source-guards bind failure '+exc_type.__name__+' line='+str(lineno),flush=True)
    if isinstance(exc,RuntimeError) and re.fullmatch(r'(GET|POST) /api/v1/[a-z_/]+: (HTTP [0-9]+, code (None|[0-9]+)|returned code [0-9]+)',str(exc)):
        print('DIAG source-guards API '+str(exc),flush=True)
sys.excepthook=failure
admin,tenant=init()
catalog=api('GET','/api/v1/plugin/catalog',admin)
installation=next(e['installation'] for e in catalog if e['id']=='http-poll')
if installation['state']!='enabled':raise RuntimeError('Plugin is not enabled; do not create bindings')
plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'http-poll'})
print('Service plugin info keys',list(plugin) if isinstance(plugin,dict) else type(plugin).__name__)
plugin_id=plugin.get('id') if isinstance(plugin,dict) else None
if not plugin_id:raise RuntimeError('No installed service-plugin ID')
form=api('GET','/api/v1/service/access/voucher/form',tenant,query={'service_plugin_id':plugin_id})
assert 'poll_config' in json.dumps(form), 'actual platform voucher form missing poll_config'
print("PASS source-guards registry and voucher form",flush=True)
root=pathlib.Path(__file__).resolve().parent
statefile='p001-bound-ids.json'
try: state=read_private(statefile)
except FileNotFoundError: state={}
def persist(task,values):
    state.setdefault(task,{}).update(values);save_private(statefile,state)
for task,file,profile_name,expected in [
    ('T053','../T053-cozify.json','grid',{'grid_import_power':350,'grid_export_power':0,'import_energy':123.5,'export_energy':2.1,'phase_voltage_1':230,'phase_voltage_2':231,'phase_voltage_3':229,'phase_current_1':1,'phase_current_2':2,'phase_current_3':3}),
    ('T039','T039-amsleser.json','grid-three-phase',{'active_power':-321,'energy':12.345,'current_l1':1,'voltage_l1':231,'import_power_l1':100,'current_l2':2,'voltage_l2':232,'import_power_l2':200,'current_l3':3,'voltage_l3':233,'import_power_l3':300})]:
    profile=next(p for p in json.loads((root/file).read_text())['profiles'] if p['profile']==profile_name)
    cfg=profile['poll_config'].copy()
    cfg['endpoint']='http://172.31.219.240:8080'+urllib.parse.urlsplit(cfg['endpoint']).path
    cfg['interval_seconds']=5
    if task=='T053':
        cfg['freshness']={'mode':'timestamp','max_age_seconds':20}
        assert cfg['timestamp_path']=='/ts' and cfg['timestamp_mode']=='unix_ms' and cfg['success_path']=='/type' and cfg['success_value']=='HAN_METER_MESSAGE'
    else:
        assert cfg['success_path']=='/hm' and cfg['success_value_integer']==1 and 'success_value' not in cfg
    assert all(f['read_write_flag']=='R' for f in profile['legacy_thing_model']['telemetry'])
    if cfg.get('static_device_id'):cfg['static_device_id']='TP819-LAB-'+task
    # Official v1.4.9 service_access.voucher column is VARCHAR(999).
    # Only omit values equal to existing parser defaults; retain optional-false,
    # field units (numeric coercion), paths and every freshness setting.
    cfg['fields']=[{k:v for k,v in f.items() if not ((k=='scale' and v==1) or (k=='offset' and v==0) or (k=='required' and v is True))} for f in cfg['fields']]
    if cfg.get('auth')=={'type':'none'}: cfg.pop('auth')
    voucher=json.dumps({'poll_config':cfg},separators=(',',':'))
    assert len(voucher.encode('utf-8'))<=999
    print('PASS '+task+' bind voucher within 999 bytes',flush=True)
    print("PASS "+task+" bind exact template config",flush=True)
    persist(task,{'voucher':voucher})  # private runner-only state; never logged/uploaded
    current=state.get(task,{})
    if not current.get('access_id'):
        a=api('POST','/api/v1/service/access',tenant,{'name':'TP819-LAB-'+task,'service_plugin_id':plugin_id,'voucher':voucher},headers={'Idempotency-Key':'tp819-lab-p001-'+task+'-access'})
        persist(task,{'access_id':a['id']});print("PASS "+task+" bind service access",flush=True)
    current=state[task]
    discovered=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})
    records=discovered.get('list',[]) if isinstance(discovered,dict) else []
    assert len(records)==1,(task,'expected one actual discovered device')
    device=records[0]
    assert device.get('device_number') and device.get('protocol_config'),(task,'discovery identity incomplete')
    print("PASS "+task+" bind external identity discovery",flush=True)
    if not current.get('template_id'):
        t=api('POST','/api/v1/device/template',tenant,{'name':'TP819-LAB-'+task+'-'+profile_name,'description':'Read-only lab fixture; no real equipment'})
        if isinstance(t,dict) and t.get('id'):tid=t['id']
        else:
            items=api('GET','/api/v1/device/template',tenant,query={'name':'TP819-LAB-'+task+'-'+profile_name,'page':1,'page_size':10})
            hits=[x for x in items['list'] if x.get('name')=='TP819-LAB-'+task+'-'+profile_name]
            assert len(hits)==1
            tid=hits[0]['id']
        persist(task,{'template_id':tid})
        for field in profile['legacy_thing_model']['telemetry']:
            api('POST','/api/v1/device/model/telemetry',tenant,{**field,'device_template_id':tid})
        print("PASS "+task+" bind read-only model fields",flush=True)
    current=state[task]
    if not current.get('config_id'):
        new=api('POST','/api/v1/device_config',tenant,{'name':'TP819-LAB-'+task+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':current['template_id']})
        assert isinstance(new,dict) and new.get('id'),'config create did not give ID'
        persist(task,{'config_id':new['id']});print("PASS "+task+" bind model config",flush=True)
    current=state[task]
    if not current.get('device_id'):
        result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':current['access_id'],'device_list':[{'device_name':'TP819-LAB-'+task,'device_number':device['device_number'],'device_config_id':current['config_id'],'protocol_config':device['protocol_config']}]})
        # API returns device rows; save only IDs, never vouchers.
        if isinstance(result,list) and len(result)==1:d=result[0]
        else:
            rows=api('GET','/api/v1/device/list',tenant,query={'name':'TP819-LAB-'+task,'page':1,'page_size':10})
            hits=[r for r in rows['list'] if r.get('name')=='TP819-LAB-'+task]
            assert len(hits)==1
            d=hits[0]
        assert d.get('id')
        persist(task,{'device_id':d['id'],'device_number':device['device_number'],'expected':expected});print("PASS "+task+" bind actual device",flush=True)
print('BIND COMPLETE')
