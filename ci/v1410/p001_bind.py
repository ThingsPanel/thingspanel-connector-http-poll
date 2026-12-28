#!/usr/bin/env python3
from lab_api import *
import pathlib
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
print('Platform service plugin registry & voucher form OK')
root=pathlib.Path(__file__).resolve().parent
statefile='p001-bound-ids.json'
try: state=read_private(statefile)
except FileNotFoundError: state={}
def persist(task,values):
    state.setdefault(task,{}).update(values);save_private(statefile,state)
# The first Data/grid profile was accepted earlier; test only the remaining 11.
file='T007-iammeter-1p.json'
profiles=json.loads((root/file).read_text())['profiles']
assert len(profiles)==12
baseline=[(-320,123.5,7.1),(450,80.4,12.3),(-670,91.2,14.5)]
recovery=[(0,124.5,7.2),(0,81.4,12.4),(0,92.2,14.6)]
def expected_values(row,role):
    p,e,r=row
    return {'active_power':-p if role=='pv' else p,
            'energy':r if role=='pv' else e,
            'return_energy':e if role=='pv' else r}
for profile in profiles:
    profile_name=profile['profile']
    if profile_name=='Data-ch1-grid':continue
    shape,channel,role=profile_name.split('-')
    ix=int(channel[-1])-1
    task='T007-'+profile_name
    expected=expected_values(baseline[ix],role)
    after=expected_values(recovery[ix],role)
    cfg=profile['poll_config'].copy()
    cfg['endpoint']='http://172.31.219.240:8080'+urllib.parse.urlsplit(cfg['endpoint']).path+'?fixture_shape='+shape
    cfg['interval_seconds']=10
    if cfg.get('static_device_id'):cfg['static_device_id']='TP819-IAMMETER-LAB-'+profile_name
    voucher=json.dumps({'poll_config':cfg},separators=(',',':'))
    persist(task,{'voucher':voucher})  # private runner-only state; never logged/uploaded
    current=state.get(task,{})
    if not current.get('access_id'):
        a=api('POST','/api/v1/service/access',tenant,{'name':'TP819-LAB-'+task,'service_plugin_id':plugin_id,'voucher':voucher},headers={'Idempotency-Key':'tp819-lab-p001-'+task+'-access'})
        persist(task,{'access_id':a['id']});print(task,'Created tenant service access',a['id'])
    current=state[task]
    discovered=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})
    records=discovered.get('list',[]) if isinstance(discovered,dict) else []
    assert len(records)==1,(task,'expected one actual discovered device')
    device=records[0]
    assert device.get('device_number') and device.get('protocol_config'),(task,'discovery identity incomplete')
    print(task,'Actual platform discovered external ID',device['device_number'],'remote ID',json.loads(device['protocol_config']).get('remote_id'))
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
        print(task,'Created actual read-only Thing Model with',len(profile['legacy_thing_model']['telemetry']),'fields',tid)
    current=state[task]
    if not current.get('config_id'):
        new=api('POST','/api/v1/device_config',tenant,{'name':'TP819-LAB-'+task+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':current['template_id']})
        assert isinstance(new,dict) and new.get('id'),'config create did not give ID'
        persist(task,{'config_id':new['id']});print(task,'Created device template/config',new['id'])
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
        persist(task,{'device_id':d['id'],'device_number':device['device_number'],'expected':expected,'after':after});print(task,'Actual platform bound device',d['id'])
print('BIND COMPLETE')
