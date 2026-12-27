// Run only on a disposable headless AVD started with -no-audio.
// No files, upstream calls, or recordings. The signal is a low-level test impulse.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {writeFileSync} from 'node:fs';
import {randomUUID} from 'node:crypto';
import {createServer} from 'node:http';
import {setTimeout as wait} from 'node:timers/promises';

const serial = process.argv[2] || 'emulator-5634';
assert.match(serial,/^emulator-\d+$/);
const processes = execFileSync('ps',['-ax','-o','command='],{encoding:'utf8'});
const port = serial.slice('emulator-'.length);
assert.ok(processes.split('\n').some(p => p.includes('qemu-system') &&
    p.includes('-no-audio') && p.includes('-port '+port)), 'requires a locally muted headless emulator');
const adb=(...args)=>execFileSync('adb',['-s',serial,...args],{maxBuffer:10*1024*1024});
const snap=name=>writeFileSync('build/'+name+'.png',adb('exec-out','screencap','-p'));
const log=()=>adb('logcat','-d','StarMicAudio:I','AndroidRuntime:E','*:S').toString();
const since=log().split('AudioTrack active').length;
const activities=()=>log().split('AudioTrack active').length-since;
const until=async (condition,name,millis=8000)=>{
    const end=Date.now()+millis;
    do {if(condition())return;await wait(160)} while(Date.now()<end);
    throw new Error(name + ' timed out');
};
const frame=(kind,bytes=Buffer.alloc(0))=>{
    const h=Buffer.alloc(5);h[0]=kind;h.writeUInt32BE(bytes.length,1);
    return Buffer.concat([h,bytes]);
};
function format(rate) {
    const cfg=Buffer.alloc(6);
    cfg.writeUInt32BE(rate);cfg[4]=2;cfg[5]=16;
    return frame(1,cfg);
}
let current=null,version=1,paused=true,epoch=Date.now(),audio,requests=0,ended=0,rate=48000,controls=[];
const ticket=randomUUID();
function room(){
    return {version,mode:'library',connected:true,outputReady:!!audio,
        sourceStatus:audio?'就绪':'正在连接',providerLabel:'测试信号',
        queue:[],current,paused,vocal:false,positionMs:Date.now()-epoch,instance:'fixture',
        lyrics:current?[{atMs:0,text:'起始信号'},{atMs:1000,text:'音频通路测试'},{atMs:10000,text:'末尾信号'}]:[]};
}
const code={code:'123456',expiresIn:240,joinUrl:'http://127.0.0.1',demoEnabled:false};
const server=createServer(async(req,res)=>{
    const result=v=>res.end(JSON.stringify(v));
    const url=new URL(req.url,'http://localhost');
    const path=url.pathname;
    if(path==='/api/tv')return result({...code,token:ticket,state:room()});
    if(req.headers.authorization!=='Bearer '+ticket) {res.statusCode=401;return result({error:'失效'})}
    if(path==='/api/tv/audio'){
        if(audio)audio.destroy();
        res.writeHead(200,{'Content-Type':'application/octet-stream'});
        res.write('SM01');
        audio=res;requests++;version++;
        if(current&&!paused)res.write(format(rate));
        res.on('close',()=>{if(res===audio){audio=null;version++;}});
        return;
    }
    if(path==='/api/state'){
        for(let i=0;i<160&&Number(url.searchParams.get('since'))===version&&!res.destroyed;i++)await wait(40);
        return result(room());
    }
    if(path==='/api/player/ended'){ended++;return result(room())}
    if(path==='/api/control'){
        let body='';for await(const chunk of req)body+=chunk;
        const {action}=JSON.parse(body);controls.push(action);version++;
        if(action==='pause'){paused=true;audio?.write(frame(3));}
        if(action==='resume'){paused=false;}
        if(action==='next'){paused=true;audio?.write(frame(4));current=null;}
        return result(room());
    }
    if(path==='/api/tv/code')return result(code);
    if(path==='/api/tv/qr'){
        res.setHeader('Content-Type','image/png');
        return res.end(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==', 'base64'));
    }
    res.statusCode=404;return result({error:'未知'});
});
const hostPort=19333;
await new Promise(done=>server.listen(hostPort,'127.0.0.1',done));
let count=0;
const pump=setInterval(()=>{
    if(!audio||audio.writableNeedDrain)return;
    count++;
    if(!current||paused){if(count%50===0)audio.write(frame(0));return;}
    const bytes=Buffer.alloc(rate/50*4);
    if(count%7===1) {bytes.writeInt16LE(512,0);bytes.writeInt16LE(-512,2);}
    audio.write(frame(2,bytes));
},20);
try {
    adb('reverse','tcp:19321','tcp:'+hostPort);
    adb('install','-r','build/StarMic-TV-emulator.apk');
    adb('shell','pm','clear','app.starmic.tv');
    adb('shell','am','start','-W','-n','app.starmic.tv/.MainActivity');
    await until(()=>audio,'idle registration');
    assert.equal(activities(),0);
    console.log('Connected while idle, no AudioTrack started.');
    function start(t){
        epoch=Date.now();
        current={id:'signal',entryId:'e'+version,title:'设备自检',artist:'星麦',durationMs:t,backing:false};
        paused=false;audio.write(format(rate));version++;
    }
    start(600);
    await until(()=>activities()>=1,'48 kHz playback');
    await wait(1300);
    snap('audio-active');
    assert.equal(ended,0);
    console.log('48 kHz playback head advances, no automatic ended for library.');
    adb('shell','input','keyevent','127');
    await until(()=>paused,'pause');
    const pausedAt=activities();
    await wait(500);
    assert.equal(activities(),pausedAt);
    adb('shell','input','keyevent','126');
    await until(()=>activities()>pausedAt,'resume without format');
    console.log('Pause and resume on the same format passed.');
    adb('shell','input','keyevent','87');
    await until(()=>!current,'next');
    const before=activities();
    rate=44100;
    start(0);
    await until(()=>activities()>before,'44.1 kHz playback');
    assert.match(log(),/hz=44100/);
    console.log('Stop, 44.1 kHz reconfigure and unknown duration passed.');
    const prior=requests,opened=activities();
    audio.destroy();
    await until(()=>requests>prior && activities()>opened,'disconnect recovery');
    console.log('Dropped stream reconnected and fresh AudioTrack advanced.');
    await wait(1200);snap('audio-reconnect');
    assert.equal(ended,0);
    assert.deepEqual(controls,['pause','resume','next']);
    adb('shell','am','force-stop','app.starmic.tv');
    await until(()=>!audio,'close');
    console.log(log().split('\n').filter(line=>line.includes('AudioTrack active')).slice(-4).join('\n'));
    console.log('Activity teardown and controls passed.');
} finally {
    clearInterval(pump);
    server.closeAllConnections();
    server.close();
    adb('reverse','--remove','tcp:19321');
}
