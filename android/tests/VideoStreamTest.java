package app.starmic.tv;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.ProtocolException;
import java.net.Proxy;
import java.net.URL;
import java.net.URLConnection;
import java.net.URLStreamHandler;
import java.security.cert.Certificate;
import java.util.HashMap;
import java.util.Map;
import javax.net.ssl.HttpsURLConnection;

/** Entirely synthetic. Every requested range is generated in memory, without DNS or sockets. */
public final class VideoStreamTest {
    private static final int PAGE=VideoStream.PAGE;
    private static final long SIZE=PAGE*683L+521;
    static byte content(long address) {
        return (byte)(address*31+address/PAGE*17+address/101);
    }

    static final class Fixture extends URLStreamHandler {
        final Map<Long,Integer> starts=new HashMap<>();
        int requests, status=206, limit=1024*1024;
        boolean wrongTotal;
        @Override protected URLConnection openConnection(URL u) {
            throw new AssertionError("unexpected connection");
        }
        @Override protected URLConnection openConnection(URL url,Proxy proxy) {
            assert proxy==Proxy.NO_PROXY;
            return new HttpsURLConnection(url) {
                long from,last;
                @Override public void disconnect(){}
                @Override public boolean usingProxy(){return false;}
                @Override public void connect(){}
                @Override public Certificate[] getLocalCertificates(){return null;}
                @Override public Certificate[] getServerCertificates(){return null;}
                @Override public String getCipherSuite(){return "fixture";}
                @Override public String getContentType(){return "video/mp4";}
                @Override public String getContentEncoding(){return null;}
                @Override public int getResponseCode(){
                    assert !getInstanceFollowRedirects();
                    assert getRequestProperty("Cookie")==null;
                    assert getRequestProperty("Authorization")==null;
                    assert "identity".equals(getRequestProperty("Accept-Encoding"));
                    String[] range=getRequestProperty("Range").substring(6).split("-");
                    from=Long.parseLong(range[0]);last=Long.parseLong(range[1]);
                    assert last>=from && last<SIZE && last-from<1024*1024;
                    last=Math.min(last,from+limit-1);
                    requests++;
                    starts.put(from,starts.getOrDefault(from,0)+1);
                    return status;
                }
                @Override public String getHeaderField(String k){
                    if (k.equals("Content-Range"))
                        return "bytes "+from+"-"+last+"/"+(SIZE+(wrongTotal?1:0));
                    if (k.equals("Content-Length")) return Long.toString(last+1-from);
                    return null;
                }
                @Override public InputStream getInputStream(){
                    if(status!=206) throw new AssertionError("response must have been rejected first");
                    byte[] b=new byte[(int)(last+1-from)];
                    for(int i=0;i<b.length;i++)b[i]=content(from+i);
                    return new ByteArrayInputStream(b);
                }
            };
        }
        VideoStream open() throws Exception {
            return new VideoStream(new URL(null,"https://fixture.video.qq.com/sample.mp4",this),SIZE);
        }
    }

    static void read(VideoStream stream,long position,int length) throws IOException {
        byte[] b=new byte[length+9];
        int got=stream.readAt(position,b,4,length);
        assert got==Math.min(length,SIZE-position);
        for(int i=0;i<got;i++)assert b[4+i]==content(position+i):"page mix-up";
        assert b[3]==0 && b[4+got]==0;
    }
    public static void main(String[] args) throws Exception {
        Fixture f=new Fixture();
        VideoStream movie=f.open();
        read(movie,0,11);
        read(movie,SIZE-33,55);
        for(int i=0;i<96;i++){
            read(movie,(long)(i+80)*PAGE+3,320);
            read(movie,SIZE-401,314);
            read(movie,16,6);
        }
        assert f.requests==8:"expected 2 metadata + 6 bounded payload requests, got "+f.requests;
        assert f.starts.get(0L)==1 && f.starts.get(SIZE-521)==1;
        read(movie,175L*PAGE-16,300);
        read(movie,SIZE-PAGE-17,PAGE+17);
        assert movie.readAt(SIZE,new byte[8],0,4)==-1;
        assert movie.readAt(SIZE,new byte[8],0,0)==0;
        movie.close();
        try {read(movie,0,1);throw new AssertionError("read closed movie");}
        catch(IOException expected){}
        Fixture partial=new Fixture();
        partial.limit=19601;
        movie=partial.open();
        read(movie,256L*PAGE-700,3*PAGE+900);
        assert partial.requests>3;
        movie.close();
        for(int status:new int[]{401,403,302,500,200}){
            Fixture refused=new Fixture();refused.status=status;
            movie=refused.open();
            try{read(movie,0,4);throw new AssertionError("refused status "+status);}
            catch(IOException expected){assert movie.denied()==(status==401||status==403);}
            assert refused.requests==1;
            movie.close();
        }
        Fixture invalid=new Fixture();invalid.wrongTotal=true;movie=invalid.open();
        try{read(movie,SIZE-50,31);throw new AssertionError("wrong size accepted");}
        catch(ProtocolException expected){}
        movie.close();
        assert VideoPacer.transportLimited(2600,3000);
        assert !VideoPacer.transportLimited(90,3000);
        assert !VideoPacer.transportLimited(110,170);
        assert !VideoPacer.stalled(7999,0,0,0,false);
        assert VideoPacer.stalled(8000,0,0,0,false);
        assert !VideoPacer.stalled(9000,0,0,8300,false);
        assert VideoPacer.stalled(9900,0,0,8300,false);
        assert VideoPacer.stalled(15000,0,0,14999,false);
        assert VideoPacer.stalled(8500,0,0,8499,true);
        assert !VideoPacer.stalled(17000,0,14100,0,true);
        System.out.println("96 interleaved reads, pinned MP4 index, partial ranges, authorization and progress deadlines passed.");
    }
}
