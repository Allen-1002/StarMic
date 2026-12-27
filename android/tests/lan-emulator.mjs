// Disposable 1920x1080 AVD only. Both NAS fixtures listen exclusively on the
// host's loopback. Emulator NAT exposes that loopback as 10.0.2.2 in the guest.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {createSocket} from 'node:dgram';
import {createServer} from 'node:http';
import {writeFileSync} from 'node:fs';
import {setTimeout as wait} from 'node:timers/promises';

const serial = process.argv[2] || 'emulator-5640';
assert.match(serial,/^emulator-\d+$/);
const adb=(...args)=>execFileSync('adb',['-s',serial,...args],{maxBuffer:10*1024*1024});
const key=(...keys)=>adb('shell','input','keyevent',...keys.map(String));
const pkg='app.starmic.tv';
const open=()=>adb('shell','am','start','-W','-n',pkg+'/.MainActivity');
const stop=()=>adb('shell','am','force-stop',pkg);
const until=async(condition,label,ms=6500)=>{
    const end=Date.now()+ms;
    while(Date.now()<end){if(condition())return;await wait(120)}
    throw Error(label+' timed out');
};
const ui=()=>adb('exec-out','uiautomator','dump','/dev/tty').toString();
function tapLabel(layout,label) {
    const node=[...layout.matchAll(/text="([^"]*)"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"/g)]
            .find(m=>m[1]===label);
    assert.ok(node,'missing '+label);
    adb('shell','input','tap',String((Number(node[2])+Number(node[4]))>>1),
        String((Number(node[3])+Number(node[5]))>>1));
}
const png=Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==','base64');
const pairing={code:'123456',expiresIn:240,joinUrl:'http://127.0.0.1',demoEnabled:false};
function fixture(label) {
    const stats={health:0,created:0,states:0,logouts:0,expire:false,reject:false,token:'',join:true};
    const room={version:1,mode:'library',connected:true,queue:[],current:null,paused:true,lyrics:[],
        outputReady:true,canLogout:true,sourceStatus:'就绪',roomName:label};
    const server=createServer(async(req,res)=>{
        const result=(value,status=200)=>{res.statusCode=status;res.setHeader('Content-Type','application/json');res.end(JSON.stringify(value));};
        if(req.url==='/api/health'){
            assert.ok(!req.headers.authorization&&!req.headers.cookie,'health must be anonymous');
            stats.health++;
            return result({name:'StarMic',lanJoin:stats.join});
        }
        if(req.url==='/api/tv'){
            let raw='';for await(const c of req)raw+=c;
            assert.deepEqual(JSON.parse(raw),{demo:false},'never forward credentials');
            assert.ok(!req.headers.authorization&&!req.headers.cookie,'fresh session without another NAS token');
            stats.created++;
            if(stats.reject)return result({error:'禁止访问'},401);
            stats.token=randomUUID();
            return result({...pairing,token:stats.token,state:room});
        }
        assert.ok(req.headers.authorization==='Bearer '+stats.token,'credentials belong to selected server');
        if(stats.expire){
            stats.expire=false;
            return result({error:'会话已过期'},401);
        }
        if(req.url==='/api/tv/audio'){
            res.writeHead(200,{'Content-Type':'application/octet-stream'});
            res.write('SM01');const timer=setInterval(()=>res.write(Buffer.alloc(5)),2700);
            res.on('close',()=>clearInterval(timer));return;
        }
        if(req.url.startsWith('/api/state')){stats.states++;await wait(380);return result(room)}
        if(req.url.startsWith('/api/tv/code'))return result(pairing);
        if(req.url==='/api/tv/qr'){res.setHeader('Content-Type','image/png');return res.end(png)}
        if(req.url==='/api/tv/connect'){
            let raw='';for await(const c of req)raw+=c;
            assert.deepEqual(JSON.parse(raw),{action:'logout'});stats.logouts++;
            await wait(500);
            if(stats.logouts===1)return result({status:'error',message:'退出失败'});
            room.canLogout=false;room.canConnect=true;room.outputReady=false;
            room.sourceStatus='QQ 音乐待连接';room.version++;
            return result({status:'disconnected'});
        }
        result({error:'未知'},404);
    });
    return {...{server},stats};
}
const a=fixture('客厅 · 手动'),b=fixture('客厅 · 自动');
const udp=createSocket('udp4');
let sender;
const udpPort=19396,manualPort=19340;
try{
    await new Promise(done=>a.server.listen(manualPort,'127.0.0.1',done));
    await new Promise(done=>b.server.listen(9321,'127.0.0.1',done));
    adb('install','-r','build/StarMic-TV-emulator.apk');
    adb('shell','pm','clear',pkg);
    adb('reverse','tcp:9321','tcp:'+manualPort);
    adb('emu','redir','add','udp:'+udpPort+':39321');
    open();
    await wait(1500);
    key(82);
    await wait(750);
    adb('shell','input','keycombination','113','29');
    adb('shell','input','text','127.0.0.1');
    key(66);
    await until(()=>a.stats.states>0,'bare IPv4 with port 9321');
    assert.equal(a.stats.created,1);
    await wait(600);
    writeFileSync('build/manual-join.png',adb('exec-out','screencap','-p'));
    stop();const before=a.stats.states;open();
    await until(()=>a.stats.states>before,'restored server and token');
    assert.equal(a.stats.created,1);
    console.log('Manual bare IPv4, no PIN, persisted server and room token passed.');
    await wait(500);
    key(22,23);await wait(550);
    const prompt=ui();assert.ok(prompt.includes('所有歌房退出 QQ 音乐？'));
    tapLabel(prompt,'取消');
    await wait(450);assert.equal(a.stats.logouts,0);
    key(23);await wait(450);tapLabel(ui(),'退出');
    await until(()=>a.stats.logouts===1,'first logout');
    await wait(900);
    key(23);await wait(450);tapLabel(ui(),'退出');
    key(23,23);
    await until(()=>a.stats.logouts===2,'retry logout');
    await wait(1200);assert.equal(a.stats.logouts,2);
    console.log('Logout confirmed/cancelled/error/retry, one POST per confirmation.');
    stop();adb('reverse','--remove','tcp:9321');
    sender=setInterval(()=>udp.send('STARMIC/1 9321',udpPort,'127.0.0.1'),280);
    open();await until(()=>b.stats.health>0,'fallback health',9000);
    await wait(6200);assert.equal(b.stats.created,0);
    const result=ui();assert.ok(result.includes('手动输入 IP'));
    tapLabel(result,'http://10.0.2.2:9321');
    await until(()=>b.stats.states>0,'explicit selection');
    assert.equal(b.stats.created,1);
    console.log('Passive UDP, anonymous health, owner selection and no token transfer passed.');
    b.stats.expire=true;
    await until(()=>b.stats.created===2,'automatic reissue');
    await wait(850);assert.equal(b.stats.created,2);
    b.stats.reject=true;b.stats.expire=true;
    await wait(2200);assert.equal(b.stats.created,2);
    console.log('Expired session reissued once and never looped.');
}finally{
    clearInterval(sender);
    try{udp.close()}catch{}
    for(const f of [a,b]){f.server.closeAllConnections();f.server.close()}
    stop();adb('shell','pm','clear',pkg);
    adb('emu','redir','del','udp:'+udpPort);
    if (adb('reverse','--list').toString().includes('tcp:9321 ')) adb('reverse','--remove','tcp:9321');
}
