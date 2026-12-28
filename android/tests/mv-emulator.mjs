// Disposable offline AVD only. The fixture contains only original generated video.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {readFileSync,writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {setTimeout as wait} from 'node:timers/promises';
const serial=process.argv[2]||'emulator-5644';
const mock=process.argv[3]==='--fixture';
const hevc=process.argv.includes('--hevc');
if(hevc)assert.ok(mock,'HEVC must use the isolated fixture transport');
const apk=mock?'build/StarMic-TV-fixture.apk':'build/StarMic-TV-emulator.apk';
if(mock)assert.equal(execFileSync('unzip',['-p',apk,'res/raw/fixture_transport.txt']).toString(),'synthetic-loopback');
assert.match(serial,/^emulator-\d+$/);
const pkg='app.starmic.tv';
const expectedVersion=readFileSync('AndroidManifest.xml','utf8').match(/android:versionName="([^"]+)"/)[1];
const adb=(...args)=>execFileSync('adb',['-s',serial,...args],{maxBuffer:12*1024*1024});
assert.equal(adb('shell','getprop','ro.boot.qemu.avd_name').toString().trim(),'StarMicMV');
const keys=(...codes)=>adb('shell','input','keyevent',...codes.map(String));
const snap=name=>writeFileSync((hevc?'build/connected-hevc-':mock?'build/connected-':'build/mv-')+name+'.png',adb('exec-out','screencap','-p'));
const token=randomUUID(), clip=readFileSync(hevc?'build/clock-hevc.mp4':'build/clock.mp4'), id='a01b23c45d67890ef1234567';
const redirect='112233445566778899aabbcc',broken='0123456789abcdef01234567';
const room={version:1,mode:'library',connected:true,outputReady:true,queue:[{title:'下一项测试'}],
    paused:true,vocal:true,volume:71,sourceStatus:'就绪',providerLabel:'星麦测试',
    canReduce:true,hasPrevious:true,canSeek:true,positionMs:4400,instance:'test',
    mv:mock?'':id,mvOnline:mock,mvOffsetMs:2400,
    current:{id:'test',entryId:'one',title:'晨曦越过山谷',artist:'星麦',durationMs:90000,mvAvailable:true},
    lyrics:[{atMs:0,text:'云的边缘渐渐亮了起来'},{atMs:6800,text:'日光落在这片山谷里'},{atMs:14700,text:'天空被染成橘色'}]};
let epoch=Date.now();
const state=()=>({...room,positionMs:room.positionMs+(room.paused?0:Date.now()-epoch)});
const patch=values=>{Object.assign(room,state(),values);room.version++;epoch=Date.now();};
const pairing={code:'123456',expiresIn:250,joinUrl:'http://127.0.0.1',demoEnabled:false};
const png='iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==';
let ranges=0,control=0,audio=0,redirects=0,failures=0,forbidden=0;
const versions=new Set(),reports=[];
let behavior='normal',sessions=0,publicReads=0,sessionDelay=false;
const provider=createServer((req,res)=>{
    assert.equal(req.url,'/clock');
    for(const header of ['authorization','cookie','referer','x-starmic-version','proxy-authorization','origin'])
        assert.ok(req.headers[header]===undefined,'unexpected provider header '+header);
    publicReads++;
    const match=/^bytes=(\d+)-(\d+)$/.exec(req.headers.range||'');
    assert.ok(match);ranges++;
    let start=Number(match[1]),end=Number(match[2]);
    assert.ok(start>=0&&end>=start&&end<clip.length&&end-start+1<=1024*1024);
    if(behavior==='denied'||behavior==='unauthorized'){
        res.writeHead(behavior==='denied'?403:401);return res.end();
    }
    if(behavior==='redirect'){
        redirects++;res.writeHead(302,{Location:'http://127.0.0.1:19322/other'});return res.end();
    }
    if(behavior==='ignored-range'){
        failures++;res.writeHead(200,{'Content-Type':'video/mp4','Content-Length':clip.length});return res.end();
    }
    if(behavior==='partial')end=Math.min(end,start+49151);
    const total=behavior==='bad-total'?clip.length-1:clip.length;
    const slice=clip.subarray(start,end+1);
    res.writeHead(206,{'Content-Type':hevc?'binary/octet-stream':'application/octet-stream','Content-Length':slice.length,
        'Content-Range':'bytes '+start+'-'+end+'/'+total});
    res.end(slice);
});
const server=createServer(async(req,res)=>{
    const reply=v=>res.end(JSON.stringify(v));
    const {pathname:path,searchParams}=new URL(req.url,'http://localhost');
    assert.ok(!req.url.includes(token));
    assert.equal(req.headers['x-starmic-version'],expectedVersion);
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
    if(path.startsWith('/api/tv/mv/') && path.endsWith('/report')){
        assert.ok(mock,'local clips must not report');
        assert.equal(req.method,'POST');
        assert.equal(req.url,path);
        const match=/^\/api\/tv\/mv\/([a-f0-9]{24})\/report$/.exec(path);
        assert.ok(match);
        let raw='';for await(const c of req)raw+=c;
        const data=JSON.parse(raw);
        assert.deepEqual(Object.keys(data).sort(),['action','entryId']);
        assert.equal(data.entryId,'one');
        assert.ok(['ready','network','session','decoder','failed','denied','sessionInvalid','sessionHttp','sessionStale','range','timeout','tls','codec'].includes(data.action));
        reports.push([match[1],data.action]);
        // Older/redirecting servers must not invalidate the active room or
        // forward an authorization header outside the selected NAS.
        if(reports.length===1){res.writeHead(401);return res.end()}
        if(reports.length===2){
            res.writeHead(307,{Location:'http://127.0.0.1:19322/other'});return res.end();
        }
        return reply({ok:true});
    }
    if(mock&&path.startsWith('/api/tv/mv/')&&path.endsWith('/session')){
        assert.equal(req.method,'GET');
        assert.equal(path,'/api/tv/mv/'+room.mv+'/session');
        assert.ok(!req.url.includes('?'));
        sessions++;
        const requested=room.mv;
        if(hevc&&sessions===1)await wait(7100);

        if(behavior==='slow'){
            sessionDelay=true;
            await wait(2500);sessionDelay=false;
        }
        if(behavior==='room-stale'||behavior==='room-forbidden'||behavior==='room-missing'){
            res.writeHead(behavior==='room-stale'?409:behavior==='room-forbidden'?403:404);return res.end();
        }
        if(behavior==='invalid-json'){res.writeHead(200);return res.end('{')}
        if(behavior==='nas-redirect'){
            res.writeHead(307,{Location:'http://127.0.0.1:19322/other'});return res.end();
        }
        const address=behavior==='bare'?'https://test.fixture.qq.com/':
          behavior==='query-only'?'https://test.fixture.qq.com/?only=query':
          'https://synthetic.fixture.qq.com/clip.mp4?test=fixture-'+(['tls','timeout'].includes(behavior)?behavior:'only');
        return reply({url:address,
            id:behavior==='wrong-id'?'bad':requested,size:behavior==='bad-size'?0:clip.length,
            durationMs:22000,format:behavior==='wrong-codec'?(hevc?264:265):(hevc?265:264),quality:'432p'});
    }
    assert.ok(!mock,'online selections must not fall back to the NAS media route');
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
const media=(shown)=>{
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
    if(shown!==undefined){
        const lift=shown?0:98;
        let logo=0,volume=0,dot=0,provider=0,title=0,artist=0,next=0,vacated=0,active=0;
        for(let y=60;y<280;y+=2)for(let x=90;x<1820;x+=2){
            const p=start+(y*width+x)*4,r=b[p],g=b[p+1],blue=b[p+2];
            if(y<=150){
                const coral=r>230&&g<160&&blue<155;
                if(x>=315&&x<525&&coral)logo++;
                if(x>=1350&&x<1530&&r>145)volume++;
                if(x>=1580&&x<1630&&coral)dot++;
                if(x>=1650&&x<1810&&r>145)provider++;
            }
            // The fixture artist precedes the vocal mode. Only sample its
            // glyphs, and the actual next song beyond the fixed label.
            const row=y+lift;
            if(x>=100&&x<385&&row>176&&row<231&&g>185)title++;
            if(x>=100&&x<164&&row>235&&row<279&&g>175)artist++;
            if(x>=1650&&row>179&&row<226&&g>185)next++;
            if(y>181&&(x<400||x>1520)&&g>175)vacated++;
        }
        const base=shown?662:854;
        for(let y=base-85;y<base+10;y+=2)for(let x=250;x<1670;x+=2){
            const p=start+(y*width+x)*4;
            if(b[p]>214&&b[p+1]>100&&b[p+2]>88)active++;
        }
        const msg=JSON.stringify({logo,volume,dot,provider,title,artist,next,vacated,active,controls});
        assert.equal(logo>200,shown,msg);
        assert.equal(volume>100,shown,msg);
        assert.equal(dot>10,shown,msg);
        if(shown)assert.ok(provider>100,msg);
        assert.ok(title>800&&artist>75&&next>160&&active>1200,msg);
        if(!shown)assert.ok(vacated<15,msg);
        assert.equal(controls>100,shown,msg);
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
if(mock)await new Promise(done=>provider.listen(19359,'127.0.0.1',done));
try{
    if(mock)adb('reverse','tcp:19323','tcp:19359');
    adb('reverse','tcp:19321','tcp:19357');
    adb('reverse','tcp:19322','tcp:19358');
    adb('install','-r',apk);
    adb('shell','pm','clear',pkg);
    adb('shell','am','start','-W','-n',pkg+'/.MainActivity');
    await wait(1400);
    if(mock){
        assert.equal(sessions,0);assert.equal(publicReads,0);
        patch({mv:id});
        if(hevc){await wait(7000);assert.equal(reports.length,0,'no report before the decoder starts');}
    }
    await wait(1000);snap('first');
    await until(()=>near(6800),'initial paused frame');snap('paused');
    await wait(500);assert.ok(near(6800));
    if(mock)assert.deepEqual(reports,[[id,'ready']]);
    assert.ok(media(true).lyric.every(n=>n>1200),'expected text on both sides of the center line');
    console.log('Paused initial frame and positive offset verified',media());
    patch({positionMs:15000,mvOffsetMs:-2000});
    await until(()=>near(13000),'seek while paused');
    console.log('Paused seek and negative offset verified',media(true));
    patch({positionMs:900,mvOffsetMs:-3000});
    await until(()=>media().time===null,'negative video time');
    patch({positionMs:3000,mvOffsetMs:0,paused:false});
    await until(()=>media().time!==null,'resume');
    await wait(5400);
    // Compare to the beginning of the raw 8 MiB ADB capture, not to the time
    // after its transfer and pixel scan have completed on the host.
    const expected=state().positionMs;
    const f=media(false);assert.ok(f.time!==null&&Math.abs(f.time-expected)<650,JSON.stringify({expected,f}));
    assert.ok(f.controls<40);snap('immersive');
    console.log('Moving video synchronized after resume and controls hidden',f);
    keys(23);await wait(400);snap('wake');
    const wake=media(true);
    assert.ok(wake.time>f.time&&control===0,'OK should reveal both rows without interrupting video');
    console.log('Logo, volume and status hide with controls; song, artist and next move up and return on first OK.');
    patch({paused:true,positionMs:8800});
    await until(()=>near(8800)&&media().controls>100,'pause restores controls');
    media(true);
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
    if(mock)behavior='redirect';
    patch({mv:redirect});
    await until(()=>redirects>0&&media().time===null,'reject redirect');
    if(mock)behavior='ignored-range';
    patch({mv:broken});
    await until(()=>failures>0&&media().time===null,'invalid video');
    if(mock){
        await wait(950);snap('blocked');
        assert.deepEqual(reports,[[id,'ready'],[id,'ready'],[redirect,'network'],[broken,'range']]);
        const stopped=sessions;
        patch({volume:75});await wait(400);
        assert.equal(sessions,stopped,'do not retry failed sessions on unrelated updates');
        behavior='partial';
        keys(22,23);
        await until(()=>sessions>stopped&&near(9100),'manual retry with short 206 ranges');
        snap('retry');
        assert.equal(control,2,'retry must not toggle off the server selection');
        const before=publicReads;
        for (const [i,kind] of ['wrong-id','bad-size','nas-redirect'].entries()) {
            behavior=kind;const n=sessions;patch({mv:String(i+4).repeat(24)});
            await until(()=>sessions>n,'metadata validation '+kind);
            await until(()=>reports.length>=6+i,'report for '+kind);assert.equal(publicReads,before);
        }
        behavior='bad-total';patch({mv:'7'.repeat(24)});
        await until(()=>publicReads>before,'mismatched range size');await wait(400);
        assert.equal(media().time,null);
        await until(()=>reports.length===9,'reported inconsistent length');
        behavior='wrong-codec';patch({mv:'9'.repeat(24)});
        await until(()=>reports.length===10,'reported incompatible codec');
        assert.equal(media().time,null);
        for (const [i,kind] of ['denied','unauthorized'].entries()){
            const prior=publicReads,starts=sessions,failCount=reports.length;
            behavior=kind;
            const refused=(i?'b':'a').repeat(24);
            patch({mv:refused});
            await until(()=>reports.length>failCount,'reported '+kind);
            assert.deepEqual(reports.at(-1),[refused,'denied']);
            await wait(350);snap(kind);
            assert.equal(media().time,null);
            patch({volume:64+i});
            await wait(1250);
            assert.equal(publicReads,prior+1,'must not retry a refused media request');
            assert.equal(sessions,starts+1,'must not renew a denied grant');
            assert.equal(reports.length,failCount+1);
            assert.equal(audio,1);
        }
        console.log('Provider 403/401 stop after one attempt, preserve lyrics and room, no retry or alternate URL.');
        behavior='slow';patch({mv:'8'.repeat(24)});
        await until(()=>sessionDelay,'slow request');
        keys(22,22,22,22,23);
        await until(()=>control===3,'switch off while loading');
        assert.ok(sessionDelay,'controls blocked by media request');
        const previous=publicReads;
        await wait(2700);
        assert.equal(publicReads,previous,'canceled session must not start video');
        assert.deepEqual(reports,[[id,'ready'],[id,'ready'],[redirect,'network'],[broken,'range'],
            [broken,'ready'],['4'.repeat(24),'sessionInvalid'],['5'.repeat(24),'sessionInvalid'],['6'.repeat(24),'sessionHttp'],
            ['7'.repeat(24),'range'],['9'.repeat(24),'codec'],
            ['a'.repeat(24),'denied'],['b'.repeat(24),'denied']]);
        const diagnosticCases=[
            ['bare','sessionInvalid'],['query-only','sessionInvalid'],['invalid-json','sessionInvalid'],
            ['room-stale','sessionStale'],['room-forbidden','sessionStale'],['room-missing','sessionHttp'],
            ['tls','tls'],['timeout','timeout']
        ];
        for(const [i,[reason,expected]] of diagnosticCases.entries()){
            const reportCount=reports.length, starts=sessions, reads=publicReads;
            behavior=reason;
            const selected='c'+String(i).repeat(23);
            patch({mv:selected});
            await until(()=>reports.length>reportCount,'category '+reason);
            assert.deepEqual(reports.at(-1),[selected,expected]);
            if(i===0){await wait(250);snap('invalid-session');}
            assert.equal(sessions,starts+1);
            assert.equal(publicReads,reads);
            assert.equal(audio,1);
        }
        console.log('Root-only, malformed, stale, forbidden, unavailable, TLS and timeout classifications passed without media requests.');
        console.log('Exactly one first-frame or terminal-error report per uncancelled attempt. Older-server failures isolated.');
        console.log('Unselected idle, session binding, no credentials forwarded, manual retry, small 206 windows and cancellation passed.');
    }
    patch({mv:'not-an-id'});await wait(650);snap('failure');
    assert.equal(media().time,null);assert.equal(forbidden,0);assert.equal(audio,1);assert.equal(control,mock?3:2);
    if(!mock)assert.equal(reports.length,0);
    for(const path of ['/api/tv','/api/tv/qr','/api/state','/api/tv/audio','/api/control','mv'])
        assert.ok(versions.has(path),path);
    console.log('Invalid media, end, re-entry, redirect isolation and version headers verified. Range requests:',ranges);
}finally{
    server.closeAllConnections();server.close();trap.closeAllConnections();trap.close();
    if(mock){provider.closeAllConnections();provider.close();adb('reverse','--remove','tcp:19323');}
    adb('shell','am','force-stop',pkg);
    adb('shell','pm','clear',pkg);
    adb('reverse','--remove','tcp:19321');
    adb('reverse','--remove','tcp:19322');
}
