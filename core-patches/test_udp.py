import socket,threading,subprocess,tempfile,os,json,time

def recv(s,n):
 b=b''
 while len(b)<n:
  d=s.recv(n-len(b));assert d;b+=d
 return b
udp=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);udp.bind(('127.0.0.1',0))
def echo():
 d,a=udp.recvfrom(2048);udp.sendto(b'echo:'+d,a)
threading.Thread(target=echo,daemon=True).start()
port=socket.socket();port.bind(('127.0.0.1',0));p=port.getsockname()[1];port.close()
with tempfile.TemporaryDirectory(prefix='sbxudp-') as d:
 path=d+'/s'; cfg={'log':{'level':'error'},'inbounds':[{'type':'socks','tag':'udp-in','listen':'127.0.0.1','listen_port':p}],'outbounds':[{'type':'direct','tag':'direct'}],'experimental':{'v2ray_api':{'listen':'unix:'+path,'stats':{'enabled':True,'inbounds':['udp-in']}}}}
 open(d+'/c','w').write(json.dumps(cfg));proc=subprocess.Popen(['qemu-aarch64','/home/user/core-work/sing-box-localstats-v1','run','-c',d+'/c'],stderr=subprocess.PIPE)
 try:
  for _ in range(100):
   try: c=socket.create_connection(('127.0.0.1',p),timeout=.2);break
   except OSError: time.sleep(.1)
  else:raise Exception('socks timeout')
  c.settimeout(5);c.sendall(b'\x05\x01\x00');assert recv(c,2)==b'\x05\x00';c.sendall(b'\x05\x03\x00\x01\x00\x00\x00\x00\x00\x00');r=recv(c,10);assert r[:4]==b'\x05\x00\x00\x01',r;relay=('127.0.0.1',int.from_bytes(r[8:10],'big'))
  client=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);client.settimeout(5);payload=b'udp-payload';client.sendto(b'\x00\x00\x00\x01\x7f\x00\x00\x01'+udp.getsockname()[1].to_bytes(2,'big')+payload,relay);packet,_=client.recvfrom(4096);assert packet[10:]==b'echo:'+payload,packet
  s=socket.socket(socket.AF_UNIX);s.settimeout(3);s.connect(path);s.sendall(b'GET /stats HTTP/1.0\r\nHost: local\r\n\r\n');data=b''
  while True:
   b=s.recv(4096)
   if not b:break
   data+=b
  vals={x['name']:x['value'] for x in json.loads(data.split(b'\r\n\r\n',1)[1])['stat']};print(vals);assert vals['inbound>>>udp-in>>>traffic>>>uplink']>0 and vals['inbound>>>udp-in>>>traffic>>>downlink']>0;print('UDP PASS')
 finally:proc.terminate();proc.wait(timeout=5);udp.close()
