// Run with a dedicated 1920x1080 StarMicFirstFrame AVD. All inputs are synthetic.
// node tests/first-frame-emulator.mjs emulator-5650 old|current paced|zero|natural
import assert from 'node:assert/strict';
import {execFile,execFileSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {readFileSync,writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {setTimeout as wait} from 'node:timers/promises';
import {promisify} from 'node:util';
const [serial,name,mode]=process.argv.slice(2);
assert.match(serial,/^emulator-\d+$/);
assert.match(name,/^[A-Za-z0-9_-]+$/);
assert.match(mode,/^(paced|natural|zero)$/);
const prefix='build/frame-'+name+'-'+mode,apk=prefix+'.apk';
const baseline=name==='old';
const failExpected=(baseline&&mode==='paced')||mode==='zero';
const manifest=readFileSync('AndroidManifest.xml','utf8').match(/android:versionName="([^"]+)"/)[1];
assert.equal(execFileSync('unzip',['-p',apk,'res/raw/frame_probe.txt']).toString(),'synthetic-first-frame-'+mode);
const adb=async(...args)=>(await promisify(execFile)('adb',['-s',serial,...args],{encoding:'buffer',maxBuffer:14*1024*1024})).stdout;
const shell=async(...args)=>(await adb('shell',...args)).toString().trim();
assert.ok(['StarMicFirstFrame','StarMicFirstFrameRelock'].includes(await shell('getprop','ro.boot.qemu.avd_name')));
const pkg='app.starmic.tv';
const token=randomUUID(),clip=readFileSync('build/first-frame.mp4'),id='a01b23c45d67890ef1234567';
const room={version:1,mode:'library',connected:true,outputReady:true,queue:[],
    paused:false,vocal:true,volume:71,sourceStatus:'就绪',providerLabel:'测试资料库',
    canReduce:true,hasPrevious:false,canSeek:true,positionMs:1400,instance:'one',
    mv:id,mvOnline:true,mvOffsetMs:0,
    current:{id:'test',entryId:'e1',title:'山谷晨光',artist:'星麦',durationMs:40000,mvAvailable:true},
    lyrics:[{atMs:0,text:'日出画面测试'},{atMs:6200,text:'按歌曲进度同步'},{atMs:16500,text:'下一段测试'}]};
const pairing={code:'123456',expiresIn:250,joinUrl:'http://127.0.0.1',demoEnabled:false};
const png='iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==';
let start=0,epoch=0;
const elapsed=()=>Date.now()-start;
const state=()=>({...room,positionMs:room.positionMs+(room.paused?0:Date.now()-epoch)});
function pause(value) {
    Object.assign(room,state(),{paused:value,version:room.version+1});
    epoch=Date.now();
}
const results={name,mode,sessionCount:0,ranges:0,audio:0,reports:[],samples:[]};
const provider=createServer(async(req,res)=>{
    assert.equal(req.url,'/clock');
    for (const k of ['authorization','cookie','referer','x-starmic-version','proxy-authorization','origin'])assert.ok(!req.headers[k]);
    const m=/^bytes=(\d+)-(\d+)$/.exec(req.headers.range||'');
    assert.ok(m);
    const from=Number(m[1]),end=Number(m[2]);
    assert.ok(from>=0&&from<=end&&end<clip.length);
    const jitter=[82,45,113,71];
    await wait(jitter[results.ranges++%jitter.length]);
    res.writeHead(206,{'Content-Type':'video/mp4','Content-Length':end-from+1,
        'Content-Range':'bytes '+from+'-'+end+'/'+clip.length});
    for(let index=from;index<=end&&!res.destroyed;index+=65536){
        res.write(clip.subarray(index,Math.min(index+65536,end+1)));
        if(index+65536<=end)await wait(15+index/65536%3*9);
    }
    res.end();
});
const server=createServer(async(req,res)=>{
    const url=new URL(req.url,'http://localhost');
    const reply=value=>res.end(JSON.stringify(value));
    if(url.pathname==='/api/tv'){
        start=epoch=Date.now();
        results.version=req.headers['x-starmic-version'];
        return reply({...pairing,state:state(),token});
    }
    if(url.pathname==='/api/tv/update'){res.writeHead(404);return res.end()}
    assert.ok(req.headers.authorization==='Bearer '+token);
    if(url.pathname==='/api/tv/audio'){
        results.audio++;
        res.writeHead(200,{'Content-Type':'application/octet-stream'});res.write('SM01');
        const timer=setInterval(()=>res.write(Buffer.alloc(5)),2000);
        res.on('close',()=>clearInterval(timer));return;
    }
    if(url.pathname==='/api/state'){
        const since=Number(url.searchParams.get('since'));
        for(let n=0;n<375&&since===room.version&&!res.destroyed;n++)await wait(40);
        if(!res.destroyed)reply(state());return;
    }
    if(url.pathname==='/api/tv/qr'){res.setHeader('Content-Type','image/png');return res.end(Buffer.from(png,'base64'))}
    if(url.pathname==='/api/tv/mv/'+id+'/session'){
        results.sessionCount++;
        await wait(650);
        return reply({url:'https://synthetic.fixture.qq.com/clip.mp4?test=fixture-only',id,size:clip.length,
            durationMs:22000,format:265,quality:'720p'});
    }
    if(url.pathname==='/api/tv/mv/'+id+'/report'){
        let raw='';for await(const c of req)raw+=c;
        const data=JSON.parse(raw);assert.equal(data.entryId,room.current.entryId);
        results.reports.push({action:data.action,elapsed:elapsed(),positionMs:state().positionMs,paused:room.paused});
        return reply({ok:true});
    }
    assert.fail('unexpected request');
});
async function sample(label) {
    const pos=state().positionMs,at=elapsed();
    const b=await adb('exec-out','screencap');
    const w=b.readUInt32LE(0),h=b.readUInt32LE(4);assert.equal(w,1920);assert.equal(h,1080);
    const header=b.length-w*h*4;assert.ok(header>=12&&header<=20);
    let count=0,xsum=0;
    for(let y=339;y<453;y+=2)for(let x=110;x<1810;x+=2){
        const p=header+(y*w+x)*4;
        if(b[p]>220&&b[p+1]>213&&b[p+2]<210&&b[p+2]>150){count++;xsum+=x;}
    }
    const videoMs=count>1000 ? Math.round((xsum/count/w-.19)*1000/.027):null;
    const data={label,elapsed:at,positionMs:pos,videoMs,lagMs:videoMs===null?null:pos-videoMs};
    console.log(data);results.samples.push(data);
    writeFileSync(prefix+'-'+label+'.png',await adb('exec-out','screencap','-p'));
    return data;
}
const until=async (condition,millis=8000)=>{
    const deadline=Date.now()+millis;
    while(!condition()&&Date.now()<deadline)await wait(100);
    return condition();
};
await new Promise(done=>server.listen(19471,'127.0.0.1',done));
await new Promise(done=>provider.listen(19472,'127.0.0.1',done));
try {
    await adb('reverse','tcp:19321','tcp:19471');
    await adb('reverse','tcp:19323','tcp:19472');
    await adb('install','-r',apk);
    await shell('pm','clear',pkg);
    await shell('am','start','-W','-n',pkg+'/.MainActivity');
    assert.ok(await until(()=>start>0));
    const pid=await shell('pidof',pkg);
    assert.equal(results.version,baseline?'0.8.1':manifest);
    // Choose the first screenshot only after the visibility callback when
    // success is expected. Still require a bounded, unpaused first frame.
    if(!failExpected)assert.ok(await until(()=>results.reports.length>0,8000),'no first frame within 8s');
    await until(()=>elapsed()>=4600);
    const first=await sample('startup');
    await until(()=>elapsed()>=(mode==='zero'?11000:Math.max(8300,first.elapsed+3200)),14000);
    const later=await sample('running');
    results.beforePause=results.reports.slice();
    results.pauseAt=elapsed();pause(true);
    const recovered=await until(()=>results.reports.length>0,7500);
    if(mode==='paced'&&!baseline)await wait(4000);
    await wait(350);
    const frozen=await sample('paused');
    results.decode=(await adb('logcat','-d','--pid='+pid,'StarMicProbe:I','*:S')).toString().split('\n')
        .map(s=>s.match(/frames=(\d+) elapsed=(\d+) pts=(\d+) size=(\d+)/)).filter(Boolean)
        .map(([,frames,ms,pts,size])=>({frames:+frames,ms:+ms,pts:+pts,size:+size}));
    console.log('decoded',results.decode.at(-1),'reports',results.reports);
    assert.ok(results.decode.length>2);
    assert.equal(results.audio,1);
    assert.equal(results.sessionCount,1);
    if(failExpected){
        assert.equal(first.videoMs,null);assert.equal(later.videoMs,null);
        if(mode==='paced'){
            assert.equal(results.beforePause.length,0);
            assert.ok(recovered&&results.reports[0].action==='ready'&&results.reports[0].paused);
            assert.ok(frozen.videoMs!==null&&Math.abs(frozen.lagMs)<300);
        }else{
            assert.equal(frozen.videoMs,null);
            assert.ok(results.decode.every(x=>x.size===0));
            assert.ok(!results.reports.some(r=>r.action==='ready'),'never report a buffer as visible');
            if(!baseline)assert.deepEqual(results.beforePause.map(r=>r.action),['timeout']);
        }
    } else {
        assert.deepEqual(results.beforePause.map(r=>r.action),['ready']);
        assert.ok(first.videoMs!==null&&later.videoMs!==null);
        assert.ok(later.videoMs-first.videoMs>900,'picture should continue advancing');
        assert.ok(frozen.videoMs!==null);
    }
} finally {
    writeFileSync(prefix+'.json',JSON.stringify(results,null,2));
    server.closeAllConnections();server.close();provider.closeAllConnections();provider.close();
    await shell('am','force-stop',pkg);await shell('pm','clear',pkg);
    await adb('reverse','--remove','tcp:19321');await adb('reverse','--remove','tcp:19323');
}
