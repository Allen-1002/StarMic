"""Initialize a fresh, private Music Assistant only. No music-service sign-in."""
from pathlib import Path
import os,sys,secrets,json,time,urllib.request as ur,urllib.error as er
os.umask(0o077)
base="http://127.0.0.1:19325"
local=Path("private")
local.mkdir(exist_ok=True,mode=0o700)
def private(path,data):
 with path.open("x",encoding="utf8") as f:f.write(data)
 os.chmod(path,0o600)
def rnd(path):
 f=local/path
 if not f.exists():private(f,secrets.token_urlsafe(23))
 return f.read_text().strip()
def request(path,data=None,token=None):
 h={"Content-Type":"application/json"}
 if token: h["Authorization"]="Bearer "+token
 r=ur.Request(base+path,headers=h,data=None if data==None else json.dumps(data).encode())
 try:
  response=ur.build_opener(ur.ProxyHandler({})).open(r,timeout=45)
  return json.loads(response.read() or b'null')
 except er.HTTPError as e:
  raise RuntimeError("Music Assistant %s %s" %(path,e.code)) from None
def rpc(token,cmd,**args):return request("/api",{"command":cmd,"args":args,"message_id":secrets.token_hex(12)},token)
if __name__=="__main__":
 admin_file=Path("secrets/admin_password")
 if not admin_file.exists():
  private(admin_file,secrets.token_urlsafe(24))
  print("Admin password created in secrets/admin_password")
 if sys.argv[1:]==["--admin-only"]:
  sys.exit(0)
 info=request('/info')
 assert info['server_version']=='2.11.2'
 print("linked MA",info['server_version'])
 if Path("secrets/library_token").exists() and Path("secrets/tv_pin").exists():
  print("Already initialized, no changes")
  sys.exit(0)
 master=local/'ma-first-session'
 if not master.exists():
  result=request('/setup',{'username':'starmic-owner','display_name':'StarMic Owner','password':rnd("owner-password"),'device_name':'StarMic private setup'})
  if result.get('success')!=True:raise RuntimeError("Setup unavailable")
  private(master,result['token'])
 admin=master.read_text().strip()
 if not (local/'onboarded').exists():
  rpc(admin,"config/onboard_complete")
  private(local/'onboarded','yes')
 print("setup confirmed")
 managed=next((v for v in rpc(admin,'auth/users') if v['username']=='starmic'),None)
 if not managed:
  managed=rpc(admin,'auth/user/create',username='starmic',role='user',password=rnd('account-password'),display_name="星麦")
 assert managed['role']=='user'
 cred=Path('secrets/library_token')
 if not cred.exists():
  token=rpc(admin,"auth/token/create",name="StarMic local library",user_id=managed['user_id'])
  assert isinstance(token,str) and len(token)>30
  private(cred,token)
 session=cred.read_text().strip()
 assert rpc(session,'auth/me')['role']=='user'
 print("server token role=user")
 providers=rpc(session,"providers/manifests")
 for d in ("sendspin","qqmusic"):
  entry=next(v for v in providers if v["domain"]==d)
  print(d,entry['stage'])
 pinfile=Path('secrets/tv_pin')
 if not pinfile.exists():private(pinfile,str(10000000+secrets.randbelow(90000000)))
 print('TV PIN ready')
 master.unlink(missing_ok=True)
