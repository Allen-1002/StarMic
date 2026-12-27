// Isolated Android 36 1920x1080 emulator. Only invented captions, no audio.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {setTimeout as wait} from 'node:timers/promises';
const serial=process.argv[2]||'emulator-5642';
assert.match(serial,/^emulator-\d+$/);
const pkg='app.starmic.tv';
const adb=(...args)=>execFileSync('adb',['-s',serial,...args],{maxBuffer:12*1024*1024});
const keys=(...codes)=>adb('shell','input','keyevent',...codes.map(String));
const snap=name=>writeFileSync('build/lyrics-'+name+'.png',adb('exec-out','screencap','-p'));
const token=randomUUID();
const words=[
    {atMs:4000,endMs:5000,text:'星光'},
    {atMs:5000,endMs:6200,text:'划过'},
    {atMs:7300,endMs:7900,text:'城市'},
    {atMs:10300,endMs:15700,text:'的天际线'}
];
let epoch=Date.now();
const room={version:1,mode:'library',connected:true,outputReady:true,queue:[{title:'下一项测试'}],
    paused:true,vocal:true,volume:71,sourceStatus:'就绪',providerLabel:'测试资料库',
    canReduce:true,hasPrevious:false,canSeek:true,positionMs:8400,instance:'test',
    current:{id:'t',entryId:'one',title:'星空漫步',artist:'星麦',durationMs:200000,backing:false},
    lyrics:[{atMs:0,text:'窗外是深蓝的夜'},{atMs:4000,text:'星光划过城市的天际线',words},
        {atMs:18000,text:'晚风穿过一排安静的树'},{atMs:29000,text:'月亮慢慢升起'}]};
const code={code:'123456',expiresIn:250,joinUrl:'http://127.0.0.1',demoEnabled:false};
const png='iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==';
const commands=[];
const position=()=>room.positionMs+(room.paused?0:Date.now()-epoch);
const state=()=>({...room,positionMs:position()});
function set(fields){
    const positionMs=position();
    Object.assign(room,{positionMs},fields);
    room.version++;epoch=Date.now();
}
const server=createServer(async(req,res)=>{
    const reply=value=>res.end(JSON.stringify(value));
    const url=new URL(req.url,'http://localhost');
    if(url.pathname==='/api/tv')return reply({...code,state:state(),token});
    if(req.headers.authorization!=='Bearer '+token){res.statusCode=401;return reply({error:'expired'})}
    if(url.pathname==='/api/tv/audio'){
        res.writeHead(200,{'Content-Type':'application/octet-stream'});res.write('SM01');
        const timer=setInterval(()=>res.write(Buffer.alloc(5)),2000);
        res.on('close',()=>clearInterval(timer));return;
    }
    if(url.pathname==='/api/state'){
        const since=Number(url.searchParams.get("since"));
        for(let i=0;i<380&&since===room.version&&!res.destroyed;i++)await wait(35);
        if(!res.destroyed)reply(state());return;
    }
    if(url.pathname==='/api/tv/code')return reply(code);
    if(url.pathname==='/api/tv/qr'){res.setHeader('Content-Type','image/png');return res.end(Buffer.from(png,'base64'))}
    if(url.pathname==='/api/control'){
        let raw='';for await(const c of req)raw+=c;
        const cmd=JSON.parse(raw);
        commands.push(cmd.action);
        if(cmd.action==='pause')set({paused:true});
        if(cmd.action==='resume')set({paused:false});
        return reply(state());
    }
    res.statusCode=400;return reply({error:'unknown'});
});
function pixels(){
    const b=adb('exec-out','screencap');
    const w=b.readUInt32LE(0),h=b.readUInt32LE(4);
    assert.equal(w,1920);assert.equal(h,1080);
    const begin=b.length-w*h*4;
    assert.ok(begin>=12 && begin<=20);
    let buttons=0,progress=0,warm=0,white=0,header=0;
    for(let y=40;y<1020;y+=2)for(let x=75;x<1840;x+=2){
        let p=begin+(w*y+x)*4;
        let red=b[p],green=b[p+1],blue=b[p+2];
        if(y>=890&&red>170)buttons++;
        if(y>790&&y<870&&red>165)progress++;
        if(y>470&&y<610){
            if(red>225&&green>97&&blue<196&&red-blue>45)warm++;
            if(red>200&&green>200&&blue>205&&blue>=red)white++;
        }
        if(y<320&&red>180)header++;
    }
    return {buttons,progress,warm,white,header};
}
function checkShown(shown) {
    const p=pixels();
    assert.ok(p.header>800,'header remains visible');
    assert.equal(p.buttons>400,shown,JSON.stringify(p));
    assert.equal(p.progress>100,shown,JSON.stringify(p));
}
async function hidden(){
    await wait(5350);
    checkShown(false);
}
const port=19341;
await new Promise(done=>server.listen(port,'127.0.0.1',done));
try {
    adb('reverse','tcp:19321','tcp:'+port);
    adb('install','-r','build/StarMic-TV-emulator.apk');
    adb('shell','pm','clear',pkg);
    adb('shell','am','start','-W','-n',pkg+'/.MainActivity');
    await wait(1200);
    snap('word');checkShown(true);
    const word=pixels();
    assert.ok(word.warm>1000&&word.white>1000,JSON.stringify(word));
    delete room.lyrics[1].words;
    set({});await wait(400);snap('fallback');
    const fallback=pixels();
    assert.ok(fallback.warm>300&&fallback.warm<word.warm*.8,JSON.stringify({word,fallback}));
    room.lyrics[1].text='夜幕降临的时候，城市里的点点微光慢慢汇成一片星海';
    set({positionMs:12300});await wait(400);snap('wrap');
    console.log('Timed word vs adjacent-time fallback verified by pixels:',word.warm,fallback.warm);
    room.lyrics[1].text='星光划过城市的天际线';room.lyrics[1].words=words;
    set({positionMs:6300,paused:false});await wait(900);
    set({volume:75}); // State pushes must not restart the timer.
    await wait(4500);checkShown(false);snap('hidden');
    keys(23);await wait(400);checkShown(true);
    assert.deepEqual(commands,[]);
    keys(23);await wait(600);assert.deepEqual(commands,['pause']);checkShown(true);
    await wait(5000);checkShown(true);
    console.log('Auto-hide, unaffected by state updates; first OK wakes; paused controls persist.');
    set({paused:false,positionMs:5000});await hidden();
    keys(22);await wait(250);keys(23);await wait(500);
    assert.equal(commands.at(-1),'pause');assert.equal(commands.length,2);
    set({paused:false,positionMs:5000});await hidden();
    adb('shell','input','tap','560','965');await wait(350);checkShown(true);
    assert.equal(commands.length,2);
    await hidden();keys(127);await wait(450);checkShown(true);
    assert.equal(commands.length,3);assert.equal(commands[2],'pause');
    console.log('Direction wakes without moving focus, first touch wakes only, hidden media keys operate directly.');
    set({paused:false,positionMs:17100});await wait(1300);snap('next-line');await wait(4050);checkShown(false);
    set({current:{...room.current,entryId:'two',title:'第二首测试'},positionMs:1500});
    await wait(450);checkShown(true);
    console.log('New track restores controls.');
} finally {
    server.closeAllConnections();server.close();
    adb('shell','am','force-stop',pkg);
    adb('shell','pm','clear',pkg);
    adb('reverse','--remove','tcp:19321');
}
