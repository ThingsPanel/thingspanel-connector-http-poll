"""Read-only exact registry manifest pin verification. No tag resolution or rebuild."""
import json, hashlib, pathlib, urllib.parse, urllib.request, re

pins=json.loads(pathlib.Path(__file__).with_name('pins.json').read_text())
repo='thingspanel/thingspanel-connector-http-poll'
assert pins['version']=='1.1.1' and pins['source']=='00de0512b7ab19ca86ff6e1aec228653853c86d9'
assert pins['image']=='ghcr.io/'+repo+'@'+pins['index_digest']
for key in ('index_digest','amd64','amd64_config','arm64','arm64_config'):
    assert re.fullmatch(r'sha256:[0-9a-f]{64}',pins[key])
query=urllib.parse.urlencode({'scope':f'repository:{repo}:pull','service':'ghcr.io'})
with urllib.request.urlopen('https://ghcr.io/token?'+query,timeout=20) as r:
    token=json.load(r)['token']
accept=', '.join(('application/vnd.oci.image.index.v1+json','application/vnd.docker.distribution.manifest.list.v2+json','application/vnd.oci.image.manifest.v1+json','application/vnd.docker.distribution.manifest.v2+json'))
def manifest(digest):
    request=urllib.request.Request('https://ghcr.io/v2/'+repo+'/manifests/'+digest,headers={'Authorization':'Bearer '+token,'Accept':accept})
    with urllib.request.urlopen(request,timeout=30) as r:
        data=r.read(2**20)
        assert r.headers['Docker-Content-Digest']==digest
    assert 'sha256:'+hashlib.sha256(data).hexdigest()==digest
    return json.loads(data)
index=manifest(pins['index_digest'])
assert sorted((m['platform']['os'],m['platform']['architecture'],m['digest']) for m in index['manifests'])==[('linux','amd64',pins['amd64']),('linux','arm64',pins['arm64'])]
for arch in ('amd64','arm64'):
    assert manifest(pins[arch])['config']['digest']==pins[arch+'_config']
