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
 * Sequential reads share a bounded range and TLS connection. Random access
 * discards the unread part and resumes at the requested byte. Only two 64 KiB
 * pages are retained. No file is created, and no NAS credentials enter this class.
 */
final class VideoStream {
    private static final int PAGE = 64*1024;
    private static final int WINDOW = 1024*1024;
    private final URL source;
    final long size;
    private final byte[][] pages = {new byte[PAGE],new byte[PAGE]};
    private final long[] addresses = {-1,-1};
    private int recent;
    private volatile boolean closed, denied;
    private volatile HttpURLConnection active;
    private InputStream input;
    private long cursor, end;

    VideoStream(URL source,long size) {
        this.source=source;
        this.size=size;
    }

    private static void require(boolean ok) throws IOException {
        if (!ok) throw new ProtocolException("Invalid MV response");
    }

    private void open(long start) throws IOException {
        finish(false);
        require(!closed);
        HttpURLConnection http=VideoTransport.open(source);
        active=http;
        require(!closed);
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
            cursor+=n;
            start+=n;
            if (cursor==end) finish(true);
        }
        addresses[slot]=pageStart;
    }

    int readAt(long position,byte[] target,int offset,int length) throws IOException {
        if (position>=size) return -1;
        int done=0;
        while (done<length && position<size) {
            require(!closed);
            long aligned=position-position%PAGE;
            if (addresses[recent]!=aligned) {
                recent=1-recent;
                if (addresses[recent]!=aligned) fill(aligned,recent);
            }
            int from=(int)(position-aligned);
            int count=(int)Math.min(size-position,Math.min(PAGE-from,length-done));
            System.arraycopy(pages[recent],from,target,offset+done,count);
            position+=count;
            done+=count;
        }
        return done;
    }

    boolean denied() { return denied; }

    void close() {
        closed=true;
        HttpURLConnection http=active;
        if (http!=null) new Thread(http::disconnect,"mv-https-stop").start();
    }
}
