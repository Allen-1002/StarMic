// A purpose-made silent test pattern. The moving disk is also a measurable
// clock: x / width = 0.19 + 0.027 * seconds. No external assets or media.
import {spawn} from 'node:child_process';
import {once} from 'node:events';
import {mkdirSync} from 'node:fs';
const w=768,h=432,fps=20;
mkdirSync('build',{recursive:true});
const enc=spawn('ffmpeg',['-nostdin','-loglevel','error','-y','-f','rawvideo',
    '-pix_fmt','rgb24','-s',w+'x'+h,'-r',String(fps),'-i','pipe:0','-an','-c:v','libx264',
    '-pix_fmt','yuv420p','-crf','14','-g','20','-movflags','+faststart','build/clock.mp4'],
    {stdio:['pipe','ignore','inherit']});
const complete=once(enc,'exit');
const mix=(a,b,f)=>a+(b-a)*f;
const clamp=f=>Math.max(0,Math.min(1,f));
const gradient=[[13,16,58],[59,52,131],[200,95,140],[255,158,104],[70,47,117],[16,15,47]];
const ink=[[111,70,138],[64,52,115],[35,32,81],[13,17,52]];
for(let frame=0;frame<22*fps;frame++){
    const buf=Buffer.alloc(w*h*3);
    const t=frame/fps,sx=w*(.19+.027*t),sy=h*.393;
    const ridge=Array.from({length:4},(_,i)=>Array.from({length:w},(_,x)=>{
        const u=x+(i+1)*t*3;
        return h*(.55+i*.079)+Math.sin(u*.012+2*i)*27+Math.sin(u*.035+i)*8+Math.sin(u*.063-i)*5
            +Math.cos(u*.157)*2+Math.cos(u*.31);
    }));
    for(let y=0;y<h;y++){
        const r=y*5/h,index=Math.floor(r),frac=r-index;
        let rgb=gradient[index].map((v,i)=>mix(v,gradient[index+1][i],frac));
        for(let x=0;x<w;x++){
            const dx=x-sx,dy=y-sy;
            const r2=dx*dx+dy*dy;
            let layer=3;
            while(layer>=0&&y<ridge[layer][x])layer--;
            const glow=Math.exp(-r2/15500),k=(y*w+x)*3;
            if(layer>=0) {
                const c=ink[layer];
                const a=layer===0?glow*25:0;
                buf[k]=c[0]+a;buf[k+1]=c[1]+a;buf[k+2]=c[2]+a;
            }else if(r2<35*35){
                buf[k]=255;buf[k+1]=246;buf[k+2]=204;
            }else{
                const ring=Math.abs(r2-49*49)<52 ? 27:0;
                buf[k]=Math.min(255,rgb[0]+glow*80+ring);
                buf[k+1]=Math.min(210,rgb[1]+glow*46+ring);
                buf[k+2]=Math.min(255,rgb[2]+glow*23+ring);
            }
        }
    }
    for(let i=1;i<=260;i++){
        const x=Math.floor(w*(i*.61803398875%1));
        const y=Math.floor((.5+.5*Math.cos(i*7.01))*h*.39);
        const amount=clamp(.45+.44*Math.sin(t*1.6+i));
        for(let channel=0;channel<3;channel++){
            const k=(y*w+x)*3+channel;
            buf[k]=mix(buf[k],255,amount);
        }
    }
    if(!enc.stdin.write(buf))await once(enc.stdin,'drain');
}
enc.stdin.end();
const [exit]=await complete;
if(exit!==0)throw Error('Could not encode test clip');
