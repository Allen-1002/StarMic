"""Local-only launcher integration. Signed test fixtures, no NAS or actual releases."""
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import hashlib
import io
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import subprocess
import tarfile
import tempfile
import threading
import time
import urllib.request as http

SRC=Path(__file__).resolve().parents[1]
class Local(SimpleHTTPRequestHandler):
    def log_message(self,*args):
        pass

def until(condition,timeout=18):
    deadline=time.monotonic()+timeout
    while time.monotonic()<deadline:
        try:
            if condition():return
        except (OSError,ValueError):
            pass
        time.sleep(.2)
    raise AssertionError('timeout: '+str(condition))

def run(*args):
    subprocess.run(args,check=True,stdout=subprocess.DEVNULL)

def digest(b):
    return hashlib.sha256(b).hexdigest()

def fixture(root,server,version,tvCode,minVersion):
    path=root/'download'/('v'+version)
    path.mkdir(parents=True)
    apk=b'inert bytes '+str(tvCode).encode()
    info=dict(packageName='app.starmic.tv',versionName=version,versionCode=tvCode,size=len(apk),sha256=digest(apk),signature='a'*512)
    assets={'StarMic-TV.apk':apk,'StarMic-TV.json':json.dumps(info).encode()}
    archive=io.BytesIO()
    with tarfile.open(fileobj=archive,mode='w:gz') as tar:
        for k,v in {**assets,'starmic':server}.items():
            item=tarfile.TarInfo(k);item.size=len(v);tar.addfile(item,io.BytesIO(v))
    assets['StarMic-Server-amd64.tar.gz']=archive.getvalue()
    for k,v in assets.items():(path/k).write_bytes(v)
    data=dict(version=version,serverVersion=version,tvVersion=version,tvCode=tvCode,protocol=1,minServer=minVersion,
              binarySha256=digest(server),assets={k:dict(size=len(v),sha256=digest(v)) for k,v in assets.items()})
    b=json.dumps(data).encode()
    (path/'release.json').write_bytes(b)
    run('openssl','pkeyutl','-sign','-rawin','-inkey','key.pem','-in',path/'release.json','-out',path/'release.sig')
    (root/'latest/download').mkdir(parents=True,exist_ok=True)
    (root/'latest/download/release.json').write_bytes(b)

def exercise(root):
    os.chdir(root)
    for path in ['web','stage','deploy']:
        shutil.copytree(SRC/path,path)
    for path in [*SRC.glob('*.go'),SRC/'go.mod',SRC/'go.sum',SRC/'LICENSE',SRC/'THIRD_PARTY_NOTICES.txt']:shutil.copy(path,'.')
    run('openssl','genpkey','-algorithm','Ed25519','-out','key.pem')
    run('openssl','pkey','-in','key.pem','-pubout','-out','deploy/release.pub')
    remote=root/'mock'
    remote.mkdir()
    server=ThreadingHTTPServer(('127.0.0.1',0),lambda *a,**kw:Local(*a,directory=remote,**kw))
    threading.Thread(target=server.serve_forever,daemon=True).start()
    with socket.socket() as s:
        s.bind(('127.0.0.1',0))
        addr='127.0.0.1:'+str(s.getsockname()[1])
    updater=Path('updater.go')
    updater.write_text(updater.read_text().replace('https://github.com/Allen-1002/StarMic/releases/',f'http://127.0.0.1:{server.server_port}/')
       .replace('90*time.Second','2*time.Second').replace('3 * time.Second','200 * time.Millisecond').replace('30*time.Second','100*time.Millisecond'))
    main=Path('main.go')
    import re
    for name,v in [('first','0.6.9'),('target','0.7.0')]:
        main.write_text(re.sub(r'const version = "[^"]+"','const version = "'+v+'"',main.read_text()))
        run('go','build','-o',name,'.')
    pw=secrets.token_urlsafe()
    Path('password').write_text(pw)
    env=dict(os.environ,STARMIC_SUPERVISE='1',STARMIC_RELEASE_DIR=str(root/'slots'),
        STARMIC_UPDATE_DIR=str(root/'updates'),STARMIC_DB=str(root/'test.sqlite'),
        STARMIC_ADMIN_PASSWORD_FILE=str(root/'password'),STARMIC_APK=str(root/'initial.apk'),
        STARMIC_ORIGIN='http://'+addr,STARMIC_ADDR=addr,STARMIC_MA_URL='',STARMIC_DEMO='0',STARMIC_LAN_CIDR='')
    cli=http.build_opener(http.ProxyHandler({}))
    token=''
    def req(name,body=None):
        r=http.Request('http://'+addr+'/api/'+name,None if body is None else json.dumps(body).encode(),
                       headers={'Content-Type':'application/json','Authorization':'Bearer '+token})
        with cli.open(r,timeout=3) as resp:return json.load(resp)
    def admin(name):return req('admin/'+name,{})
    def state():return req('admin/status')['update']
    def start():
        nonlocal token
        if req('admin/bootstrap')['setup']:
            token=req('admin/setup',{'code':pw,'password':'test-'+pw})['token']
        else:
            token=req('admin/login',{'password':'test-'+pw})['token']
        return True
    def newprocess():
        return subprocess.Popen(['./first'],env=env)
    def end(process):
        process.terminate();process.wait(timeout=10)
    def check(phase):
        admin('check');until(lambda:state()['phase']==phase)
    proc=newprocess()
    try:
        until(start)
        fixture(remote,Path('target').read_bytes(),'0.7.0',9,'0.7.0')
        (remote/'download/v0.7.0/release.sig').write_bytes(b'x'*64)
        check('failed')
        assert not (root/'updates/StarMic-TV.json').exists()
        shutil.rmtree(remote/'download/v0.7.0')
        fixture(remote,Path('target').read_bytes(),'0.7.0',9,'0.7.0')
        time.sleep(.3);check('idle')
        assert state()['available'] and not state()['tvAvailable']
        admin('download');until(lambda:state()['phase']=='ready')
        admin('install');admin('cancel');assert state()['phase']=='ready'
        admin('install')
        until(lambda:req('health')['version']=='0.7.0')
        until(lambda:req('tv/update')['versionCode']==9)
        until(start)
        print('Signed check, rejection, cancel, install, compatible TV sync OK')
        end(proc);proc=newprocess()
        until(lambda:req('health')['version']=='0.7.0')
        until(start)
        fixture(remote,b'invalid executable','0.7.1',10,'0.7.1')
        check('idle');admin('download');until(lambda:state()['phase']=='ready')
        admin('install')
        until(lambda:'回退' in (root/'slots/last-result').read_text())
        until(start)
        assert req('health')['version']=='0.7.0' and req('tv/update')['versionCode']==9
        print('Restart, backup, automatic rollback and previous TV retained OK')
        # A TV-only release uses a newer tag with unchanged server version.
        fixture(remote,Path('target').read_bytes(),'0.7.2',11,'0.7.0')
        folder=remote/'download/v0.7.2'
        meta=json.loads((folder/'release.json').read_text())
        meta['serverVersion']='0.7.0'
        (folder/'release.json').write_text(json.dumps(meta))
        run('openssl','pkeyutl','-sign','-rawin','-inkey','key.pem','-in',folder/'release.json','-out',folder/'release.sig')
        shutil.copy(folder/'release.json',remote/'latest/download/release.json')
        check('current')
        assert not state()['available'] and state()['tvVersion']=='0.7.2'
        assert req('tv/update')['versionCode']==11 and req('health')['version']=='0.7.0'
        print('TV-only automatic sync without service restart OK')
    finally:
        end(proc);server.shutdown()
if __name__=='__main__':
    with tempfile.TemporaryDirectory() as d:exercise(Path(d))
