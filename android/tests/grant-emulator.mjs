// Disposable test AVD only. No third-party service, live grant, user credential or actual QR.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {createServer} from 'node:http';
import {setTimeout as wait} from 'node:timers/promises';

const serial = process.argv[2] || 'emulator-5634';
assert.match(serial,/^emulator-\d+$/);
const adb=(...args)=>execFileSync('adb',['-s',serial,...args],{maxBuffer:10*1024*1024});
const key=(...keys)=>adb('shell','input','keyevent',...keys.map(String));
const pkg='app.starmic.tv';
const token=randomUUID();
const room={version:1,mode:'library',connected:true,queue:[],current:null,paused:true,lyrics:[],
    outputReady:false,canConnect:true,sourceStatus:'QQ 音乐待连接'};
const code={code:'123456',expiresIn:300,joinUrl:'http://127.0.0.1',demoEnabled:false};
const image='iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==';
let calls=[],starting=0,busy=0,maxBusy=0;
const until=async (condition,name,millis=6000)=>{
    const end=Date.now()+millis;
    do {if(condition())return;await wait(120)} while(Date.now()<end);
    throw new Error(name+' timed out, '+calls.join(','));
};
const screenshot=()=>adb('exec-out','screencap','-p').length;
const server=createServer(async(req,res)=>{
    const result=v=>res.end(JSON.stringify(v));
    if(req.url==='/api/tv') return result({...code,token,state:room});
    if(req.headers.authorization!=='Bearer '+token){res.statusCode=401;return result({error:'expired'})}
    if(req.url==='/api/tv/audio'){
        res.writeHead(200,{'Content-Type':'application/octet-stream'});
        res.write('SM01');const timer=setInterval(()=>res.write(Buffer.alloc(5)),2500);
        res.on('close',()=>clearInterval(timer));return;
    }
    if(req.url.startsWith('/api/state')){await wait(250);return result(room)}
    if(req.url==='/api/tv/code'||req.url==='/api/tv/code?renew=1')return result(code);
    if(req.url==='/api/tv/qr'){res.setHeader('Content-Type','image/png');return res.end(Buffer.from(image,'base64'))}
    if(req.url==='/api/tv/connect'){
        assert.equal(req.method,'POST');
        let body='';for await(const chunk of req)body+=chunk;
        const {action}=JSON.parse(body);
        assert.ok(['start','poll','cancel'].includes(action));
        calls.push(action);busy++;maxBusy=Math.max(maxBusy,busy);
        await wait(120);busy--;
        if(action==='start'){starting++;return result({status:'waiting',image,expiresIn:starting===3?1:120})}
        if(action==='cancel')return result({status:'cancelled'});
        if(starting===4){room.canConnect=false;room.outputReady=true;room.version++;room.sourceStatus='就绪';return result({status:'connected'})}
        return result({status:'waiting',expiresIn:100});
    }
    res.statusCode=404;return result({error:'unknown'});
});
const hostPort=19337;
await new Promise(done=>server.listen(hostPort,'127.0.0.1',done));
try{
    adb('reverse','tcp:19321','tcp:'+hostPort);
    adb('install','-r','build/StarMic-TV-emulator.apk');
    adb('shell','pm','clear',pkg);
    adb('shell','am','start','-W','-n',pkg+'/.MainActivity');
    await wait(1250);
    assert.equal(calls.length,0,'never open grants without interaction');
    assert.ok(screenshot()>100000);
    key(23);await until(()=>calls[0]==='start','explicit start');
    await wait(700);
    assert.ok(screenshot()<30000,'consent overlay must be protected');
    const controls=adb('exec-out','uiautomator','dump','/dev/tty').toString();
    for(const text of ['QQ 音乐扫码','Music Assistant · 社区接入','等待确认','取消','刷新'])assert.ok(controls.includes(text),text);
    await until(()=>calls.includes('poll'),'poll');
    key(4);await until(()=>calls.at(-1)==='cancel','back');
    const n=calls.length;await wait(2400);
    assert.equal(n,calls.length);assert.ok(screenshot()>100000);
    console.log('Explicit start, protected image, source, sequential poll, Back and stage restoration passed.');
    key(23);await until(()=>starting===2,'start again');await wait(650);
    key(22,23);await until(()=>starting===3,'refresh');
    await until(()=>calls.at(-1)==='cancel','local timeout');
    const dialog=adb('exec-out','uiautomator','dump','/dev/tty').toString();
    assert.ok(dialog.includes('已过期'));
    key(4);await wait(600);
    key(23);await until(()=>starting===4,'last request');
    await until(()=>room.outputReady,'connected');
    await wait(1250);assert.ok(screenshot()>100000,'regular pairing screen after success');
    const done=calls.length;
    key(23);await wait(2400);
    assert.equal(calls.length,done);assert.equal(maxBusy,1);
    console.log('Refresh, timeout, success, no stale poll and no reconnect action when linked passed.');
} finally {
    server.closeAllConnections();server.close();
    adb('shell','am','force-stop',pkg);
    adb('shell','pm','clear',pkg);
    adb('reverse','--remove','tcp:19321');
}
