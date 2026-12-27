#!/usr/bin/env python3
"""Build products passed on argv; start only two loopback temporary listeners."""
import json
import os
import socket
import subprocess
import sys
import tempfile
import time
from pathlib import Path
from urllib.parse import urlencode
from urllib.request import urlopen

def port():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1",0))
        return s.getsockname()[1]

def fetch(url, ready=False):
    for i in range(40 if ready else 1):
        try:
            with urlopen(url, timeout=3) as r:
                assert r.status == 200
                return json.load(r)
        except OSError:
            if not ready or i == 39:
                raise
            time.sleep(.125)

connector, mock = sys.argv[1:]
cp, mp = port(), port()
while cp == mp: mp = port()
env = {k:v for k,v in os.environ.items() if not k.startswith(("THINGSPANEL_","TP_PLUGIN_","CONNECTOR_","TP_MQTT_","MQTT_","HTTP_POLL_","MOCK_"))}
env.update(CONNECTOR_SERVICE_IDENTIFIER="http-poll",CONNECTOR_INSTANCE_ID="tp819-local-smoke",CONNECTOR_LISTEN_ADDR=f"127.0.0.1:{cp}",HTTP_POLL_ALLOWED_CIDRS="127.0.0.1/32",MOCK_LISTEN_ADDR=f"127.0.0.1:{mp}")
with tempfile.TemporaryFile() as log:
    processes=[]
    try:
        processes.append(subprocess.Popen([mock], env=env, stdout=log, stderr=log))
        processes.append(subprocess.Popen([connector], env=env, stdout=log, stderr=log))
        assert fetch(f"http://127.0.0.1:{mp}/health",True)["status"]=="ok"
        assert fetch(f"http://127.0.0.1:{cp}/health",True)["serviceIdentifier"]=="http-poll"
        assert "poll_config" in fetch(f"http://127.0.0.1:{cp}/api/v1/form/config")["schema"]["properties"]
        for name,expected in [("ez1",1),("iammeter",1),("pagination",2)]:
            v=json.loads(Path(f"examples/{name}-voucher.json").read_text())
            v["poll_config"]["endpoint"]=v["poll_config"]["endpoint"].replace(":18081",f":{mp}")
            q=urlencode({"voucher":json.dumps(v),"page":1,"page_size":10})
            data=fetch(f"http://127.0.0.1:{cp}/api/v1/plugin/device/list?{q}")
            assert data["code"]==200 and data["data"]["total"]==expected, data
            assert "demo-token" not in str(data)
            print(f"PASS built-binary discovery {name} ({expected})")
        print("PASS built-binary health and form")
        denied=env.copy()
        denied.pop("HTTP_POLL_ALLOWED_CIDRS")
        denied["THINGSPANEL_BACKEND_URL"]="http://127.0.0.1:1"
        result=subprocess.run([connector],env=denied,timeout=3,capture_output=True,text=True)
        assert result.returncode != 0 and "HTTP_POLL_ALLOWED_CIDRS" in result.stderr
        print("PASS managed startup fails closed without operator CIDR")
    finally:
        for p in processes:
            p.terminate()
            try: p.wait(timeout=5)
            except subprocess.TimeoutExpired: p.kill();p.wait()
