// Run only with a disposable StarMicUpdate6 AVD and a lower-code emulator build.
// This loopback fixture serves no music or real sessions.
import {createServer} from 'node:http';
import {readFileSync,writeFileSync} from 'node:fs';
import {execFileSync} from 'node:child_process';
import {setTimeout as delay} from 'node:timers/promises';
import {strict as assert} from 'node:assert';
const serial=process.argv[2]||'emulator-5656';
assert.match(serial,/^emulator-\d+$/);
const adb=(...args)=>execFileSync('adb',['-s',serial,...args],{maxBuffer:12*1024*1024});
assert.equal(adb('shell','getprop','ro.boot.qemu.avd_name').toString().trim(),'StarMicUpdate6');
const file=readFileSync('build/StarMic-TV.apk'), release=JSON.parse(readFileSync('build/StarMic-TV.json'));
const apk='app.starmic.tv';
const room={mode:'library',providerLabel:'测试',outputReady:true,version:1,connected:true,paused:true,queue:[],current:null};
const qr={code:'123456',expiresIn:250,joinUrl:'http://127.0.0.1',demoEnabled:false};
const png='iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==';
let checks=0,downloads=0,mode='normal';
const srv=createServer(async(req,res)=>{
 const path=new URL(req.url,'http://localhost').pathname;
 const reply=o=>res.end(JSON.stringify(o));
 if(path==='/api/tv')return reply({...qr,token:'fixture',state:room});
 if(path==='/api/tv/code')return reply(qr);
 if(path==='/api/tv/qr')return res.end(Buffer.from(png,'base64'));
 if(path==='/api/state'){await delay(380);return reply(room)}
 if(path==='/api/tv/audio'){
   res.writeHead(200);res.write('SM01');const t=setInterval(()=>res.write(Buffer.alloc(5)),2000);
   res.on('close',()=>clearInterval(t));return;
 }
 if(path==='/api/tv/update'){
   assert.ok(!req.headers.authorization);++checks;
   console.log('check',checks,mode);
   if(mode==='redirect'){res.writeHead(302,{Location:'/never'});return res.end()}
   if(mode==='tamper')return reply({...release,versionCode:release.versionCode+5});
   return reply(release);
 }
 if(path==='/download/StarMic-TV.apk'){
   assert.ok(!req.headers.authorization);++downloads;
   console.log('download',downloads,mode);
   const data=Buffer.from(file);
   if(mode==='broken')data[526]^=1;
   res.setHeader('Content-Type','application/vnd.android.package-archive');
   res.setHeader('Content-Length',data.length);
   res.write(data.subarray(0,data.length>>1));
   await delay(mode==='slow'?3400:650);
   return res.end(data.subarray(data.length>>1));
 }
 assert.notEqual(path,'/never');
 res.writeHead(404);res.end();
});
await new Promise(ok=>srv.listen(19369,'127.0.0.1',ok));
adb('reverse','tcp:19321','tcp:19369');
const shell=(...s)=>adb('shell',...s).toString();
const key=(...n)=>shell('input','keyevent',...n.map(String));
const capture=n=>writeFileSync('build/update-'+n+'.png',adb('exec-out','screencap','-p'));
const xml=()=>shell('uiautomator','dump','/sdcard/StarMicTest.xml')&&shell('cat','/sdcard/StarMicTest.xml');
const launch=async(state)=>{
 mode=state;
 shell('am','force-stop',apk);
 const count=checks;
 shell('am','start','-W','-n',apk+'/.MainActivity');
 for(let i=0;i<50&&checks===count;i++)await delay(100);
 assert.equal(checks,count+1);await delay(700);
};
if(process.argv[3]==='current'){
 try {
  assert.ok(shell('dumpsys','package',apk).includes('versionCode='+release.versionCode+' '));
  await launch('normal');
  assert.ok(!xml().includes('立即更新'));assert.equal(downloads,0);
  console.log('Current build checked once, no update or download.');
 } finally {srv.closeAllConnections();srv.close();}
} else if(process.argv[3]==='serve'){
 console.log('fixture ready'); // Kept alive for interactive system UI checks.
} else {
 try {
  await launch('tamper');assert.ok(!xml().includes('立即更新'));
  await launch('redirect');assert.ok(!xml().includes('立即更新'));
  room.current={entryId:'fixture1',title:'测试',durationMs:80000};room.paused=false;room.version++;
  await launch('normal');assert.ok(!xml().includes('立即更新'));
  room.current=null;room.paused=true;room.version++;
  await delay(1050);assert.ok(xml().includes('立即更新'));
  capture('offer');key(4);await delay(700);
  assert.ok(!xml().includes('立即更新'));assert.equal(downloads,0);
  await launch('normal');assert.ok(xml().includes('立即更新'));key(23);await delay(1100);
  assert.ok(shell('dumpsys','activity','activities').match(/mResumedActivity.*[Ss]ettings|topResumedActivity.*[Ss]ettings/));
  assert.equal(downloads,0);key(4);await delay(1200);
  assert.ok(!xml().includes('立即更新'));assert.equal(downloads,0);
  // Only the disposable AVD can reach this branch.
  shell('appops','set',apk,'REQUEST_INSTALL_PACKAGES','allow');
  await launch('broken');key(23);await delay(1500);
  assert.equal(downloads,1);assert.ok(shell('dumpsys','activity','activities').match(/(?:topResumedActivity|mResumedActivity).*app.starmic.tv/));
  capture('rejected');
  await launch('slow');key(23);await delay(750);capture('progress');key(4);await delay(3900);
  assert.equal(downloads,2);assert.ok(shell('dumpsys','activity','activities').match(/(?:topResumedActivity|mResumedActivity).*app.starmic.tv/));
  await launch('normal');key(23);await delay(2200);assert.equal(downloads,3);
  capture('installer');
  const ui=xml();
  assert.ok(/packageinstaller/i.test(ui),'system installer absent');
  const button=ui.split('<node').find(s=>s.includes('resource-id="android:id/button1"')&&
      /text="(Update|更新)"/.test(s)&&/packageinstaller/i.test(s));
  assert.ok(button,'expected Android update confirmation');
  const [,x1,y1,x2,y2]=button.match(/bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"/).map(Number);
  shell('input','tap',String((x1+x2)>>1),String((y1+y2)>>1));
  const installed=()=>shell('dumpsys','package',apk).includes('versionCode='+release.versionCode+' ');
  for(let n=0;n<40&&!installed();n++)await delay(500);
  assert.ok(installed(),'installer did not upgrade');
  await delay(900);capture('installed');
  console.log('OK: signed manifest, redirects, playback deferral, defer, permission denial, corrupt package, cancel, installer handoff');
 } finally {srv.closeAllConnections();srv.close();}
}
