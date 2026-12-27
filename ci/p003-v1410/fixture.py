"""Synthetic batterX model results, single exact read-only query, alternate profiles."""
import os,json,hashlib
from pathlib import Path
from datetime import datetime

ROOT=Path(__file__).resolve().parent
KINDS=('local-pv','external-pv')
EXPECTED={}
for kind in KINDS:
    base={'grid_power_w':-170,'pv_local_power_w':1000,'battery_power_w':600,'soc_pct':48,'source_logtime':'2026-01-03 11:11:11','pv_total_power_w':1000}
    later={'grid_power_w':0,'pv_local_power_w':800,'battery_power_w':-400,'soc_pct':49,'source_logtime':'2026-01-03 11:11:21','pv_total_power_w':800}
    if kind=='external-pv':
        base.update(pv_external_power_w=300,pv_total_power_w=1300)
        later.update(pv_external_power_w=0)
    EXPECTED[kind]={'baseline':base,'recovery':later}
def profile(kind):
    return next(p for p in json.loads((ROOT/'P003-batterx.json').read_text())['profiles'] if p['profile']==kind)
def voucher_for(kind):
    cfg=profile(kind)['poll_config']
    # Exact fixed path and query, no arbitrary upstream host.
    cfg.update(endpoint='http://172.31.219.240:18081/api.php?get=currentstate',static_device_id='ci-batterx-'+kind,interval_seconds=10)
    return json.dumps({'poll_config':cfg},separators=(',',':'))
def number_for(kind):
    return 'http-'+hashlib.sha256(('http://172.31.219.240:18081/api.php\0\0ci-batterx-'+kind).encode()).hexdigest()[:24]
def model_fields(kind):
    return profile(kind)['legacy_thing_model']['telemetry']
def phase_write(phase):
    assert phase in ('baseline','recovery')
    p=Path(os.environ['TP819_LAB_DIR']).parent/'private'/'fixture'/'state.json'
    tmp=p.with_name('state.tmp');assert p.is_file() and not tmp.exists()
    tmp.write_text(json.dumps({'phase':phase}));tmp.chmod(0o444);tmp.replace(p)
def parse_ts(x):
    if isinstance(x,bool):raise ValueError('invalid timestamp')
    if isinstance(x,(int,float)):return float(x)/1000 if abs(x)>1e11 else float(x)
    try:return parse_ts(float(x))
    except ValueError:
        d=datetime.fromisoformat(x.replace('Z','+00:00'))
        if d.tzinfo is None:raise ValueError('missing timezone')
        return d.timestamp()
