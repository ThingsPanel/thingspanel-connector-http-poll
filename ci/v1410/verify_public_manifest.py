"""Anonymous GHCR index and both child digest verification, no credential output."""
import hashlib, json, urllib.parse, urllib.request

repo = 'thingspanel/thingspanel-connector-http-poll'
index_pin = 'sha256:19a12d71a2304f053565dca6bb71601098677d6561a16878e0b1705693279c7b'
expected = {
    'amd64': ('sha256:3b5e608027fb53d5dc68c3e838751742bf941b8e0dda9d30bd68ce1de283c140','sha256:dffd4eaac1ee47b0268441d29ffd5a9dc06c5c2f48b1198c03fb18f57ae74463'),
    'arm64': ('sha256:d8a29b30b744aed2a215ae0b09aca4637719a8fd236d865d16fcef56b287e549','sha256:e1d5e02c59c91551a5df261620cb6e172b9c77c8cf4965342c92924a56525036'),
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
