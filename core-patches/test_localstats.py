import http.server,json,os,socket,socketserver,subprocess,tempfile,threading,time,urllib.request
core='/home/user/core-work/sing-box-localstats-v1'
class H(http.server.BaseHTTPRequestHandler):
 def do_GET(self):
  self.send_response(200);self.end_headers();self.wfile.write(b'local traffic test')
 def log_message(self,*a): pass
class Server(socketserver.TCPServer): allow_reuse_address=True
http=Server(('127.0.0.1',0),H);threading.Thread(target=http.serve_forever,daemon=True).start()
def freeport():
 s=socket.socket();s.bind(('127.0.0.1',0));p=s.getsockname()[1];s.close();return p
def recv(s,n):
 b=b''
 while len(b)<n:
  x=s.recv(n-len(b));assert x;b+=x
 return b
def request(port):
 s=socket.create_connection(('127.0.0.1',port),timeout=5);s.sendall(b'\x05\x01\x00');assert recv(s,2)==b'\x05\x00';s.sendall(b'\x05\x01\x00\x01\x7f\x00\x00\x01'+http.server_address[1].to_bytes(2,'big'));r=recv(s,10);assert r[1]==0,r;s.sendall(b'GET / HTTP/1.0\r\nHost: localhost\r\n\r\n');data=b''
 while True:
  b=s.recv(8192)
  if not b:break
  data+=b
 s.close();assert b'local traffic test' in data

def stats(path):
 s=socket.socket(socket.AF_UNIX);s.settimeout(3);s.connect(path);s.sendall(b'GET /stats HTTP/1.0\r\nHost: local\r\n\r\n');data=b''
 while True:
  b=s.recv(4096)
  if not b:break
  data+=b
 s.close();return json.loads(data.split(b'\r\n\r\n',1)[1])
with tempfile.TemporaryDirectory(prefix='sbx-st-') as d:
 os.chmod(d,0o700); path=d+'/sock'; p1=freeport();p2=freeport()
 cfg={'log':{'level':'error'},'inbounds':[{'type':'socks','tag':'socks-one','listen':'127.0.0.1','listen_port':p1},{'type':'socks','tag':'socks-two','listen':'127.0.0.1','listen_port':p2}], 'outbounds':[{'type':'direct','tag':'direct'}], 'experimental':{'v2ray_api':{'listen':'unix:'+path,'stats':{'enabled':True,'inbounds':['socks-one','socks-two']}}}}
 cfgpath=d+'/config.json';open(cfgpath,'w').write(json.dumps(cfg))
 def run():return subprocess.Popen(['qemu-aarch64',core,'run','-c',cfgpath],stdout=subprocess.PIPE,stderr=subprocess.PIPE)
 def ready(proc):
  for _ in range(100):
   if proc.poll() is not None:raise Exception(proc.communicate())
   try:
    c=socket.create_connection(('127.0.0.1',p1),timeout=.1);c.close();return
   except OSError:time.sleep(.1)
  raise Exception('timeout')
 def stop(proc):
  proc.terminate();proc.wait(timeout=8)
 proc=run()
 try:
  ready(proc);before=stats(path);request(p1);after=stats(path);print('before',before,'after',after)
  m={x['name']:x['value'] for x in after['stat']};assert m['inbound>>>socks-one>>>traffic>>>uplink']>0 and m['inbound>>>socks-one>>>traffic>>>downlink']>0;assert all('socks-two' not in k for k in m)
 finally:stop(proc)
 proc=run()
 try:
  ready(proc);print('after restart',stats(path));request(p2);m={x['name']:x['value'] for x in stats(path)['stat']};assert any('socks-two' in k and v>0 for k,v in m.items());assert all('socks-one' not in k for k in m)
 finally:stop(proc)
 os.chmod(d,0o755);proc=run()
 try:
  ready(proc);assert not os.path.exists(path);request(p1);print('unsafe directory: socks works, statistics unavailable')
 finally:stop(proc)
http.shutdown();print('PASS')
