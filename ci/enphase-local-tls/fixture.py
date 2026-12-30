import json,ssl,sys,time
from http.server import ThreadingHTTPServer,BaseHTTPRequestHandler
class H(BaseHTTPRequestHandler):
 def do_GET(self):
  if self.path=='/health': self.send_response(200);self.end_headers();return
  expected='Bearer SYNTHETIC-ONLY'
  if self.headers.get('Authorization')!=expected:
   self.send_error(403);return
  if self.path=='/api/v1/production':result={'wattHoursToday':123,'wattHoursSevenDays':456,'wattHoursLifetime':789,'wattsNow':0}
  elif self.path=='/api/v1/production/inverters':result=[{'serialNumber':'SYNTHETIC-INV','lastReportDate':int(time.time()),'lastReportWatts':12,'maxReportWatts':34}]
  else:self.send_error(404);return
  print('AUTHORIZED_SYNTHETIC_HTTP',self.path,flush=True)
  raw=json.dumps(result).encode();self.send_response(200);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(raw)));self.end_headers();self.wfile.write(raw)
s=ThreadingHTTPServer(('0.0.0.0',443),H);ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER);ctx.load_cert_chain('/lab/fixture.pem','/lab/fixture.key');s.socket=ctx.wrap_socket(s.socket,server_side=True);s.serve_forever()
