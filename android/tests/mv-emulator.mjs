// Disposable offline AVD only. The fixture contains only original generated video.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {readFileSync,writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {setTimeout as wait} from 'node:timers/promises';
const serial=process.argv[2]||'emulator-5644';
assert.match(serial,/^emulator-\d+$/);
const pkg='app.starmic.tv';
const adb=(...args)=>execFileSync('adb',['-s',serial,...args],{maxBuffer:12*1024*1024});
assert.equal(adb('shell','getprop','ro.boot.qemu.avd_name').toString().trim(),'StarMicMV');
const keys=(...codes)=>adb('shell','input','keyevent',...codes.map(String));
const snap=name=>writeFileSync('build/mv-'+name+'.png',adb('exec-out','screencap','-p'));
const token=randomUUID(), clip=readFileSync('build/clock.mp4'), id='a01b23c45d67890ef1234567';
const redirect='112233445566778899aabbcc',broken='0123456789abcdef01234567';
const room={version:1,mode:'library',connected:true,outputReady:true,queue:[{title:'下一项测试'}],
    paused:true,vocal:true,volume:71,sourceStatus:'就绪',providerLabel:'星麦测试',
    canReduce:true,hasPrevious:true,canSeek:true,positionMs:4400,instance:'test',
    mv:id,mvOffsetMs:2400,
    current:{id:'test',entryId:'one',title:'晨曦越过山谷',artist:'星麦',durationMs:90000,mvAvailable:true},
    lyrics:[{atMs:0,text:'云的边缘渐渐亮了起来'},{atMs:6800,text:'日光落在这片山谷里'},{atMs:14700,text:'天空被染成橘色'}]};
let epoch=Date.now();
const state=()=>({...room,positionMs:room.positionMs+(room.paused?0:Date.now()-epoch)});
const patch=values=>{Object.assign(room,state(),values);room.version++;epoch=Date.now();};
const pairing={code:'123456',expiresIn:250,joinUrl:'http://127.0.0.1',demoEnabled:false};
const png='iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==';
let ranges=0,control=0,audio=0,redirects=0,failures=0,forbidden=0;
const versions=new Set();
const server=createServer(async(req,res)=>{
    const reply=v=>res.end(JSON.stringify(v));
    const {pathname:path,searchParams}=new URL(req.url,'http://localhost');
    assert.ok(!req.url.includes(token));
    assert.equal(req.headers['x-starmic-version'],'0.7.1');
    versions.add(path.startsWith('/api/tv/mv/')?'mv':path);
    if(path==='/api/tv')return reply({...pairing,token,state:state()});
    if(path==='/api/tv/update'){assert.ok(!req.headers.authorization);res.writeHead(404);return res.end();}
    assert.ok(req.headers.authorization==='Bearer '+token);
    if(path==='/api/tv/audio'){
        audio++;res.writeHead(200,{'Content-Type':'application/octet-stream'});res.write('SM01');
        const timer=setInterval(()=>res.write(Buffer.alloc(5)),2000);
        res.on('close',()=>clearInterval(timer));return;
    }
    if(path==='/api/state'){
        const since=Number(searchParams.get('since'));
        for(let i=0;i<350&&since===room.version&&!res.destroyed;i++)await wait(35);
        if(!res.destroyed)reply(state());return;
    }
    if(path==='/api/tv/qr'){res.setHeader('Content-Type','image/png');return res.end(Buffer.from(png,'base64'))}
    if(path==='/api/control'){
        let raw='';for await(const c of req)raw+=c;
        const cmd=JSON.parse(raw);
        assert.equal(cmd.action,'mv');assert.equal(cmd.entryId,room.current.entryId);
        assert.match(cmd.requestId,/^[a-f0-9-]{36}$/);
        control++;patch({mv:room.mv?'':id});return reply(state());
    }
    if(path==='/api/tv/mv/'+redirect){
        redirects++;res.writeHead(302,{Location:'http://127.0.0.1:19322/other'});return res.end();
    }
    if(path==='/api/tv/mv/'+broken){
        failures++;res.writeHead(200,{'Content-Type':'video/mp4','Content-Length':4});return res.end('nope');
    }
    if(path==='/api/tv/mv/'+id){
        const match=/^bytes=(\d+)-(\d+)$/.exec(req.headers.range||'');
        assert.ok(match);ranges++;
        const start=Number(match[1]),end=Math.min(Number(match[2]),clip.length-1);
        const slice=clip.subarray(start,end+1);
        assert.ok(slice.length>0&&slice.length<=256*1024);
        res.writeHead(206,{'Content-Type':'video/mp4','Content-Length':slice.length,
            'Content-Range':'bytes '+start+'-'+end+'/'+clip.length});
        return res.end(slice);
    }
    assert.fail('unexpected request '+path);
});
const trap=createServer((_,res)=>{forbidden++;res.end()});
const media=()=>{
    const b=adb('exec-out','screencap'),width=b.readUInt32LE(0),height=b.readUInt32LE(4);
    assert.equal(width,1920);assert.equal(height,1080);
    const start=b.length-width*height*4;
    assert.ok(start>=12&&start<=20);
    let pixels=0,sum=0,controls=0;
    for(let y=339;y<453;y+=2)for(let x=110;x<1810;x+=2){
        const p=start+(y*width+x)*4;
        if(b[p]>220&&b[p+1]>213&&b[p+2]<210&&b[p+2]>150){pixels++;sum+=x;}
    }
    for(let y=922;y<1008;y+=3)for(let x=115;x<1805;x+=3){
        const p=start+(y*width+x)*4;
        if(b[p]>210&&b[p+1]<175&&b[p+2]<145)controls++;
    }
    const lyric=[0,0];
    for(let y=565;y<697;y+=2)for(let x=250;x<1670;x+=2) {
        const p=start+(y*width+x)*4;
        if(b[p]>214&&b[p+1]>100&&b[p+2]>88)lyric[x>=960?1:0]++;
    }
    return {time:pixels>1000?((sum/pixels/width-.19)/.027)*1000:null,controls,lyric};
};
const until=async(fn,msg)=>{
    for(let i=0;i<20;i++){if(fn())return;await wait(240);}
    throw Error(msg+' ranges='+ranges+' audio='+audio+' '+JSON.stringify(media()));
};
function near(t){const f=media();return f.time!==null&&Math.abs(f.time-t)<180;}
await new Promise(done=>server.listen(19357,'127.0.0.1',done));
await new Promise(done=>trap.listen(19358,'127.0.0.1',done));
try{
    adb('reverse','tcp:19321','tcp:19357');
    adb('reverse','tcp:19322','tcp:19358');
    adb('install','-r','build/StarMic-TV-emulator.apk');
    adb('shell','pm','clear',pkg);
    adb('shell','am','start','-W','-n',pkg+'/.MainActivity');
    await wait(1900);snap('first');
    await until(()=>near(6800),'initial paused frame');snap('paused');
    await wait(500);assert.ok(near(6800));
    assert.ok(media().lyric.every(n=>n>1200),'expected text on both sides of the center line');
    console.log('Paused initial frame and positive offset verified',media());
    patch({positionMs:15000,mvOffsetMs:-2000});
    await until(()=>near(13000),'seek while paused');
    console.log('Paused seek and negative offset verified',media());
    patch({positionMs:900,mvOffsetMs:-3000});
    await until(()=>media().time===null,'negative video time');
    patch({positionMs:3000,mvOffsetMs:0,paused:false});
    await until(()=>media().time!==null,'resume');
    await wait(5400);
    const f=media();assert.ok(f.time!==null&&Math.abs(f.time-state().positionMs)<650,JSON.stringify(f));
    assert.ok(f.controls<40);snap('immersive');
    console.log('Moving video synchronized after resume and controls hidden',f);
    patch({paused:true,positionMs:8800});
    await until(()=>near(8800)&&media().controls>100,'pause restores controls');
    // Focus starts on pause. Move to next, vocal, restart and MV.
    keys(22,22,22,22,23);
    await until(()=>control===1&&media().time===null,'disable video');
    snap('off');
    keys(23);await until(()=>control===2&&near(8800),'enable video');
    console.log('Remote toggle sends one control with entryId; switching leaves audio intact');
    patch({positionMs:25000});
    await until(()=>media().time===null,'end of video');
    patch({positionMs:9100});
    await until(()=>near(9100),'seek back into clip');
    patch({mv:redirect});
    await until(()=>redirects>0&&media().time===null,'reject redirect');
    patch({mv:broken});
    await until(()=>failures>0&&media().time===null,'invalid video');
    patch({mv:'not-an-id'});await wait(650);snap('failure');
    assert.equal(media().time,null);assert.equal(forbidden,0);assert.equal(audio,1);assert.equal(control,2);
    for(const path of ['/api/tv','/api/tv/qr','/api/state','/api/tv/audio','/api/control','mv'])
        assert.ok(versions.has(path),path);
    console.log('Invalid media, end, re-entry, redirect isolation and version headers verified. Range requests:',ranges);
}finally{
    server.closeAllConnections();server.close();trap.closeAllConnections();trap.close();
    adb('shell','am','force-stop',pkg);
    adb('shell','pm','clear',pkg);
    adb('reverse','--remove','tcp:19321');
    adb('reverse','--remove','tcp:19322');
}
