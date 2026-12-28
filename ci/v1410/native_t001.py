#!/usr/bin/env python3
"""Native model + supported service-connector onboarding on disposable official platform."""
from lab_api import *
import sys, uuid, hashlib, re
def stage(label, fn):
    print("NATIVE START "+label,flush=True)
    try:
        out=fn()
    except Exception as e:
        # only status/code categories; no request/response secrets
        status=re.search(r'HTTP (\d{3}), code ([0-9]{1,9}|None)$',str(e))
        if status: print("NATIVE FAIL "+label+" HTTP "+status.group(1)+" code "+status.group(2),flush=True)
        else: print("NATIVE FAIL "+label+" "+type(e).__name__,flush=True)
        raise
    print("NATIVE PASS "+label,flush=True)
    return out
def valid_uuid(x):return isinstance(x,str) and bool(uuid.UUID(x))
def digest(x):return isinstance(x,str) and bool(re.fullmatch(r'[0-9a-fA-F]{64}',x))
def main():
    admin,tenant=init()
    state=read_private('p001-bound-ids.json')['T001']
    # Synthetic service/device IDs are from the product's normal APIs only.
    profile=json.loads((pathlib.Path(__file__).parent/'T001-apsystems-ez1.json').read_text())['profiles'][0]
    model=profile['model_draft']
    expected={f['identifier']:(f['unit'],f['access']) for f in model['fields']}
    stage('model-list',lambda:api('GET','/api/v2/thing-models',tenant,query={'page':1,'pageSize':20}))
    def create():
        result=api('POST','/api/v2/thing-model-commands/create',tenant,{'model':model},headers={'Idempotency-Key':'tp819-native-t001-model-create'})
        assert valid_uuid(result['modelID']) and result['draftRevision']>=1
        return result
    created=stage('model-create',create)
    model_id=created['modelID'];draft_rev=created['draftRevision']
    def publish():
        body={'modelID':model_id,'expectedDraftRevision':draft_rev,'changelog':'Synthetic acceptance only; free read-only model'}
        if created.get('resourcesRevision') is not None:body['expectedResourcesRevision']=created['resourcesRevision']
        result=api('POST','/api/v2/thing-model-commands/publish',tenant,body,headers={'Idempotency-Key':'tp819-native-t001-model-publish'})
        assert result['modelID']==model_id and result['publishedRevision']>=1
        return result
    pub=stage('model-publish',publish);rev=pub['publishedRevision']
    def version():
        result=api('GET',f'/api/v2/thing-models/{model_id}/versions/{rev}',tenant)
        assert result['modelID']==model_id and result['publishedRevision']==rev and valid_uuid(result['snapshotID']) and digest(result['checksum'])
        assert {f['identifier']:(f['unit'],f['access']) for f in result['model']['fields']}==expected
        assert all(f['kind']=='TELEMETRY' and f['valueType']['kind']=='NUMBER' for f in result['model']['fields'])
        assert isinstance(result['resources'],dict)
        return result
    snap=stage('published-snapshot-detail',version)
    proof={'synthetic_only':True,'market_exported':False,'market_submitted':False,
       'source_model_id':model_id,'source_snapshot_id':snap['snapshotID'],'source_revision':rev,'source_checksum':snap['checksum'],
       'model':snap['model'],'resources':snap['resources']}
    path=pathlib.Path(os.environ['TP819_EVIDENCE'])/'native-proof.json'
    path.write_text(json.dumps(proof,ensure_ascii=False,indent=2));path.chmod(0o644)
    stage('native-access-list',lambda:api('GET','/api/v2/device-access-templates',tenant,query={'page':1,'pageSize':20}))
    # Public tenant API accepts the existing service device + the actual published native model.
    did=state['device_id']
    def onboard():
        result=api('POST','/api/v1/device/encore-service-access-binding',tenant,{'action':'onboard','deviceId':did,'modelId':model_id,'modelRevision':rev})
        assert result['deviceId']==did and result['modelId']==model_id and result['modelRevision']==rev
        assert result['serviceIdentifier']=='http-poll' and result['instanceId']==state['access_id']
        assert result['configId']==state['config_id'] and valid_uuid(result['templateId'])
        return result
    binding=stage('service-onboard-native-model',onboard)
    template_id=binding['templateId']
    def ref_detail():
        x=api('GET',f'/api/v2/device-access-templates/{template_id}',tenant)
        assert x['id']==template_id
        c=x['configuration'];assert c['model']=={'modelId':model_id,'publishedRevision':rev}
        assert c['access']['serviceInstanceId']==state['access_id']
        assert c['access']['mode']=='service_connector' and c['access']['protocol']=='enterprise-service'
        assert c['access']['parameters']['enterpriseConfigId']==state['config_id']
        return x
    tpl=stage('native-access-detail',ref_detail)
    def validation():
        x=api('POST',f'/api/v2/device-access-templates/{template_id}/validations',tenant,body={})
        # Response contracts may represent unsupported/disabled; no invented ready status.
        assert isinstance(x,dict)
        for k in ('ready','valid','supported','runtimeReady'):
            if k in x and isinstance(x[k],bool):print('NATIVE RESULT validation-'+k+' '+str(x[k]).lower(),flush=True)
        return x
    val=stage('native-access-validation-response',validation)
    def runtime():
        x=api('GET',f'/api/v2/devices/{did}/thing-model',tenant)
        assert x['modelID']==model_id and x['snapshotID']==snap['snapshotID'] and x['checksum']==snap['checksum']
        return x
    runtime_snap=stage('runtime-device-snapshot',runtime)
    # Evidence ONLY, not a deployable marketplace template.
    proof.update({'access_template_id':template_id,'access_mode':tpl['configuration']['access']['mode'],
       'access_state':tpl.get('administrativeState'),'actual_service_instance_matches':True,'runtime_snapshot_matches':True,
       'validation_result':{k:v for k,v in val.items() if k in ('ready','valid','supported','runtimeReady') and isinstance(v,bool)}})
    path.write_text(json.dumps(proof,ensure_ascii=False,indent=2));path.chmod(0o644)
    print('NATIVE PASS evidence-snapshot-not-market-package',flush=True)
if __name__=='__main__':main()
