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
