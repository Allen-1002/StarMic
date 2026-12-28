package app.starmic.tv;

import android.media.MediaDataSource;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.io.IOException;
import java.net.HttpURLConnection;
import java.net.Proxy;
import java.net.URL;

/** Bounded, memory-only random access. MediaExtractor receives no origin, token or redirect. */
final class VideoInput extends MediaDataSource {
    private final String url, token, id;
    private final byte[] page;
    private final boolean online;
    private boolean attempted;
    private volatile long format, duration;
    private volatile VideoStream stream;
    private volatile boolean closed, failed;
    private volatile String failure;
    private volatile HttpURLConnection active;
    private long size = -1, base = -1;

    VideoInput(String server, String id, String token, boolean online) {
        url = VideoPolicy.address(server,id);
        this.online = online;
        this.id = id;
        page = online ? null : new byte[VideoPolicy.BLOCK];
        if (token == null || token.isEmpty()) throw new IllegalArgumentException("Missing TV session");
        this.token = token;
    }

    // The app sends the bearer only to the selected room. Keep the media
    // session in memory; errors are intentionally not propagated with URLs.
    private VideoStream session() throws IOException {
        if (attempted || closed) throw new IOException("Session unavailable");
        attempted = true;
        HttpURLConnection c = (HttpURLConnection)new URL(url+"/session").openConnection(Proxy.NO_PROXY);
        active=c;
        try {
            if (closed) throw new IOException();
            c.setInstanceFollowRedirects(false);
            c.setConnectTimeout(3500);
            c.setReadTimeout(11000);
            c.setUseCaches(false);
            c.setRequestProperty("Accept","application/json");
            c.setRequestProperty("Authorization","Bearer "+token);
            c.setRequestProperty("X-StarMic-Version",Defaults.VERSION);
            int status=c.getResponseCode();
            if (status!=200) {
                failure=status==403 || status==409 ? "sessionStale" : "sessionHttp";
                throw new IOException();
            }
            if (c.getContentLength()>32768) {
                failure="sessionInvalid";
                throw new IOException();
            }
            ByteArrayOutputStream body=new ByteArrayOutputStream();
            try (InputStream in=c.getInputStream()) {
                byte[] buffer=new byte[2048];
                int n;
                while ((n=in.read(buffer))!=-1) {
                    if (closed) throw new IOException();
                    if (body.size()+n>32768) {
                        failure="sessionInvalid";
                        throw new IOException();
                    }
                    body.write(buffer,0,n);
                }
            }
            failure="sessionInvalid";
            JSONObject data = new JSONObject(new String(body.toByteArray(),StandardCharsets.UTF_8));
            Object bytes=data.get("size"), fmt=data.get("format");
            if (!(bytes instanceof Integer || bytes instanceof Long)
                    || !(fmt instanceof Integer || fmt instanceof Long)) throw new IOException();
            long total=((Number)bytes).longValue();
            format=((Number)fmt).longValue();
            duration=Math.max(0,data.optLong("durationMs",0));
            if (!(data.get("url") instanceof String) || !(data.get("id") instanceof String))
                throw new IOException();
            URL address=VideoPolicy.authorizedVideo(data.getString("url"),id,data.getString("id"),total,format);
            if (closed) throw new IOException();
            failure=null;
            return new VideoStream(address,total);
        } catch (Exception problem) {
            if (failure==null) {
                failure=VideoPolicy.failure(problem,"session");
                if ("timeout".equals(failure)) failure="sessionTimeout";
            }
            throw new IOException("Session unavailable");
        } finally {
            active=null;
            c.disconnect();
        }
    }

    // Resolve the required session once on the picture worker. Never rely
    // on a vendor extractor to surface the cause of a Java getSize() error.
    // No media bytes are requested until the extractor asks for them.
    void prepare() throws IOException {
        if (online) getSize();
    }

    @Override public synchronized long getSize() throws IOException {
        if (closed) throw new IOException("Closed");
        if (size<0 && online) {
            stream=session();
            size=stream.size;
            if (closed) {
                stream.close();
                throw new IOException("Closed");
            }
        }
        if (size < 0) load(0);
        return size;
    }

    @Override public synchronized int readAt(long position, byte[] target, int offset, int length) throws IOException {
        if (closed || position < 0 || offset < 0 || length < 0 || offset > target.length-length)
            throw new IOException("Invalid read");
        if (length == 0) return 0;
        if (position >= getSize()) return -1;
        if (online) {
            try {
                return stream.readAt(position,target,offset,length);
            } catch (IOException | RuntimeException problem) {
                failure=stream.denied() ? "denied" : VideoPolicy.failure(problem,"network");
                failed=true;
                close();
                throw new IOException("Playback interrupted");
            }
        }
        int done = 0;
        while (done < length && position < size) {
            long aligned = position - position % page.length;
            if (base != aligned) load(aligned);
            int index = (int)(position-base);
            int n = (int)Math.min(size-position,Math.min(length-done,page.length-index));
            System.arraycopy(page,index,target,offset+done,n);
            done += n;
            position += n;
        }
        return done;
    }

    private void load(long start) throws IOException {
        if (closed) throw new IOException("Closed");
        HttpURLConnection c = (HttpURLConnection)new URL(url).openConnection(Proxy.NO_PROXY);
        active = c;
        base = -1;
        try {
            if (closed) throw new IOException("Closed");
            c.setInstanceFollowRedirects(false);
            c.setConnectTimeout(3500);
            c.setReadTimeout(4500);
            c.setUseCaches(false);
            c.setRequestProperty("Accept-Encoding","identity");
            c.setRequestProperty("Accept","video/mp4");
            c.setRequestProperty("Range","bytes="+start+"-"+(start+page.length-1));
            c.setRequestProperty("Authorization","Bearer "+token);
            c.setRequestProperty("X-StarMic-Version", Defaults.VERSION);
            // Refuse all redirects, including same-host forwards. A small MP4
            // served whole is safe if and only if it fits in one bounded page.
            int status = c.getResponseCode();
            if (status == 206) {
                size = VideoPolicy.rangeSize(c.getHeaderField("Content-Range"),start,size);
            } else if (status == 200 && start == 0 && c.getContentLength()>0 &&
                    c.getContentLength() <= page.length && (size<0 || size==c.getContentLength())) {
                size = c.getContentLength();
            } else throw new IOException("MV unavailable");
            String type = c.getContentType();
            if (type==null || !"video/mp4".equalsIgnoreCase(type.split(";",2)[0].trim()))
                throw new IOException("Not an MP4");
            try (DataInputStream in = new DataInputStream(c.getInputStream())) {
                in.readFully(page,0,(int)Math.min(size-start,page.length));
            }
            if (closed) throw new IOException("Closed");
            base = start;
        } finally {
            active = null;
            c.disconnect();
        }
    }

    String videoMime(String mime) {
        if (mime==null) return null;
        if (!online) return mime.startsWith("video/") ? mime : null;
        return VideoPolicy.decoderMime(format,mime);
    }

    String failureCategory(String fallback) {
        if (failure!=null) return failure;
        return online && stream==null ? "session" : fallback;
    }

    long durationHint() { return duration; }

    long readMillis() {
        VideoStream activeStream=stream;
        return activeStream==null?0:activeStream.readMillis();
    }

    String counters() {
        VideoStream activeStream=stream;
        return activeStream==null?"":activeStream.counters();
    }

    boolean failed() { return failed; }

    @Override public void close() {
        if (closed) return;
        closed = true;
        VideoStream current=stream;
        if (current!=null) current.close();
        HttpURLConnection c = active;
        if (c != null) new Thread(c::disconnect,"mv-stop").start();
    }
}
