package app.starmic.tv;

import android.media.MediaDataSource;
import java.io.DataInputStream;
import java.io.IOException;
import java.net.HttpURLConnection;
import java.net.Proxy;
import java.net.URL;

/** Bounded, memory-only random access. MediaExtractor receives no origin, token or redirect. */
final class VideoInput extends MediaDataSource {
    private final String url, token;
    private final byte[] page = new byte[VideoPolicy.BLOCK];
    private volatile boolean closed;
    private volatile HttpURLConnection active;
    private long size = -1, base = -1;

    VideoInput(String server, String id, String token) {
        url = VideoPolicy.address(server,id);
        if (token == null || token.isEmpty()) throw new IllegalArgumentException("Missing TV session");
        this.token = token;
    }

    @Override public synchronized long getSize() throws IOException {
        if (closed) throw new IOException("Closed");
        if (size < 0) load(0);
        return size;
    }

    @Override public synchronized int readAt(long position, byte[] target, int offset, int length) throws IOException {
        if (closed || position < 0 || offset < 0 || length < 0 || offset > target.length-length)
            throw new IOException("Invalid read");
        if (length == 0) return 0;
        if (position >= getSize()) return -1;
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

    @Override public void close() {
        if (closed) return;
        closed = true;
        HttpURLConnection c = active;
        if (c != null) new Thread(c::disconnect,"mv-stop").start();
    }
}
