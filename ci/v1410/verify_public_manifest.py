"""Anonymous GHCR index and both child digest verification, no credential output."""
import hashlib, json, urllib.parse, urllib.request

repo = 'thingspanel/thingspanel-connector-http-poll'
index_pin = 'sha256:266edf92fdd7b0104afc40176ef2ff5b7d3c683fee127dd9fbe21eba9aae77ed'
expected = {
    'amd64': ('sha256:bf95223a2ff306dff2bdc051372cda624a3bc8a23c877b182f3f015238a1347c','sha256:8d39861c6c558ccc4b2f45a308a5ebff877abedb209693a746953ef8e9127cf8'),
    'arm64': ('sha256:f95f850d3bb79bdba84fc2bfe6608a60e3c0fbf2b206768c67e8ca511a43783a','sha256:699d0fd800fd0b60a419abe16702ba7f9190b771717ebfa7c5e4af1208974800'),
}
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):
        raise ValueError('unexpected registry redirect')
opener=urllib.request.build_opener(NoRedirect)
query=urllib.parse.urlencode({'service':'ghcr.io','scope':'repository:'+repo+':pull'})
with opener.open('https://ghcr.io/token?'+query,timeout=30) as response:
    token=json.load(response)['token']
def manifest(digest):
    request=urllib.request.Request(f'https://ghcr.io/v2/{repo}/manifests/{digest}',headers={
        'Authorization':'Bearer '+token,
        'Accept': 'application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json',
    })
    with opener.open(request,timeout=30) as response: content=response.read()
    assert 'sha256:'+hashlib.sha256(content).hexdigest()==digest
    return json.loads(content)
index=manifest(index_pin)
for arch,(child,config) in expected.items():
    match=[m for m in index['manifests'] if m.get('platform',{}).get('architecture')==arch and m.get('platform',{}).get('os')=='linux']
    assert len(match)==1 and match[0]['digest']==child
    assert manifest(child)['config']['digest']==config
    print('PASS public linux/'+arch+' child manifest and config pin')
