// Synthetic, audio-free contract fixture. Run only on a disposable AVD.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {setTimeout as wait} from 'node:timers/promises';

const serial=process.argv[2]||'emulator-5640';
assert.match(serial,/^emulator-\d+$/);
const pkg='app.starmic.tv';
const adb=(...args)=>execFileSync('adb',['-s',serial,...args],{maxBuffer:10*1024*1024});
const keys=(...codes)=>adb('shell','input','keyevent',...codes.map(String));
const snap=name=>writeFileSync('build/remote-'+name+'.png',adb('exec-out','screencap','-p'));
const token=randomUUID();
const room={version:1,mode:'library',connected:true,outputReady:true,queue:[{title:'下一项测试'}],
    paused:false,vocal:true,volume:73,sourceStatus:'就绪',providerLabel:'测试资料库',
    canReduce:true,hasPrevious:true,canSeek:true,positionMs:35000,instance:'test',
    current:{id:'signal',entryId:'one',title:'遥控器测试',artist:'星麦',durationMs:120000,backing:false},
    lyrics:[{atMs:0,text:'测试开始'},{atMs:7000,text:'遥控状态同步'},{atMs:69000,text:'下一项测试'}]};
const code={code:'123456',expiresIn:250,joinUrl:'http://127.0.0.1',demoEnabled:false};
const png='iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==';
const commands=[],ids=new Set();
const server=createServer(async(req,res)=>{
    const reply=value=>res.end(JSON.stringify(value));
    const url=new URL(req.url,'http://localhost');
    if(url.pathname==='/api/tv')return reply({...code,state:room,token});
    if(req.headers.authorization!=='Bearer '+token){res.statusCode=401;return reply({error:'expired'})}
    if(url.pathname==='/api/tv/audio'){
        res.writeHead(200,{'Content-Type':'application/octet-stream'});res.write('SM01');
        const timer=setInterval(()=>res.write(Buffer.alloc(5)),2000);
        res.on('close',()=>clearInterval(timer));return;
    }
    if(url.pathname==='/api/state'){
        const since=Number(url.searchParams.get("since"));
        for(let i=0;i<100&&since===room.version&&!res.destroyed;i++)await wait(35);
        return reply(room);
    }
    if(url.pathname==='/api/tv/code')return reply(code);
    if(url.pathname==='/api/tv/qr'){res.setHeader('Content-Type','image/png');return res.end(Buffer.from(png,'base64'))}
    if(url.pathname==='/api/control'){
        let raw='';for await(const c of req)raw+=c;
        const cmd=JSON.parse(raw);
        assert.equal(cmd.entryId,room.current.entryId);
        assert.ok(!ids.has(cmd.requestId));
        assert.match(cmd.requestId,/^[a-f0-9-]{36}$/);
        ids.add(cmd.requestId);
        if(cmd.action==='vocal'){assert.equal(cmd.vocal,!room.vocal);room.vocal=cmd.vocal;}
        else assert.equal(cmd.vocal,undefined);
        if(cmd.action==='seek'){assert.ok(Number.isInteger(cmd.positionMs));room.positionMs=cmd.positionMs;}
        else assert.equal(cmd.positionMs,undefined);
        if(cmd.action==='pause')room.paused=true;
        if(cmd.action==='resume')room.paused=false;
        if(cmd.action==='restart')room.positionMs=0;
        room.version++;commands.push(cmd);return reply(room);
    }
    res.statusCode=400;return reply({error:'unknown'});
});
async function press(action,...codes) {
    const n=commands.length;
    keys(...codes);
    for(let i=0;i<30&&commands.length===n;i++)await wait(100);
    assert.equal(commands.length,n+1,'expected '+action);
    assert.equal(commands[n].action,action);
    await wait(270);
}
const port=19339;
await new Promise(done=>server.listen(port,'127.0.0.1',done));
try {
    adb('reverse','tcp:19321','tcp:'+port);
    adb('install','-r','build/StarMic-TV-emulator.apk');
    adb('shell','pm','clear',pkg);
    adb('shell','am','start','-W','-n',pkg+'/.MainActivity');
    await wait(1250);
    snap('full');
    await press('pause',23);
    await press('seek',90);
    assert.equal(room.positionMs,45000);
    await press('seek',89);
    assert.equal(room.positionMs,35000);
    await press('resume',23);
    await press('vocal',22,22,23);
    assert.equal(room.vocal,false);
    room.volume=0;room.version++;await wait(300);snap('reduced');
    await press('vocal',23);
    assert.equal(room.vocal,true);
    await press('restart',22,23);
    await press('previous',88);
    await press('previous',21,21,21,21,23);
    await press('next',87);
    console.log('Pause initially focused; pause/resume, ±10s, explicit vocal off/on, restart, previous and next passed.');
    room.current.entryId='two';room.current.title='第二首测试';
    room.canReduce=false;room.hasPrevious=false;room.canSeek=false;
    delete room.volume;room.version++;
    await wait(500);snap('restricted');
    const before=commands.length;
    keys(88,89,90);await wait(500);
    assert.equal(commands.length,before);
    await press('pause',23);
    console.log('Fresh item returned to pause focus. Unsupported previous and seek were ignored.');
} finally {
    server.closeAllConnections();server.close();
    adb('shell','am','force-stop',pkg);
    adb('shell','pm','clear',pkg);
    adb('reverse','--remove','tcp:19321');
}
