package app.starmic.tv;

import android.content.Context;
import android.graphics.Matrix;
import android.graphics.SurfaceTexture;
import android.media.MediaCodec;
import android.media.MediaExtractor;
import android.media.MediaFormat;
import android.os.SystemClock;
import android.view.Surface;
import android.view.TextureView;

import java.io.IOException;
import java.nio.ByteBuffer;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/** Silent background only. A clip can never acquire audio focus or advance the queue. */
final class MovieLayer extends TextureView implements TextureView.SurfaceTextureListener {
    private final Stage stage;
    private final ExecutorService decoder = Executors.newSingleThreadExecutor(
            task -> new Thread(task,"starmic-picture"));
    private RoomClient owner;
    private RoomState latest;
    private Job job;
    private String deniedClip, deniedEntry, deniedInstance;

    MovieLayer(Context context, Stage stage) {
        super(context);
        this.stage = stage;
        setFocusable(false);
        setClickable(false);
        setOpaque(false);
        setSurfaceTextureListener(this);
    }

    void sync(RoomClient client, RoomState state) {
        if (job != null && (owner!=client || state==null || !job.matches(state))) stop();
        latest = state;
        owner = client;
        // A rejected grant remains closed across surface recreation, room
        // refreshes and reconnects. Only a changed selection clears the latch.
        if (state!=null && deniedClip!=null) {
            if (state.mvOnline && deniedClip.equals(state.mv) && deniedEntry.equals(state.entry)
                    && deniedInstance.equals(state.instance)) return;
            deniedClip=deniedEntry=deniedInstance=null;
        }
        if (state==null || client==null || state.mv.isEmpty() || !isAvailable()) return;
        if (job!=null) {
            job.update(state);
            return;
        }
        SurfaceTexture texture = getSurfaceTexture();
        if (texture==null) return;
        job = new Job(client,state,texture);
        decoder.execute(job);
    }

    // Only transient counters for the currently selected picture. Never
    // include a URL, account identifier, queue key, title or exception.
    void dump(java.io.PrintWriter out) {
        Job j=job;
        if (j==null) return;
        VideoInput reader=j.input;
        out.println("StarMicPicture frames="+j.decoded+" submitted="+j.submitted+
                " visible="+j.visible+" seeks="+j.seeks+" firstMs="+j.firstMs+
                " problem="+j.problem+(reader==null?j.endCounters:reader.counters()));
    }

    void retry() {
        if (job==null || !stage.videoFailed || owner==null || latest==null || latest.mv.isEmpty()) return;
        RoomClient current=owner;
        RoomState selected=latest;
        stop();
        sync(current,selected);
        stage.updateButtons();
        stage.invalidate();
    }

    void stop() {
        stage.clearMovieFailure();
        latest = null;
        owner = null;
        if (job!=null) job.cancel();
        job = null;
        setShown(false);
    }

    void destroy() {
        stop();
        decoder.shutdownNow();
    }

    private void setShown(boolean value) {
        if (stage.videoVisible==value) return;
        stage.videoVisible = value;
        stage.invalidate();
    }

    private void fit() {
        if (job==null || job.aspect<=0 || getWidth()==0 || getHeight()==0) return;
        float scale = job.aspect*getHeight()/getWidth();
        Matrix m = new Matrix();
        m.setScale(Math.min(scale,1),Math.min(1/scale,1),getWidth()/2f,getHeight()/2f);
        setTransform(m);
    }

    @Override public void onSurfaceTextureAvailable(SurfaceTexture t,int w,int h) { sync(owner,latest); }
    @Override public void onSurfaceTextureSizeChanged(SurfaceTexture t,int w,int h) { fit(); }
    @Override public boolean onSurfaceTextureDestroyed(SurfaceTexture t) {
        if (job!=null) job.cancel();
        job=null;
        stage.clearMovieFailure();
        setShown(false);
        return true;
    }
    @Override public void onSurfaceTextureUpdated(SurfaceTexture t) {
        if (job!=null && job.hasFrame && !job.cancelled && job.texture==t) {
            job.latchedAt=SystemClock.elapsedRealtime();
            if (++job.visible==1) job.firstMs=job.latchedAt-job.created;
            setShown(true);
            // A decoder output buffer alone does not prove a visible frame.
            job.report("ready");
        }
    }

    private final class Job implements Runnable {
        final RoomClient client;
        final SurfaceTexture texture;
        volatile RoomState state;
        volatile long revision;
        volatile boolean cancelled, hasFrame;
        volatile VideoInput input;
        float aspect;
        boolean readyReported, failedReported;
        volatile long latchedAt;
        volatile long lastPicturePts=-1;
        private long watchSince;
        private long durationMs;
        final long created=SystemClock.elapsedRealtime();
        volatile long submitted, decoded;
        long visible, firstMs=-1;
        volatile int seeks;
        String problem="none";
        volatile String endCounters="";
        // The decoder thread publishes timestamps only. No URLs, media, or
        // account data are needed to distinguish seeking, loading and display.
        private volatile long lastPreroll;
        private volatile boolean inExtractor;
        private volatile boolean waitingForClock;

        private final Runnable watchdog = new Runnable() {
            @Override public void run() {
                if (job!=Job.this || cancelled || failedReported) return;
                long now=SystemClock.elapsedRealtime(), pos=target();
                // Paused pictures, the lead-in and a shorter video are allowed
                // to hold still. A decoded buffer is not proof of display.
                if (pos<0 || (durationMs>0 && pos>=durationMs) ||
                        (state.paused && hasFrame && latchedAt>0)) {
                    watchSince=now;
                } else if (VideoPacer.stalled(now,watchSince,latchedAt,lastPreroll,hasFrame)) {
                    // The picture deadline is independent of socket timeouts.
                    // Never report a decoder/render stall as a failed connection.
                    String problem=hasFrame ? "surfaceStall" :
                            waitingForClock ? "timelineStall" :
                            inExtractor ? "inputStall" : "decodeStall";
                    job.problem=problem;
                    report("timeout");
                    cancel();
                    setShown(false);
                    stage.movieFailure(problem);
                    return;
                }
                postDelayed(this,500);
            }
        };

        // Both callers run on the UI thread. Ignore superseded attempts.
        void report(String result) {
            if (!state.mvOnline || cancelled || job!=this || failedReported) return;
            if ("ready".equals(result)) {
                if (readyReported) return;
                readyReported=true;
            } else {
                // A later read or decode error supersedes a successful first frame.
                failedReported=true;
            }
            client.reportPicture(state.mv,state.entry,result);
        }

        Job(RoomClient client, RoomState state, SurfaceTexture texture) {
            this.client=client;
            this.state=state;
            this.texture=texture;
        }
        boolean matches(RoomState next) {
            return state.mvOnline==next.mvOnline && state.mv.equals(next.mv) && state.entry.equals(next.entry)
                    && state.instance.equals(next.instance);
        }
        void update(RoomState next) {
            long pos=next.position();
            boolean seek = next.mvOffsetMs!=state.mvOffsetMs ||
                    Math.abs(pos-state.position())>450 ||
                    (next.paused && !state.paused && (!hasFrame ||
                     Math.abs(VideoPolicy.target(pos,next.mvOffsetMs)-lastPicturePts)>150));
            state=next;
            if (seek) {
                watchSince=SystemClock.elapsedRealtime();
                revision++;
            }
        }
        void cancel() {
            cancelled=true;
            removeCallbacks(watchdog);
            VideoInput current=input;
            if (current!=null) current.close();
        }
        long target() {
            RoomState snap=state;
            return VideoPolicy.target(snap.position(),snap.mvOffsetMs);
        }
        void clearFrame() {
            hasFrame=false;
            latchedAt=0;
            lastPicturePts=-1;
            lastPreroll=0;
            post(() -> { if (job==this && !hasFrame) setShown(false); });
        }
        @Override public void run() {
            if (cancelled) return;
            MediaExtractor extractor = null;
            String phase="decoder";
            MediaCodec codec=null;
            Surface surface=null;
            try {
                input=client.openVideo(state.mv,state.mvOnline);
                if (cancelled) return;
                input.prepare();
                if (cancelled) return;
                extractor=new MediaExtractor();
                extractor.setDataSource(input);
                phase="codec";
                MediaFormat format=null;
                for (int i=0;i<extractor.getTrackCount();i++) {
                    MediaFormat candidate=extractor.getTrackFormat(i);
                    String mime=candidate.getString(MediaFormat.KEY_MIME);
                    String codecMime = input.videoMime(mime);
                    if (codecMime!=null) {
                        extractor.selectTrack(i);
                        candidate.setString(MediaFormat.KEY_MIME,codecMime);
                        format=candidate;
                        break;
                    }
                }
                if (cancelled) return;
                if (format==null) throw new IOException("No picture");
                int w=format.getInteger(MediaFormat.KEY_WIDTH), h=format.getInteger(MediaFormat.KEY_HEIGHT);
                if (w<=0 || h<=0 || (long)w*h>4096L*2304) throw new IOException("Unsupported dimensions");
                int rotate=format.containsKey(MediaFormat.KEY_ROTATION) ?
                        format.getInteger(MediaFormat.KEY_ROTATION) : 0;
                post(() -> {
                    if (job==this) {
                        aspect=rotate%180==0 ? w/(float)h : h/(float)w;
                        fit();
                    }
                });
                long duration=format.containsKey(MediaFormat.KEY_DURATION)
                        ? format.getLong(MediaFormat.KEY_DURATION)/1000 : 0;
                if (duration<=0) duration=input.durationHint();
                if (cancelled) return;
                surface=new Surface(texture);
                codec=MediaCodec.createDecoderByType(format.getString(MediaFormat.KEY_MIME));
                codec.configure(format,surface,null,0);
                codec.start();
                phase="decoder";
                final long limit=duration;
                post(() -> {
                    if (job==this && !cancelled) {
                        durationMs=limit;
                        watchSince=SystemClock.elapsedRealtime();
                        postDelayed(watchdog,500);
                    }
                });
                render(extractor,codec,duration);
            } catch (IOException | RuntimeException ignored) {
                String category = input==null ? "failed" : input.failureCategory(phase);
                // Never log a provider URI. Keep a failed selection inert until
                // the owner retries, turns it off, or a new track is selected.
                post(() -> {
                    if (job==this && !cancelled) {
                        boolean denied = "denied".equals(category);
                        if (denied) {
                            deniedClip=state.mv;
                            deniedEntry=state.entry;
                            deniedInstance=state.instance;
                        }
                        problem=category;
                        removeCallbacks(watchdog);
                        report("sessionTimeout".equals(category) ? "timeout" : category);
                        setShown(false);
                        stage.movieFailure(category);
                    }
                });
            } catch (InterruptedException finished) {
                Thread.currentThread().interrupt();
            } finally {
                clearFrame();
                if (codec!=null) try {codec.release();} catch (RuntimeException ignored) {}
                if (surface!=null) surface.release();
                if (extractor!=null) extractor.release();
                if (input!=null) {
                    endCounters=input.counters();
                    input.close();
                }
                input=null;
            }
        }

        private void seekPicture(MediaExtractor source,long pos,boolean paused) {
            // From the middle of a long GOP, fetching every earlier sample
            // before the first visible frame can require seconds of network IO.
            // In motion we can instead start at a nearby upcoming keyframe
            // and wait for the room clock. Paused seeks must show the requested
            // position, never a frame from the future.
            long us=Math.min(pos,Long.MAX_VALUE/1000)*1000;
            boolean near=!paused && pos>=3000;
            inExtractor=true;
            try {
                source.seekTo(us,near ? MediaExtractor.SEEK_TO_CLOSEST_SYNC :
                        MediaExtractor.SEEK_TO_PREVIOUS_SYNC);
                if (near) {
                    long actual=source.getSampleTime();
                    if (actual<0 || actual/1000>pos+3400)
                        source.seekTo(us,MediaExtractor.SEEK_TO_PREVIOUS_SYNC);
                }
            } finally {
                inExtractor=false;
            }
        }

        private void render(MediaExtractor source, MediaCodec codec, long duration)
                throws InterruptedException, IOException {
            MediaCodec.BufferInfo info=new MediaCodec.BufferInfo();
            VideoPacer pacer=new VideoPacer();
            long seen=-1, lastOutput=SystemClock.elapsedRealtime(), prerollHigh=-1;
            boolean exhausted=false, eos=false;
            long epochStart=0, epochReads=0;
            while (!cancelled) {
                if (input.failed()) throw new IOException("Video source failed");
                long pos=target();
                if (pos<0 || (duration>0 && pos>=duration)) {
                    if (hasFrame) clearFrame();
                    Thread.sleep(35);
                    continue;
                }
                if (seen!=revision) {
                    // A flush immediately after start could discard codec config.
                    if (seen>=0) codec.flush();
                    seen=revision;
                    if (hasFrame) clearFrame();
                    pos=target();
                    if (pos<0 || (duration>0 && pos>=duration)) {
                        seen=-1;
                        continue;
                    }
                    pacer.seek(pos);
                    lastPreroll=0;
                    prerollHigh=-1;
                    epochStart=SystemClock.elapsedRealtime();
                    epochReads=input.readMillis();
                    seeks++;
                    seekPicture(source,pos,state.paused);
                    exhausted=eos=false;
                    lastOutput=SystemClock.elapsedRealtime();
                }
                if (eos || (state.paused && hasFrame)) {
                    if (eos && duration<=0 && hasFrame) clearFrame();
                    Thread.sleep(30);
                    lastOutput=SystemClock.elapsedRealtime();
                    continue;
                }

                // Batch only immediately available inputs. A slow decoder
                // must be allowed to drain without waiting for another input.
                int fed=0;
                while (!exhausted && !cancelled && seen==revision && fed<3) {
                    int i=codec.dequeueInputBuffer(0);
                    if (i<0) break;
                    ByteBuffer dst=codec.getInputBuffer(i);
                    if (dst==null) throw new IOException("Missing input");
                    inExtractor=true;
                    int size=source.readSampleData(dst,0);
                    if (input.failed()) throw new IOException("Video source failed");
                    if (size<0) {
                        codec.queueInputBuffer(i,0,0,0,MediaCodec.BUFFER_FLAG_END_OF_STREAM);
                        exhausted=true;
                    } else {
                        codec.queueInputBuffer(i,0,size,source.getSampleTime(),0);
                        source.advance();
                    }
                    inExtractor=false;
                    fed++;
                }
                if (cancelled || seen!=revision) continue;
                int out=codec.dequeueOutputBuffer(info,fed>0?0:4000);
                if (out<0) {
                    if (SystemClock.elapsedRealtime()-lastOutput>6000)
                        throw new IOException("Movie stalled");
                    continue;
                }
                eos=(info.flags & MediaCodec.BUFFER_FLAG_END_OF_STREAM)!=0;
                boolean picture=info.size>0 && (info.flags & MediaCodec.BUFFER_FLAG_CODEC_CONFIG)==0;
                long pts=info.presentationTimeUs/1000;
                // Do not overwrite the room or audio clock to correct a picture.
                if (picture) {
                    decoded++;
                    waitingForClock=pts>target()+7;
                    while (!cancelled && seen==revision && pts>target()+7) {
                        if (state.paused && !hasFrame) break;
                        Thread.sleep(6);
                    }
                }
                waitingForClock=false;
                long now=SystemClock.elapsedRealtime(), live=target();
                boolean active=!cancelled && seen==revision && live>=0 &&
                        (duration<=0 || live<duration);
                boolean present=active && picture && pacer.shouldPresent(pts,live,now);
                if (!hasFrame && active && picture && pts>prerollHigh && !present) {
                    prerollHigh=pts;
                    lastPreroll=now;
                }
                if (present) {
                    submitted++;
                    lastPicturePts=pts;
                    hasFrame=true;
                    pacer.sent(now);
                }
                codec.releaseOutputBuffer(out,present);
                if (picture) lastOutput=now;
                if (eos && active && !hasFrame && (duration<=0 || live<duration-150))
                    throw new IOException("No picture decoded");
                if (active && !eos && picture && latchedAt>0 &&
                        (duration<=0 || live<duration-3500) &&
                        !VideoPacer.transportLimited(input.readMillis()-epochReads,now-epochStart) &&
                        pacer.needsRecovery(pts,live,now,state.paused)) {
                    // Slow hardware may decode at exactly realtime. Move to
                    // the next sync sample once the lag is sustained, keeping
                    // the current texture until the new sample is due.
                    codec.flush();
                    seeks++;
                    inExtractor=true;
                    source.seekTo(Math.max(0,live-300)*1000,MediaExtractor.SEEK_TO_NEXT_SYNC);
                    if (source.getSampleTime()<0 || source.getSampleTime()/1000>live+3000) {
                        source.seekTo(live*1000,MediaExtractor.SEEK_TO_PREVIOUS_SYNC);
                    }
                    inExtractor=false;
                    exhausted=false;
                    lastOutput=SystemClock.elapsedRealtime();
                }
            }
        }
    }
}
