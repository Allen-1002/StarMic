package app.starmic.tv;

import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.ProtocolException;
import java.net.SocketTimeoutException;
import java.util.concurrent.TimeUnit;

/**
 * In-memory range reader for one already authorized video. Keep the MP4
 * index resident even when the extractor consults its sample tables between
 * every pair of sequential data reads. No cookies, local files or room secrets.
 */
final class VideoStream {
    static final int PAGE = 64*1024;
    private static final int WINDOW = 1024*1024;
    private static final int HEAD=8, TAIL=16, RECENT=24;
    private static final int DATA=HEAD+TAIL;
    private final URL source;
    final long size;

    // Up to 3 MiB, allocated on demand, never shared between playbacks.
    private final byte[][] pages = new byte[DATA+RECENT][];
    private final long[] addresses = new long[pages.length];
    private final long[] touched = new long[pages.length];
    private final long lastPage;
    private long clock;
    private volatile long readNanos, requests, fetched, hits;
    long readMillis() { return readNanos/1000000; }
    String counters() {
        return " ranges="+requests+" hits="+hits+" kb="+(fetched/1024)+" readMs="+readMillis();
    }
    private volatile boolean closed, denied;
    private final Cursor data = new Cursor();
    private final Cursor index = new Cursor();

    VideoStream(URL source,long size) {
        this.source=source;
        this.size=size;
        lastPage=(size-1)/PAGE;
        java.util.Arrays.fill(addresses,-1);
    }

    private static void require(boolean ok) throws IOException {
        if (!ok) throw new ProtocolException("Invalid MV response");
    }

    private int slot(long start) {
        long page=start/PAGE;
        if (page<HEAD) return (int)page;
        if (lastPage-page<TAIL) return HEAD+(int)(lastPage-page);
        int oldest=DATA;
        for (int i=DATA;i<pages.length;i++) {
            if (addresses[i]==start) return i;
            if (touched[i]<touched[oldest]) oldest=i;
        }
        return oldest;
    }

    private final class Cursor {
        volatile HttpURLConnection active;
        InputStream input;
        long cursor, end;

        boolean follows(long address) {
            return input!=null && cursor==address;
        }

        void cancel() {
            HttpURLConnection http=active;
            if (http!=null) new Thread(http::disconnect,"mv-https-stop").start();
        }

        private void open(long start) throws IOException {
            finish(false);
            require(!closed);
            requests++;
            HttpURLConnection http=VideoTransport.open(source);
            active=http;
            if (closed) {
                http.disconnect();
                throw new IOException("Stream closed");
            }
            long limit=Math.min(size,start+WINDOW);
            http.setRequestProperty("Accept-Encoding","identity");
            http.setRequestProperty("Range","bytes="+start+"-"+(limit-1));
            int status=http.getResponseCode();
            if (status==401 || status==403) {
                denied=true;
                throw new IOException("MV permission denied");
            }
            if (status!=200 && status!=206) throw new IOException("Provider HTTP failure");
            String encoding=http.getContentEncoding();
            require(encoding==null || "identity".equalsIgnoreCase(encoding));
            String type=http.getContentType();
            require(type!=null);
            type=type.split(";",2)[0].trim();
            require("video/mp4".equalsIgnoreCase(type) || "application/mp4".equalsIgnoreCase(type)
                    || "application/octet-stream".equalsIgnoreCase(type)
                    || "binary/octet-stream".equalsIgnoreCase(type));
            String length=http.getHeaderField("Content-Length");
            if (status==206) {
                end=VideoPolicy.rangeEnd(http.getHeaderField("Content-Range"),start,limit,size);
            } else {
                // Do not accept an ignored Range on large files or nonzero seeks.
                require(status==200 && start==0 && size<=PAGE && length!=null &&
                        http.getHeaderField("Content-Range")==null);
                end=size;
            }
            require(length==null || Long.toString(end-start).equals(length.trim()));
            cursor=start;
            input=http.getInputStream();
        }

        private void finish(boolean consumed) {
            HttpURLConnection http=active;
            active=null;
            if (http!=null && !consumed) http.disconnect();
            if (input!=null) {
                try { input.close(); } catch (IOException ignored) {}
                input=null;
            }
        }

        private void fill(long start,int slot) throws IOException {
            long pageStart=start, until=Math.min(size,start+PAGE);
            addresses[slot]=-1;
            long began=System.nanoTime();
            int requests=0;
            while (start<until) {
                require(!closed);
                if (System.nanoTime()-began>=TimeUnit.SECONDS.toNanos(12)) throw new SocketTimeoutException();
                if (input==null || cursor!=start) {
                    require(++requests<=8);
                    open(start);
                }
                int n=input.read(pages[slot],(int)(start-pageStart),(int)(Math.min(until,end)-start));
                if (n<=0) throw new EOFException("Truncated MV");
                fetched+=n;
                cursor+=n;
                start+=n;
                if (cursor==end) finish(true);
            }
            addresses[slot]=pageStart;
        }
    }

    int readAt(long position,byte[] target,int offset,int length) throws IOException {
        if (length==0) return 0;
        if (position>=size) return -1;
        int done=0;
        while (done<length && position<size) {
            require(!closed);
            long aligned=position-position%PAGE;
            int slot=slot(aligned);
            if (addresses[slot]!=aligned) {
                if (pages[slot]==null) pages[slot]=new byte[PAGE];
                // A first read of the index at EOF must not close the active
                // sequential range. Reuse either range across page boundaries.
                Cursor reader=data.follows(aligned) ? data :
                    index.follows(aligned) ? index :
                    (slot<DATA && data.active!=null ? index : data);
                long start=System.nanoTime();
                try { reader.fill(aligned,slot); }
                finally { readNanos+=System.nanoTime()-start; }
            } else {
                hits++;
            }
            touched[slot]=++clock;
            int from=(int)(position-aligned);
            int count=(int)Math.min(size-position,Math.min(PAGE-from,length-done));
            System.arraycopy(pages[slot],from,target,offset+done,count);
            position+=count;
            done+=count;
        }
        return done;
    }

    boolean denied() { return denied; }

    void close() {
        if (closed) return;
        closed=true;
        data.cancel();
        index.cancel();
    }
}
