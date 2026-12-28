package app.starmic.tv;

import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.LinearGradient;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.RadialGradient;
import android.graphics.RectF;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.os.SystemClock;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import java.util.ArrayList;
import java.util.Random;

/** A single 16:9 stage with a five percent TV-safe margin. */
final class Stage extends View {
    interface Actions { void call(String name); }
    private static final int WHITE = 0xfffaf8ff, LIGHT = 0xffbabbd0, CORAL = 0xffff876f, AMBER = 0xffffcb91;
    private static final Typeface BOLD = Typeface.create("sans-serif-medium", Typeface.BOLD);
    private static final Typeface REGULAR = Typeface.create("sans-serif", Typeface.NORMAL);
    private static final Typeface MONO = Typeface.create("monospace", Typeface.BOLD);
    private static final Paint.Align LEFT = Paint.Align.LEFT, CENTER = Paint.Align.CENTER, RIGHT = Paint.Align.RIGHT;
    private final Actions handler;
    private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path star = new Path();
    private final Random random = new Random();
    private final ArrayList<Button> controls = new ArrayList<>();
    private final Shader back = new LinearGradient(0, 0, 1920, 1080, 0xff11132a, 0xff0a0b15, Shader.TileMode.CLAMP);
    private final Shader coralGlow = new RadialGradient(524, 515, 705, 0x4dd54e56, 0x00ef553e, Shader.TileMode.CLAMP);
    private final Shader violetGlow = new RadialGradient(1540, 345, 890, 0x413a448f, 0x003a448f, Shader.TileMode.CLAMP);
    private final Shader vinyl = new LinearGradient(-240,-200,210,250,
            new int[]{0xff26264a,0xff17132d,0xff34233f,0xff12122b,0xff292746}, null, Shader.TileMode.CLAMP);
    private final Shader label = new LinearGradient(-118,-100,128,109,
            new int[]{0xffffce9a,0xffff816c,0xffe55267}, null, Shader.TileMode.CLAMP);
    private int focused;
    private String focusedEntry = "";
    private final ControlVisibility visibility = new ControlVisibility();
    private KaraokeLine activeLine;
    private int consumedKey = -1;
    private long shownSecond = -1, shownDuration = -1;
    private String currentClock = "", durationClock = "";
    private float factor=1, offsetX, offsetY;
    private int downOn=-1;
    RoomState room;
    Bitmap qr;
    boolean online, demo, showPair, demoEnabled = true, loggingOut, videoVisible, videoFailed;
    private final Shader videoShade = new LinearGradient(0,0,0,1080,
            new int[]{0xdc080917,0x8f090a19,0x100a0b15,0x160a0b15,0x90070615,0xea080916},
            new float[]{0,.15f,.33f,.44f,.7f,1},Shader.TileMode.CLAMP);
    String connection = "", code = "", error = "", audioStatus = "";
    long errorUntil;

    private static final class Button {
        final String name, text;
        final RectF rect = new RectF();
        Button(String name, String text) { this.name=name; this.text=text; }
    }

    Stage(Context context, Actions handler) {
        super(context);
        this.handler=handler;
        setFocusable(true);
        setFocusableInTouchMode(true);
        requestFocus();
        star.moveTo(0, -1);
        star.cubicTo(.09f,-.25f,.25f,-.09f,1,0);
        star.cubicTo(.25f,.09f,.09f,.25f,0,1);
        star.cubicTo(-.09f,.25f,-.25f,.09f,-1,0);
        star.cubicTo(-.25f,-.09f,-.09f,-.25f,0,-1);
        star.close();
    }

    void reset(boolean demoMode) {
        room = null;
        audioStatus = "";
        demo = demoMode;
        connection = "正在连接";
        online = showPair = loggingOut = false;
        errorUntil = 0;
        code = "";
        qr = null;
        focused = 0;
        consumedKey = downOn = -1;
        activeLine = null;
        updateButtons();
        invalidate();
    }

    private String pictureError="";

    void clearMovieFailure() {
        videoFailed=false;
        if (pictureError.equals(error)) errorUntil=0;
        pictureError="";
    }

    void movieFailure(String category) {
        videoFailed=!"denied".equals(category);
        switch(category) {
            case "denied": pictureError="平台未允许播放此 MV"; break;
            case "sessionInvalid": pictureError="MV 播放信息不完整"; break;
            case "sessionHttp": pictureError="歌房未能获取 MV 授权"; break;
            case "sessionStale": pictureError="MV 授权已失效，请重新点播"; break;
            case "session": pictureError="暂时无法连接 MV 授权服务"; break;
            case "range": pictureError="MV 数据格式不兼容"; break;
            case "codec": pictureError="电视不支持此 MV 编码"; break;
            case "decoder": pictureError="MV 解码失败，请重试"; break;
            case "tls": pictureError="MV 安全连接失败，请检查设备时间"; break;
            case "timeout": pictureError="MV 网络读取超时，请重试"; break;
            case "sessionTimeout": pictureError="MV 播放信息请求超时"; break;
            case "inputStall": pictureError="MV 视频数据加载超时"; break;
            case "timelineStall": pictureError="MV 时间轴异常"; break;
            case "decodeStall": pictureError="MV 首帧解码超时"; break;
            case "surfaceStall": pictureError="MV 画面显示超时"; break;
            case "network": pictureError="MV 网络连接失败，请重试"; break;
            default: pictureError="MV 暂不可用，请重试";
        }
        error=pictureError;
        errorUntil=SystemClock.elapsedRealtime()+3200;
        updateButtons();
        wakeControls();
    }

    private void add(String id, String text) { controls.add(new Button(id, text)); }

    void updateButtons() {
        String prior = focused < controls.size() ? controls.get(focused).name : "";
        boolean playback = online && room != null && room.playing && !showPair;
        visibility.update(playback && !room.paused,playback ? room.entry : "",
                playback ? room.instance : "",SystemClock.elapsedRealtime());
        if (!playback) activeLine = null;
        if (playback && (!room.entry.equals(focusedEntry) || "pause".equals(prior) || "resume".equals(prior)))
            prior = room.paused ? "resume" : "pause";
        focusedEntry = playback ? room.entry : "";
        controls.clear();
        if (!online || room == null) {
            add("reconnect", "重新连接");
            add("discover", "自动发现");
        } else if (!room.playing || showPair) {
            if (room.playing) add("pair", "返回播放");
            if (room.canConnect) add("grant", "连接 QQ 音乐");
            add("refresh", "刷新点歌码");
            if (room.canLogout) add("logout", loggingOut ? "正在退出" : "退出 QQ 音乐");
            if (demo || demoEnabled) add(demo ? "live" : "demo", demo ? "退出演示" : "静音演示");
            add("discover", "自动发现");
        } else {
            if (room.hasPrevious) add("previous", "上一首");
            add(room.paused ? "resume":"pause",room.paused ? "继续":"暂停");
            add("next", "下一首");
            if (room.backing) add("vocal",room.vocal ? "切换伴奏":"切换原唱");
            else if (room.canReduce) add("vocal",room.vocal ? "消人声":"切回原唱");
            add("restart", "重唱");
            if (room.mvAvailable) add("mv", room.mv.isEmpty() ? "打开 MV" : "关闭 MV");
            if (videoFailed && !room.mv.isEmpty()) add("retry-mv", "重试 MV");
            if (room.canConnect) add("grant", "连接 QQ 音乐");
            add("pair", "扫码点歌");
        }
        add("server", "手动输入 IP");
        if (online && room!=null && !playback) add("update", "检查更新");
        focused = playback && room.hasPrevious ? 1 : 0;
        float width = 0;
        for (int i=0; i<controls.size(); i++) {
            Button b = controls.get(i);
            if (b.name.equals(prior)) focused=i;
            width += buttonWidth(b) + 22;
        }
        // Reserve overscan margins, including the focus ring, even when
        // transport controls, sign-in and the QR action all fit in one row.
        float scale = Math.min(1f, 1696f / (width-22));
        float x = 960 - (width-22)*scale/2;
        for (Button b:controls) {
            b.rect.set(x, 921, x+buttonWidth(b)*scale, 1009);
            x = b.rect.right+22*scale;
        }
        announceFocus();
    }

    private int buttonWidth(Button b) { return b.text.length() <= 3 ? 185 : 254; }
    private void announceFocus() {
        if (!controls.isEmpty()) setContentDescription(controls.get(focused).text);
    }

    @Override public boolean onKeyDown(int key, KeyEvent event) {
        if (controls.isEmpty()) return false;
        boolean navigation = key==KeyEvent.KEYCODE_DPAD_LEFT || key==KeyEvent.KEYCODE_DPAD_RIGHT ||
                key==KeyEvent.KEYCODE_DPAD_UP || key==KeyEvent.KEYCODE_DPAD_DOWN ||
                key==KeyEvent.KEYCODE_DPAD_CENTER || key==KeyEvent.KEYCODE_ENTER || key==KeyEvent.KEYCODE_NUMPAD_ENTER;
        if (navigation) {
            if (event.getRepeatCount()==0) consumedKey=-1;
            if (key==consumedKey) return true;
            if (wakeControls()) {
                consumedKey=key;
                return true;
            }
        }
        switch(key) {
            case KeyEvent.KEYCODE_DPAD_LEFT: case KeyEvent.KEYCODE_DPAD_UP:
                focused = Math.max(0, focused-1); break;
            case KeyEvent.KEYCODE_DPAD_RIGHT: case KeyEvent.KEYCODE_DPAD_DOWN:
                focused = Math.min(controls.size()-1, focused+1); break;
            case KeyEvent.KEYCODE_DPAD_CENTER: case KeyEvent.KEYCODE_ENTER: case KeyEvent.KEYCODE_NUMPAD_ENTER:
                if (event.getRepeatCount()==0) performClick();
                return true;
            default: return super.onKeyDown(key,event);
        }
        announceFocus();
        invalidate();
        return true;
    }

    private boolean wakeControls() {
        boolean hidden=visibility.wake(SystemClock.elapsedRealtime());
        invalidate();
        return hidden;
    }

    @Override public boolean onKeyUp(int key, KeyEvent event) {
        if (key==consumedKey) {
            consumedKey=-1;
            return true;
        }
        return super.onKeyUp(key,event);
    }

    @Override public boolean performClick() {
        if (wakeControls()) return true;
        super.performClick();
        if (focused<controls.size()) handler.call(controls.get(focused).name);
        return true;
    }

    @Override public boolean onTouchEvent(MotionEvent event) {
        float x=(event.getX()-offsetX)/factor, y=(event.getY()-offsetY)/factor;
        int hit=-1;
        for (int i=0; i<controls.size(); i++) if (controls.get(i).rect.contains(x,y)) hit=i;
        if (event.getActionMasked()==MotionEvent.ACTION_DOWN) {
            if (wakeControls()) {
                downOn=-1;
                return true;
            }
            downOn=hit;
            if (hit>=0) { focused=hit; announceFocus(); invalidate(); }
        } else if (event.getActionMasked()==MotionEvent.ACTION_UP) {
            if (hit>=0 && hit==downOn && hit==focused) performClick();
            downOn=-1;
        } else if (event.getActionMasked()==MotionEvent.ACTION_CANCEL) downOn=-1;
        return true;
    }

    private Paint fill(int color) {
        paint.setShader(null); paint.setStyle(Paint.Style.FILL);
        paint.setColor(color); return paint;
    }

    private Paint gradient(Shader shader) {
        fill(WHITE); paint.setShader(shader); return paint;
    }

    private Paint stroke(int color, float w) {
        fill(color); paint.setStyle(Paint.Style.STROKE); paint.setStrokeWidth(w);
        paint.setStrokeCap(Paint.Cap.ROUND); return paint;
    }

    private void round(Canvas c, float x, float y, float w, float h, float r, int color) {
        c.drawRoundRect(x,y,x+w,y+h,r,r,fill(color));
    }

    private void text(Canvas c, String line, float x, float baseline, float size,
                      int color, Typeface face, Paint.Align align, float maxWidth) {
        if (line.isEmpty()) return;
        fill(color); paint.setTypeface(face); paint.setTextAlign(align); paint.setTextSize(size);
        float len=paint.measureText(line);
        if (len>maxWidth) paint.setTextSize(size * maxWidth/len);
        c.drawText(line,x,baseline,paint);
    }

    private void sparkle(Canvas c, float x,float y,float r,int color) {
        c.save(); c.translate(x,y); c.scale(r,r); c.drawPath(star,fill(color)); c.restore();
    }

    private void mic(Canvas c, float x, float y, float scale, int body,int stand,int glint) {
        c.save();
        c.translate(x,y); c.scale(scale,scale);
        round(c,-15,-34,30,46,15,body);
        c.drawArc(-25,-16,25,34,0,180,false,stroke(stand,6));
        c.drawLine(0,34,0,45,stroke(stand,6));
        c.drawLine(-12,45,12,45,stroke(stand,6));
        sparkle(c,27,-24,14,glint);
        c.restore();
    }

    private void backdrop(Canvas c) {
        c.drawRect(0,0,1920,1080,gradient(back));
        c.drawRect(0,0,1920,1080,gradient(coralGlow));
        c.drawRect(0,0,1920,1080,gradient(violetGlow));
        random.setSeed(719L);
        for (int i=0;i<112;i++) {
            int x=random.nextInt(1920), y=random.nextInt(1080);
            float r=1+random.nextFloat()*1.5f;
            c.drawCircle(x,y,r,fill((random.nextInt(60)+18)<<24 | 0xffffff));
        }
    }

    private void record(Canvas c, float cx, float cy) {
        c.save();
        c.translate(cx,cy);
        c.drawCircle(0,0,286,fill(0x22f97172));
        c.drawCircle(0,0,270,gradient(vinyl));
        c.drawCircle(0,0,269,stroke(0x5fffb5aa,2));
        for (int r=148;r<265;r+=8) {
            c.drawCircle(0,0,r,stroke(0x12fff0e9,1.5f));
            c.drawArc(-r,-r,r,r,199,43,false,stroke(0x36ffb5c2,2));
            c.drawArc(-r,-r,r,r,16,36,false,stroke(0x26c4abff,2));
        }
        c.drawCircle(0,0,134,gradient(label));
        c.drawCircle(0,0,121,stroke(0x66fff8e3,2));
        mic(c,-6,-7,2.1f,0xff211936,0xff211936,WHITE);
        c.rotate(-18);
        c.drawArc(-422,-92,422,92,128,277,false,stroke(0x6effbcaa,3));
        sparkle(c,369,-44,30,AMBER);
        sparkle(c,-361,48,17,WHITE);
        c.restore();
        sparkle(c,cx+245,cy-220,26,CORAL);
        sparkle(c,cx-224,cy-245,13,AMBER);
        sparkle(c,cx-285,cy+152,25,WHITE);
    }

    private String liveStatus() {
        if (!audioStatus.isEmpty()) return audioStatus;
        if (!room.playbackError.isEmpty()) return room.playbackError;
        if (!room.sourceStatus.isEmpty() && !"就绪".equals(room.sourceStatus)) return room.sourceStatus;
        if (!room.outputReady) return "正在连接";
        if (room.playing && room.paused) return "已暂停";
        return room.providerLabel.isEmpty() ? "在线" : room.providerLabel;
    }

    private void header(Canvas c) {
        mic(c,128,104,.92f,CORAL,WHITE,AMBER);
        text(c,"星麦",185,124,53,WHITE,BOLD,LEFT,124);
        text(c,"StarMic",315,122,46,CORAL,BOLD,LEFT,230);
        String status = !online ? connection : demo ? "静音演示" :
                room != null && room.library ? liveStatus() : "QQ 播放未授权";
        int color = online && demo ? AMBER : LIGHT;
        float width = Math.max(242,Math.min(800,status.length()*34+92));
        if (online && room != null && (room.library || room.demo)) {
            float end = 1824-width-36;
            text(c, "音量  "+room.volume+"%", end,116,32,LIGHT,BOLD,RIGHT,202);
        }
        round(c,1824-width,69,width,70,35,0x14ffffff);
        c.drawCircle(1824-width+38,104,7,fill(online && demo ? AMBER : online ? CORAL : LIGHT));
        text(c,status,1824-width/2+15,116,32,color,BOLD,CENTER,width-80);
    }

    private void pairing(Canvas c) {
        record(c,560,471);
        String status = !online ? "星麦歌房" : room!=null && room.playing ? "正在播放 · "+room.title :
                demo || (room!=null && room.library && room.outputReady) ? "等待点歌" : "星麦歌房";
        if (online && room!=null && !room.roomName.isEmpty()) status = room.roomName;
        text(c,status,560,848,65,WHITE,BOLD,CENTER,864);
        round(c,1105,191,626,678,50,0x18ffffff);
        c.drawRoundRect(1105,191,1731,869,50,50,stroke(0x23ffffff,2));
        text(c,"扫码点歌",1418,282,49,WHITE,BOLD,CENTER,480);
        round(c,1228,331,380,380,22,0xffffffff);
        if (qr!=null && !code.isEmpty() && online) {
            paint.setFilterBitmap(false);
            c.drawBitmap(qr,null,new RectF(1240,343,1596,699),fill(WHITE));
        } else {
            mic(c,1408,502,2.8f,CORAL,0xff17172b,AMBER);
        }
        String digits = code.length()==6 && online ? code.substring(0,3)+" "+code.substring(3) : "··· ···";
        text(c,digits,1418,821,84,AMBER,MONO,CENTER,520);
    }

    private void songInfo(Canvas c) {
        String variant=room.canReduce ? (room.vocal ? "原唱" : "消人声") :
                room.backing ? (room.vocal ? "原唱" : "伴奏") : "";
        if (videoVisible) {
            text(c,room.title,99,218,46,WHITE,BOLD,LEFT,900);
            String subtitle=variant.isEmpty() ? room.artist : room.artist+"  ·  "+variant;
            text(c,subtitle,100,267,32,0xffeeeef4,REGULAR,LEFT,930);
            if (!room.next.isEmpty()) text(c,"下一首  "+room.next,1819,211,33,WHITE,REGULAR,RIGHT,680);
            return;
        }
        text(c,room.title,99,254,58,WHITE,BOLD,LEFT,925);
        float artistStart = 100;
        if (!variant.isEmpty()) {
            float badge = variant.length() == 3 ? 140 : 112;
            round(c,100,273,badge,56,22,room.vocal ? 0x23ffffff : 0x32ff866f);
            text(c,variant,100+badge/2,313,31,room.vocal ? WHITE : AMBER,BOLD,CENTER,badge-18);
            artistStart += badge+24;
        }
        text(c,room.artist,artistStart,314,36,LIGHT,REGULAR,LEFT,1020-artistStart);
        if (!room.next.isEmpty()) text(c,"下一首  "+room.next,1819,249,35,LIGHT,REGULAR,RIGHT,680);
    }

    private void playback(Canvas c,float controls) {
        long pos=room.position();
        int index=Timeline.line(room.times,pos);
        if (videoVisible) {
            movieLyrics(c,index,pos,controls);
            return;
        }
        if (room.lines.length==0) {
            activeLine=null;
            text(c,"暂无歌词",960,564,82,WHITE,BOLD,CENTER,1540);
            return;
        }
        if (index<0) {
            text(c,"●   ●   ●",960,555,43,CORAL,BOLD,CENTER,1460);
            text(c,room.lines[0],960,727,65,0xffd3d1e3,BOLD,CENTER,1590);
            return;
        }
        if (activeLine==null || !activeLine.matches(room,index))
            activeLine=new KaraokeLine(room,index,BOLD);
        long span=room.lineEnd(index)-room.times[index];
        float transition=span>0 ? Math.min(260f,span/3f) : 260f;
        float entered=ControlVisibility.ease(Math.min(1f,(pos-room.times[index])/transition));
        float lift=(1-entered)*26;
        if (index>=1) text(c,room.lines[index-1],960,405+lift,48+12*(1-entered),
                ((int)(209-entered*72)<<24)|0x00c8c5d8,REGULAR,CENTER,1510);
        activeLine.draw(c,pos,572+lift,entered);
        if (index+1<room.lines.length) text(c,room.lines[index+1],960,729+lift,65,
                ((int)(110+entered*126)<<24)|0x00dbd9ee,BOLD,CENTER,1570);
    }

    private void movieLyrics(Canvas c,int index,long pos,float controls) {
        if (room.lines.length==0) return;
        float base=854-192*controls;
        if (index>=0) {
            if (activeLine==null || !activeLine.matches(room,index))
                activeLine=new KaraokeLine(room,index,BOLD);
            long span=room.lineEnd(index)-room.times[index];
            float transition=span>0 ? Math.min(260f,span/3f) : 260f;
            float entered=ControlVisibility.ease(Math.min(1f,(pos-room.times[index])/transition));
            c.save();
            float baseline=base+14*(1-entered);
            c.scale(.79f,.79f,960,baseline);
            activeLine.draw(c,pos,baseline,entered,true);
            c.restore();
        }
        if (index+1<room.lines.length) text(c,room.lines[index+1],960,base+123,53,
                0xffe5e4ee,BOLD,CENTER,1560);
    }

    private void progress(Canvas c) {
        long pos=room.position();
        if (shownSecond!=pos/1000) {
            shownSecond=pos/1000;
            currentClock=Timeline.clock(pos);
        }
        if (shownDuration!=room.duration) {
            shownDuration=room.duration;
            durationClock=room.duration>0 ? Timeline.clock(room.duration) : "--:--";
        }
        text(c,currentClock,100,842,32,WHITE,MONO,LEFT,141);
        text(c,durationClock,1820,842,32,WHITE,MONO,RIGHT,141);
        float f=room.duration>0 ? Math.min(1f,(float)pos/room.duration) : 0;
        round(c,258,823,1404,10,5,0x32ffffff);
        round(c,258,823,1404*f,10,5,CORAL);
        c.drawCircle(258+1404*f,828,12,fill(WHITE));
    }

    private void buttons(Canvas c) {
        for (int i=0;i<controls.size();i++) {
            Button b=controls.get(i);
            RectF r=b.rect;
            if (i==focused)
                c.drawRoundRect(r.left-7,r.top-7,r.right+7,r.bottom+7,55,55,stroke(0xfffaa18b,3));
            c.drawRoundRect(r,46,46,fill(i==focused?CORAL:0x1effffff));
            text(c,b.text,r.centerX(),r.centerY()+13,34,i==focused?0xff1b1422:WHITE,
                    BOLD,CENTER,r.width()-38);
        }
    }

    @Override protected void onDraw(Canvas c) {
        super.onDraw(c);
        factor=Math.min(getWidth()/1920f,getHeight()/1080f);
        offsetX=(getWidth()-1920*factor)/2;
        offsetY=(getHeight()-1080*factor)/2;
        boolean singing=online && room!=null && room.playing && !showPair;
        boolean movie=videoVisible && singing;
        if (!movie) c.drawColor(0xff0e0f1d);
        c.save(); c.translate(offsetX,offsetY);c.scale(factor,factor);
        if (movie) c.drawRect(0,0,1920,1080,gradient(videoShade));
        else backdrop(c);
        long now=SystemClock.elapsedRealtime();
        float opacity=singing ? visibility.opacity(now) : 1;
        if (singing) {
            // The two rows slide as one group. Only the status row fades.
            // Lyrics and the video texture stay outside this translation.
            c.save();
            c.translate(0,-ControlVisibility.songLift(movie,opacity));
            if (opacity>0) {
                if (opacity<1) c.saveLayerAlpha(60,42,1860,165,Math.round(opacity*255));
                header(c);
                if (opacity<1) c.restore();
            }
            songInfo(c);
            c.restore();
            playback(c,opacity);
        } else {
            header(c);
            pairing(c);
        }
        if (opacity>0) {
            if (opacity<1) {
                c.saveLayerAlpha(0,770,1920,1060,(int)(opacity*255));
                c.translate(0,(1-opacity)*15);
            }
            if (singing) progress(c);
            buttons(c);
            if (opacity<1) c.restore();
        }
        if (singing && visibility.animating(now)) postInvalidateOnAnimation();
        else if (singing && !room.paused) postInvalidateDelayed(24);
        if (errorUntil>now) {
            round(c,488,745,944,100,38,0xf0282138);
            text(c,error,960,810,39,WHITE,BOLD,CENTER,857);
        }
        c.restore();
    }
}
