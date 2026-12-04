"""Controlled local protocol tests. No external hosts or real credentials."""
import base64,ftplib,hashlib,io,json,os,pathlib,socket,ssl,struct,subprocess,sys,tempfile,time,uuid
ROOT=pathlib.Path(__file__).resolve().parents[1]
ENGINE=pathlib.Path(sys.argv[1]) if len(sys.argv)>1 else ROOT/'artifacts/jetfxp-server'
FIXTURE=pathlib.Path(sys.argv[2]) if len(sys.argv)>2 else None
PASS='Synthetic integration password 2026!'
def freeport(family=socket.AF_INET):
 with socket.socket(family) as s:s.bind(('::1' if family==socket.AF_INET6 else '127.0.0.1',0));return s.getsockname()[1]
class ReuseTLS(ftplib.FTP_TLS):
 def ntransfercmd(self,cmd,rest=None):
  conn,size=ftplib.FTP.ntransfercmd(self,cmd,rest)
  if self._prot_p:conn=self.context.wrap_socket(conn,server_hostname=self.host,session=self.sock.session)
  return conn,size
class ImplicitTLS(ReuseTLS):
 def connect(self,host='',port=0,timeout=-999,source_address=None):
  self.host=host;self.port=port;self.sock=socket.create_connection((host,port),timeout=10);self.af=self.sock.family
  self.sock=self.context.wrap_socket(self.sock,server_hostname=host);self.file=self.sock.makefile('r',encoding=self.encoding);self.welcome=self.getresp();return self.welcome
results=[]
def check(name,fn):
 started=time.monotonic()
 try:fn();results.append({'test':name,'status':'PASS','seconds':round(time.monotonic()-started,3)});print('PASS',name,flush=True)
 except Exception as e:results.append({'test':name,'status':'FAIL','error':str(e)});print('FAIL',name,repr(e),flush=True);raise
with tempfile.TemporaryDirectory(prefix='jetfxp-tests-') as tmp:
 d=pathlib.Path(tmp);share=d/'share';share.mkdir();data=d/'data'
 proc=None if FIXTURE else subprocess.Popen([str(ENGINE),'--data',str(data)],stdout=subprocess.PIPE,stderr=open(d/'stderr.log','w'))
 def ipc(method,payload=None):
  global proc
  if FIXTURE and method=='Start':
   proc=subprocess.Popen([str(FIXTURE),'--data',str(data),'--ready',str(d/'ready')],stdout=subprocess.PIPE,stderr=open(d/'stderr.log','w'))
   for _ in range(150):
    if (d/'ready').exists():return None
    if proc.poll() is not None:raise RuntimeError((d/'stderr.log').read_text())
    time.sleep(.1)
   raise TimeoutError('TCP test host did not start')
  if FIXTURE and method=='Stop':
   proc.terminate();proc.wait(timeout=20);assert proc.returncode==0,(d/'stderr.log').read_text();return None
  if FIXTURE and method=='GetStatus':
   assert proc.poll()==0
   return {'state':'Stopped'} # Confirmed by test host's successful graceful-stop exit, not IPC.
  rid=str(uuid.uuid4());b=json.dumps({'version':1,'id':rid,'method':method,'payload':payload or {}}).encode()
  if FIXTURE:
   completed=subprocess.run([str(ENGINE),'--data',str(data),'--command'],input=b,stdout=subprocess.PIPE,stderr=subprocess.PIPE,check=True)
   r=json.loads(completed.stdout)
   if 'error' in r:raise RuntimeError(r['error']['message'])
   return r.get('result')
  if os.name=='nt':
   instance=json.loads((data/'connection.json').read_text())['instanceId']
   stream=open(r'\\.\pipe\JetFXP-Server.'+instance+'.v1','r+b',buffering=0)
  else:
   sock=socket.socket(socket.AF_UNIX);sock.settimeout(30);sock.connect(str(data/'admin.sock'));stream=sock.makefile('rwb',buffering=0)
  with stream as s:
   s.write(struct.pack('<I',len(b))+b)
   def exact(n):
    b=b''
    while len(b)<n:
     x=s.read(n-len(b))
     if not x:raise EOFError()
     b+=x
    return b
   n=struct.unpack('<I',exact(4))[0];r=json.loads(exact(n));assert r['id']==rid
   if 'error' in r:raise RuntimeError(r['error']['message'])
   return r.get('result')
 try:
  for _ in range(100):
   if FIXTURE or (data/('connection.json' if os.name=='nt' else 'admin.sock')).exists():break
   if proc.poll() is not None:raise RuntimeError((d/'stderr.log').read_text())
   time.sleep(.1)
  c=ipc('GetConfig');ports=[freeport() for _ in range(3)];ftpport,ftpsport,sftpport=ports
  tls=ipc('GenerateIdentity',{'kind':'TLS','names':['localhost','127.0.0.1','::1']});ssh=ipc('GenerateIdentity',{'kind':'SSH'})
  c.update(setupCompleted=True,tlsIdentity=tls['id'],sshIdentity=ssh['id'])
  c['listeners']=[{'type':'Ftp','port':ftpport,'bind':['127.0.0.1','::1'],'enabled':True,'tlsMode':'Optional'},{'type':'FtpsImplicit','port':ftpsport,'bind':['127.0.0.1','::1'],'enabled':True,'tlsMode':'Required'},{'type':'Sftp','port':sftpport,'bind':['127.0.0.1','::1'],'enabled':True,'tlsMode':'Required'}]
  uid=str(uuid.uuid4());rights={x:'Allow' for x in ['list','traverse','read','write','overwrite','append','rename','delete','createDirectory','removeDirectory','setTimestamps']}
  user={'id':uid,'login':'test','displayName':'Synthetic test','enabled':True,'guest':False,'authMode':'Password','publicKeys':[],'groupId':'','mounts':[{'virtualPath':'/','physicalRoot':str(share)}],'rules':[{'path':'/','inherit':True,'rights':rights}],'protocols':['Ftp','Ftps','Sftp'],'fxp':False,'maxSessions':0,'rateKiB':0,'quotaMiB':0,'ipAccess':{'allow':[],'deny':[]}}
  if os.environ.get('JETFXP_LARGE_GIB'):
   c['limits'].update(maxSessions=24,perIP=24,perUser=24,maxTransfers=12)
  c['users']=[user];c=ipc('ApplyConfig',{'config':c,'expectedRevision':c['revision'],'restart':False,'passwords':{uid:PASS}});ipc('Start')
  payload=bytes(range(256))*4096;digest=hashlib.sha256(payload).hexdigest()
  def transfer(kind,host='127.0.0.1',active=False,version=None):
   if kind=='FTP':f=ftplib.FTP(timeout=10)
   else:
    ctx=ssl.create_default_context();cert=d/'cert.pem';cert.write_text(tls['public']);ctx.load_verify_locations(str(cert));ctx.minimum_version=version or ssl.TLSVersion.TLSv1_2;ctx.maximum_version=version or ssl.TLSVersion.TLSv1_3
    f=(ImplicitTLS if kind=='Implicit' else ReuseTLS)(context=ctx,timeout=10)
   f.connect(host,ftpsport if kind=='Implicit' else ftpport);f.login('test',PASS)
   if kind!='FTP':f.prot_p()
   f.set_pasv(not active);f.nlst() # Empty protected listings must still complete a TLS handshake.
   name=f'{kind}-{host.replace(":","_")}-{active}-{version}.part';f.storbinary('STOR '+name,io.BytesIO(payload));out=io.BytesIO();f.retrbinary('RETR '+name,out.write);assert hashlib.sha256(out.getvalue()).hexdigest()==digest
   f.rename(name,name+'.done');assert f.size(name+'.done')==len(payload);assert any(name+'.done' in x for x in f.nlst());f.delete(name+'.done');f.quit()
  check('FTP IPv4 passive',lambda:transfer('FTP'));check('FTP IPv4 active PORT',lambda:transfer('FTP',active=True));check('FTP IPv6 EPSV',lambda:transfer('FTP','::1'));check('FTP IPv6 EPRT',lambda:transfer('FTP','::1',True))
  check('Explicit FTPS TLS 1.2',lambda:transfer('Explicit',version=ssl.TLSVersion.TLSv1_2));check('Explicit FTPS TLS 1.3',lambda:transfer('Explicit',version=ssl.TLSVersion.TLSv1_3));check('Implicit FTPS TLS 1.2',lambda:transfer('Implicit',version=ssl.TLSVersion.TLSv1_2));check('Implicit FTPS IPv6 TLS 1.3',lambda:transfer('Implicit','::1',version=ssl.TLSVersion.TLSv1_3))
  def negative():
   f=ftplib.FTP();f.connect('127.0.0.1',ftpport);f.login('test',PASS)
   for command in ['CWD /../../etc','RETR /file:stream','PORT 127,0,0,1,0,22','PORT 192,168,42,9,195,80']:
    try:f.sendcmd(command)
    except ftplib.error_perm:pass
    else:raise AssertionError('accepted '+command)
   f.quit()
  check('FTP traversal and bounce rejection',negative)
  def resume():
   f=ftplib.FTP();f.connect('127.0.0.1',ftpport);f.login('test',PASS);f.storbinary('STOR resume.part',io.BytesIO(b'abc'));f.storbinary('APPE resume.part',io.BytesIO(b'def'));out=io.BytesIO();f.retrbinary('RETR resume.part',out.write,rest=2);assert out.getvalue()==b'cdef';f.sendcmd('OPTS HASH SHA-256');assert hashlib.sha256(b'abcdef').hexdigest() in f.sendcmd('HASH resume.part');f.delete('resume.part');f.quit()
  check('Resume, append and SHA-256',resume)
  def factory(kind):
   if kind=='FTP':f=ftplib.FTP(timeout=120)
   else:
    ctx=ssl.create_default_context(cafile=str(d/'cert.pem'))
    f=(ImplicitTLS if kind=='Implicit' else ReuseTLS)(context=ctx,timeout=120)
   f.connect('127.0.0.1',ftpsport if kind=='Implicit' else ftpport);f.login('test',PASS)
   if kind!='FTP':f.prot_p()
   return f
  def strict_tls():
   for command in ['PROT C','CCC']:
    f=factory('Explicit')
    try:f.sendcmd(command)
    except ftplib.error_perm:pass
    else:raise AssertionError('accepted '+command)
    f.close()
   ctx=ssl.create_default_context(cafile=str(d/'cert.pem'));f=ftplib.FTP_TLS(context=ctx,timeout=10);f.connect('127.0.0.1',ftpport);f.login('test',PASS);f.prot_p()
   try:f.nlst()
   except (ssl.SSLError,ftplib.Error,EOFError,OSError):pass
   else:raise AssertionError('unbound data TLS accepted')
   finally:f.close()
  check('FTPS PROT C, CCC and unbound data rejection',strict_tls)
  def ascii_roundtrip():
   f=factory('FTP');f.storlines('STOR ascii.txt',io.BytesIO(b'first\r\nsecond\r\n'));rows=[];f.retrlines('RETR ascii.txt',rows.append);assert rows==['first','second'];f.delete('ascii.txt');f.quit()
  check('TYPE A CRLF round trip',ascii_roundtrip)
  if os.environ.get('JETFXP_LARGE_GIB'):
   from large_ftp import roundtrip,parallel
   size=int(os.environ['JETFXP_LARGE_GIB'])*1024**3
   for kind in ['FTP','Explicit','Implicit']:check(kind+' 5-GiB round trip and 64-bit REST',lambda kind=kind:roundtrip(factory,size,kind))
   check('Ten concurrent 1-GiB downloads',lambda:parallel(factory))
   probe=os.environ['JETFXP_SFTP_PROBE']
   def sftp_large():
    args={'host':'127.0.0.1','password':PASS,'sftpPort':sftpport,'sshFingerprint':ssh['fingerprint'],'size':size}
    result=subprocess.run([probe],input=json.dumps(args).encode(),stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=360)
    print(result.stdout.decode(),flush=True);assert result.returncode==0,'SFTP probe failed'
   check('SFTP 5-GiB interruption/resume, append and 64-bit offsets',sftp_large)
  # Native Go SFTP integration is tested separately; these coordinates also support external adapters.
  if os.environ.get('JETFXP_COMPAT_COMMAND'):
   command=json.loads(os.environ['JETFXP_COMPAT_COMMAND'])
   details={'host':'127.0.0.1','password':PASS,'ftpPort':ftpport,'implicitPort':ftpsport,'sftpPort':sftpport,'sshFingerprint':ssh['fingerprint'],'tlsFingerprint':tls['fingerprint']}
   def compatibility():
    result=subprocess.run(command,input=json.dumps(details).encode(),stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=240)
    print(result.stdout.decode(),flush=True)
    for log in (data/'logs').glob('*.jsonl'):
     for line in log.read_text().splitlines():
      if 'DataTLSRejected' in line:print(line,flush=True)
    assert result.returncode==0,'JetFXP adapter compatibility failed'
   check('Unchanged JetFXP 1.0.3 adapters',compatibility)
  ipc('Stop');assert ipc('GetStatus')['state']=='Stopped';check('Clean stop',lambda:None)
 finally:
  if proc is not None and proc.poll() is None:proc.terminate();proc.wait(timeout=20)
  report=ROOT/'docs/evidence/v1.0.0/python-protocols.json';report.parent.mkdir(exist_ok=True,parents=True);report.write_text(json.dumps({'platform':sys.platform,'host':'TCP fixture (no administration IPC)' if FIXTURE else 'production engine','tests':results},indent=2))
