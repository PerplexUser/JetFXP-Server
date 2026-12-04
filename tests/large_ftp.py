"""Bounded-memory protocol load checks with deterministic bytes; no public hosts."""
import concurrent.futures,hashlib,io,time
BLOCK=bytes(range(256))*512
class Pattern:
 def __init__(self,length):self.remaining=length
 def read(self,n):
  n=min(n,self.remaining,len(BLOCK));self.remaining-=n;return BLOCK[:n]
def digest(length):
 h=hashlib.sha256()
 while length:
  n=min(length,len(BLOCK));h.update(BLOCK[:n]);length-=n
 return h.hexdigest()
def roundtrip(factory,size,kind):
 expected=digest(size);f=factory(kind);name='large-'+kind+'.bin';f.storbinary('STOR '+name,Pattern(size),blocksize=len(BLOCK));assert f.size(name)==size
 h=hashlib.sha256();received=0
 def accept(b):
  nonlocal received
  h.update(b);received+=len(b)
 f.retrbinary('RETR '+name,accept,blocksize=len(BLOCK));assert received==size and h.hexdigest()==expected
 offset=4*1024**3+128*1024 if size>4*1024**3 else size//2;tail=size-offset
 h=hashlib.sha256();f.retrbinary('RETR '+name,h.update,blocksize=len(BLOCK),rest=offset);assert h.hexdigest()==digest(tail)
 f.delete(name);f.quit();print(f'{kind}: {size} bytes upload/download SHA256={expected}; REST={offset}',flush=True)
def parallel(factory):
 size=1024**3;name='parallel.bin';expected=digest(size);f=factory('FTP');f.storbinary('STOR '+name,Pattern(size),blocksize=len(BLOCK));f.quit()
 def download(i):
  f=factory('FTP');h=hashlib.sha256();f.retrbinary('RETR '+name,h.update,blocksize=len(BLOCK));f.quit();assert h.hexdigest()==expected
 with concurrent.futures.ThreadPoolExecutor(10) as pool:list(pool.map(download,range(10)))
 f=factory('FTP');f.delete(name);f.quit()
