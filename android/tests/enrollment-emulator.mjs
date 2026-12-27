// Disposable emulator + loopback fixture. Random synthetic PIN is never printed or persisted.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {randomInt,randomUUID} from 'node:crypto';
import {createServer} from 'node:http';
import {setTimeout as wait} from 'node:timers/promises';

const serial = process.argv[2] || 'emulator-5634';
assert.match(serial,/^emulator-\d+$/);
const adb=(...args)=>execFileSync('adb',['-s',serial,...args],{maxBuffer:10*1024*1024});
const key=(...keys)=>adb('shell','input','keyevent',...keys.map(String));
const pkg='app.starmic.tv';
const open=()=>adb('shell','am','start','-W','-n',pkg+'/.MainActivity');
const stop=()=>adb('shell','am','force-stop',pkg);
const until=async (condition,name,millis=5000)=>{
    const end=Date.now()+millis;
    do {if(condition())return;await wait(120)} while(Date.now()<end);
    throw new Error(name + ' timed out');
};
const room={version:1,mode:'unavailable',connected:true,queue:[],current:null,paused:true,lyrics:[]};
const pairing={code:'123456',expiresIn:300,joinUrl:'http://127.0.0.1',demoEnabled:true};
const pin='0'+String(randomInt(1000000,10000000));
const enter=digits=>key(...Array.from(digits,d=>7+Number(d)),66);
let issued=0, attempts=0, challenges=0, states=0, token='', leaked=false;
let expire=false;
const server=createServer(async(req,res)=>{
    const reply=(code,data)=>{res.statusCode=code;res.end(JSON.stringify(data));};
    const url=new URL(req.url,'http://localhost');
    const path=url.pathname;
    let raw='';
    for await(const chunk of req)raw+=chunk;
    if(req.url.includes(pin)||JSON.stringify(req.headers).includes(pin))leaked=true;
    if(path==='/api/tv'&&req.method==='POST'){
        const body=JSON.parse(raw);
        assert.equal(body.demo,false);
        if(body.pin!==undefined)attempts++;
        if(body.pin!==pin){
            challenges++;
            return reply(403,{error:'请输入设备码',code:'TV_PIN'});
        }
        issued++;
        token=randomUUID();
        return reply(200,{...pairing,token,state:room});
    }
    if(raw.includes(pin))leaked=true;
    if(!token||req.headers.authorization!=='Bearer '+token||expire){
        return reply(401,{error:'失效'});
    }
    if(path==='/api/state'){states++;await wait(300);return reply(200,room)}
    if(path==='/api/tv/code')return reply(200,pairing);
    if(path==='/api/tv/qr'){
        res.setHeader('Content-Type','image/png');
        return res.end(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==', 'base64'));
    }
    return reply(404,{error:'未知'});
});
const hostPort=19335;
await new Promise(done=>server.listen(hostPort,'127.0.0.1',done));
try {
    adb('reverse','tcp:19321','tcp:'+hostPort);
    adb('install','-r','build/StarMic-TV-emulator.apk');
    adb('shell','pm','clear',pkg);
    open();
    await until(()=>challenges===1,'first-use challenge');await wait(800);
    key(4);await wait(500);
    assert.ok(adb('exec-out','screencap','-p').length>100000,'cancel should restore regular stage');
    key(23);await until(()=>challenges===2,'cancel plus reconnect');
    await wait(600);enter('42');await wait(500);assert.equal(attempts,0);
    key(67,67);
    // First digit on the keypad is 1. The eighth D-pad selection focuses Confirm.
    key(23,23,23,23,23,23,23,23,23);
    await until(()=>challenges===3,'invalid PIN');await wait(650);
    enter(pin);
    await until(()=>states>=1,'successful token');
    assert.equal(issued,1);
    assert.equal(attempts,2);
    console.log('Challenge, invalid length, cancel, reconnect, rejected PIN and valid PIN passed.');
    await wait(1500);
    assert.ok(adb('exec-out','screencap','-p').length>100000,'expected visible post-enrollment stage');
    stop();const old=states;open();
    await until(()=>states>old,'token reuse');assert.equal(attempts,2);assert.equal(issued,1);
    expire=true;
    await until(()=>challenges===4,'expired token automatic retry');
    assert.equal(attempts,2);
    expire=false;
    await wait(700);enter(pin);
    await until(()=>issued===2,'reauthorize');
    assert.equal(attempts,3);assert.equal(leaked,false);
    console.log('Session survived process restart. Expiry required fresh enrollment. No PIN in URL or headers.');
} finally {
    server.closeAllConnections();
    server.close();
    stop();
    adb('shell','pm','clear',pkg);
    adb('reverse','--remove','tcp:19321');
}
