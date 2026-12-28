// Local-only initial, unpaused, mid-song test. See tests/interleaved-clip.sh.
// Args: emulator-5654 <build name> fast|edge|slow|near <expect ready|timeout|measure>
import assert from 'node:assert/strict';
import {execFile,execFileSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {readFileSync,writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {setTimeout as wait} from 'node:timers/promises';
import {promisify} from 'node:util';
const [serial,name,mode,expected='ready',layout='tail']=process.argv.slice(2);
assert.match(layout,/^(tail|head|video)$/);
assert.match(serial,/^emulator-\d+$/);
assert.match(name,/^[A-Za-z0-9_-]+$/);
assert.match(mode,/^(edge|slow|fast|near)$/);
assert.match(expected,/^(ready|timeout|measure)$/);
const prefix='build/preroll-'+name+'-'+mode+(layout==='tail'?'':'-'+layout),apk='build/preroll-'+name+'.apk';
const manifest=readFileSync('AndroidManifest.xml','utf8').match(/android:versionName="([^"]+)"/)[1];
assert.equal(execFileSync('unzip',['-p',apk,'res/raw/preroll_probe.txt']).toString(),'synthetic-interleaved');
const adb=async(...args)=>(await promisify(execFile)('adb',['-s',serial,...args],{encoding:'buffer',maxBuffer:14*1024*1024})).stdout;
const shell=async(...args)=>(await adb('shell',...args)).toString().trim();
assert.equal(await shell('getprop','ro.boot.qemu.avd_name'),'StarMicPreroll');
const pkg='app.starmic.tv';
const suffix=layout==='head'?'-faststart':layout==='video'?'-video-only':'';
const token=randomUUID(),clip=readFileSync('build/interleaved'+suffix+'.mp4'),id='a01b23c45d67890ef1234567';
const room={version:1,mode:'library',connected:true,outputReady:true,queue:[],
    paused:false,vocal:true,volume:71,sourceStatus:'就绪',providerLabel:'测试资料库',
    canReduce:true,hasPrevious:false,canSeek:true,positionMs:mode==='near'?9400:16900,instance:'one',
    mv:id,mvOnline:true,mvOffsetMs:240,
    current:{id:'test',entryId:'e1',title:'山谷晨光',artist:'星麦',durationMs:44000,mvAvailable:true},
    lyrics:[{atMs:0,text:'日出画面测试'},{atMs:6200,text:'按歌曲进度同步'},{atMs:16500,text:'下一段测试'}]};
const pairing={code:'123456',expiresIn:250,joinUrl:'http://127.0.0.1',demoEnabled:false};
const png='iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAAAAACPAi4CAAAAOklEQVR4nO3OsQkAMAwDQe+/dNK7S2FiwakVHF/VdtpefwAAkAsEJgMAgCFgXxEAAPgFBCYDAIAZ4ALbnvhqb5jW6AAAAABJRU5ErkJggg==';
const moov=clip.indexOf(Buffer.from('moov'));
assert.ok(moov>0 && (layout==='head'?moov<1024:moov>clip.length-250000),'unexpected movie metadata position');
let start=0,epoch=0;
const mbps=mode==='fast'?30:mode==='edge'?5.15:4.2;
const elapsed=()=>Date.now()-start;
const state=()=>({...room,positionMs:room.positionMs+(room.paused?0:Date.now()-epoch)});
const results={name,mode,mbps,layout,moov,size:clip.length,sessionCount:0,ranges:[],bytesSent:0,audio:0,reports:[],samples:[]};
const provider=createServer(async(req,res)=>{
    assert.equal(req.url,'/clock');
    for (const k of ['authorization','cookie','referer','x-starmic-version','proxy-authorization','origin'])assert.ok(!req.headers[k]);
    const m=/^bytes=(\d+)-(\d+)$/.exec(req.headers.range||'');
    assert.ok(m);
    const from=Number(m[1]),end=Number(m[2]);
    assert.ok(from>=0&&from<=end&&end<clip.length);
    const jitter=[80,48,117,71], latency=jitter[results.ranges.length%jitter.length];
    const request={at:elapsed(),from,end,bytes:0,latency};
    results.ranges.push(request);
    await wait(latency);
    if(res.destroyed)return;
    res.writeHead(206,{'Content-Type':'video/mp4','Content-Length':end-from+1,
        'Content-Range':'bytes '+from+'-'+end+'/'+clip.length});
    const origin=Date.now();
    for(let index=from;index<=end&&!res.destroyed;index+=65536){
        const part=clip.subarray(index,Math.min(index+65536,end+1));
        const due=origin+Math.round((request.bytes+part.length)*8/1000/mbps);
        await wait(Math.max(0,due-Date.now()));
        if(res.destroyed)break;
        request.bytes+=part.length;
        results.bytesSent+=part.length;
        res.write(part);
    }
    request.until=elapsed();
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
            durationMs:44000,format:265,quality:'720p'});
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
    let videoMs=count>1000 ? Math.round((xsum/count/w-.19)*1000/.027):null;
    const target=pos+room.mvOffsetMs;
    if(videoMs!==null&&target-videoMs>20500)videoMs+=22000;
    const data={label,elapsed:at,positionMs:pos,videoMs,lagMs:videoMs===null?null:target-videoMs};

    console.log(data);results.samples.push(data);
    // Compress the exact sampled raw RGBA frame on the host. A second in-AVD
    // PNG encoding pass both shifts the evidence by seconds and perturbs timing.
    execFileSync('ffmpeg',['-v','error','-y','-f','rawvideo','-pix_fmt','rgba','-s',w+'x'+h,'-i','pipe:0',
        '-frames:v','1','-compression_level','1',prefix+'-'+label+'.png'],{input:b.subarray(header)});
    return data;
}
const until=async (condition,millis=8000)=>{
    const deadline=Date.now()+millis;
    while(!condition()&&Date.now()<deadline)await wait(100);
    return condition();
};
await new Promise(done=>server.listen(19481,'127.0.0.1',done));
await new Promise(done=>provider.listen(19482,'127.0.0.1',done));
try {
    await adb('reverse','tcp:19321','tcp:19481');
    await adb('reverse','tcp:19323','tcp:19482');
    await adb('install','-r',apk);
    await shell('pm','clear',pkg);
    await shell('am','start','-W','-n',pkg+'/.MainActivity');
    assert.ok(await until(()=>start>0));
    const pid=await shell('pidof',pkg);
    assert.equal(results.version,['old','cache'].includes(name)?'0.8.2':manifest);
    await until(()=>elapsed()>=5000);
    await sample('preroll');
    await until(()=>results.reports.length>0,13000);
    await wait(600);
    const first=await sample('result');
    if(results.reports[0]?.action==='ready'){
        await wait(2200);
        await sample('later');
    }
    const eventText=(await adb('logcat','-d','--pid='+pid,'PrerollProbe:I','*:S')).toString();
    results.trace=eventText.split('\n').map(s=>s.match(/PrerollProbe:\s*(\w+) (\d+) (\d+) (-?\d+) (-?\d+) (\d+)/)).filter(Boolean)
        .map(([,event,t,frames,target,pts,bytes])=>({event,ms:+t,frames:+frames,target:+target,pts:+pts,size:+bytes}));
    const frequency=new Map();
    for(const {from} of results.ranges)frequency.set(from,(frequency.get(from)||0)+1);
    results.hot=[...frequency.entries()].sort((a,b)=>b[1]-a[1]).slice(0,3);
    const frames=results.trace.filter(x=>x.event==='frame');
    results.timing={phases:results.trace.filter(x=>x.event!=='frame'),first:frames[0],last:frames.at(-1)};
    console.log(JSON.stringify({outcome:results.reports,ranges:results.ranges.length,bytesSent:results.bytesSent,hot:results.hot,...results.timing}));
    assert.equal(results.audio,1);
    assert.equal(results.sessionCount,1);
    assert.ok(results.trace.length>2,'missing test-only timing data');
    assert.ok(results.reports.every(x=>!x.paused));
    if(expected!=='measure')assert.deepEqual(results.reports.map(x=>x.action),[expected]);
    if(expected==='timeout') {
        assert.equal(first.videoMs,null);
        assert.ok(frames.length>2,'must be decoding during starvation');
    } else if(expected==='ready'){
        assert.ok(first.videoMs!==null);
        const next=results.samples.at(-1);
        assert.ok(next.videoMs!==null&&next.videoMs-first.videoMs>400,'moving picture after first report');
    }
} finally {
    writeFileSync(prefix+'.json',JSON.stringify(results,null,2));
    server.closeAllConnections();server.close();provider.closeAllConnections();provider.close();
    await shell('am','force-stop',pkg);await shell('pm','clear',pkg);
    await adb('reverse','--remove','tcp:19321');await adb('reverse','--remove','tcp:19323');
}
