package app.starmic.tv;

import java.io.IOException;

public final class VideoPolicyTest {
    public static void main(String[] args) throws Exception {
        String id = "a01b23c45d67890ef1234567";
        assert VideoPolicy.valid(id);
        assert VideoPolicy.address("https://example.test:443/",id).equals("https://example.test:443/api/tv/mv/"+id);
        for (String bad:new String[]{null,"","../"+id,id+"0",id+"?",id.toUpperCase(),"https://example.test",id+"\n"}) {
            assert !VideoPolicy.valid(bad);
            try { VideoPolicy.address("http://example.test",bad); throw new AssertionError(); }
            catch (IllegalArgumentException ok) { }
        }
        // Parsing only. No network access or DNS resolution.
        String valid = "https://synthetic.fixture.qq.com/example.mp4?nonce=example";
        assert VideoPolicy.authorizedVideo(valid,id,id,123456,264).getHost().equals("synthetic.fixture.qq.com");
        assert VideoPolicy.authorizedVideo("https://fixture.qq.com:443/a",id,id,12,265).getPort()==443;
        for (String bad:new String[]{null,"", "http://fixture.qq.com/example", "https://qq.com/example",
                "https://attackerqq.com/example", "https://fixture.qq.com.example.org/test",
                "https://127.0.0.1/test", "https://[::1]/test", "https://fixture.qq.com:9443/test",
                "https://fake@fixture.qq.com/test","https://fixture.qq.com/a#fragment",
                "https://fixture.qq.com:/test", "https://fixture..qq.com/test", "https://fixture.qq.com./test",
                "https://fixture.qq.com\\@127.0.0.1/test", "https://example.com%2f@fixture.qq.com/a",
                "https://fixture.qq.com/test\nInjected:true","https://fixture.qq.com","https://fixture.qq.com/",
                "https://fixture.qq.com/?only=query"}) {
            try { VideoPolicy.authorizedVideo(bad,id,id,1024,264); throw new AssertionError(); }
            catch (IOException expected) {}
        }
        for (long size:new long[]{-1,0,Long.MAX_VALUE}) {
            try { VideoPolicy.authorizedVideo(valid,id,id,size,264); throw new AssertionError(); }
            catch (IOException expected) {}
        }
        try { VideoPolicy.authorizedVideo(valid,id,"0123456789abcdef01234567",100,264); throw new AssertionError(); }
        catch (IOException expected) {}
        try { VideoPolicy.authorizedVideo(valid,id,id,100,0); throw new AssertionError(); }
        catch (IOException expected) {}
        assert VideoPolicy.failure(new IOException(new javax.net.ssl.SSLHandshakeException("test")),"network").equals("tls");
        assert VideoPolicy.failure(new java.net.SocketTimeoutException(),"session").equals("timeout");
        assert VideoPolicy.failure(new java.net.ProtocolException(),"network").equals("range");
        assert VideoPolicy.failure(new IOException(),"network").equals("network");
        assert VideoPolicy.rangeEnd("bytes 200-359/600",200,450,600)==360;
        for (String bad:new String[]{null,"bytes 200-450/600","bytes 200-449/601","bytes 199-399/600","bytes 200-100/600","bytes 200-300/*"}) {
            try { VideoPolicy.rangeEnd(bad,200,450,600); throw new AssertionError(); }
            catch (IOException expected) {}
        }
        assert "video/avc".equals(VideoPolicy.decoderMime(264,"video/h264"));
        assert "video/hevc".equals(VideoPolicy.decoderMime(265,"video/H265"));
        assert "video/hevc".equals(VideoPolicy.decoderMime(265,"video/hevc"));
        assert VideoPolicy.decoderMime(265,"video/avc")==null;
        assert VideoPolicy.decoderMime(264,"audio/mp4a-latm")==null;
        assert VideoPolicy.decoderMime(265,null)==null;
        assert VideoPolicy.target(700, -900)==-200;
        assert VideoPolicy.target(4000, 123)==4123;
        assert VideoPolicy.target(Long.MAX_VALUE-1, 8)==Long.MAX_VALUE;
        assert VideoPolicy.rangeSize("bytes 0-261/262",0,-1)==262;
        assert VideoPolicy.rangeSize("bytes 262144-294911/294912",262144,294912)==294912;
        for (String bad:new String[]{null,"","bytes 0-1/0","bytes 0-10/*","bytes 1-234/235",
                "bytes 0-50/100","bytes 0-89/90","bytes 0-92/9999999999999999999999999"}) {
            try { VideoPolicy.rangeSize(bad,0,100); throw new AssertionError(bad); }
            catch (IOException ok) { }
        }
        System.out.println("Same-origin MV paths, media ranges and signed offsets passed.");
    }
}
