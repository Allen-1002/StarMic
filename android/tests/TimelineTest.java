package app.starmic.tv;

public final class TimelineTest {
    public static void main(String[] args) {
        long[] t = {200, 800, 1300};
        assert Timeline.line(t, 100) == -1;
        assert Timeline.line(t, 200) == 0;
        assert Timeline.line(t, 1300) == 2;
        assert Timeline.line(t, 4000) == 2;
        assert Timeline.line(new long[0], 100) == -1;
        assert Timeline.line(new long[]{0, 200, 200}, 200) == 2;
        assert Timeline.at(800, 0, 4200, 10000, false) == 5000;
        assert Timeline.at(800, 0, 4200, 10000, true) == 800;
        assert Timeline.at(800, 100, 50, 10000, false) == 800;
        assert Timeline.at(800, 0, 12000, 10000, false) == 10000;
        assert Timeline.at(800, 0, 12000, 0, false) == 12800;
        assert Timeline.at(800, 0, 12000, 0, true) == 800;
        assert Timeline.at(Long.MAX_VALUE, 0, 1, 0, false) == Long.MAX_VALUE;
        assert Timeline.seekTarget(23000, 100000, false) == 13000;
        assert Timeline.seekTarget(23000, 100000, true) == 33000;
        assert Timeline.seekTarget(1000, 2000, false) == 0;
        assert Timeline.seekTarget(1000, 2000, true) == 1999;
        assert Timeline.seekTarget(23900, 0, true) == 33900;
        assert Timeline.seekTarget(Long.MAX_VALUE-9, 0, true) == Long.MAX_VALUE;
        assert Timeline.clock(65010).equals("01:05");
        assert Timeline.origin(" 10.23.45.42 ").equals("http://10.23.45.42:9321");
        assert Timeline.origin("10.23.45.42/").equals("http://10.23.45.42:9321");
        assert Timeline.origin("10.23.45.42:8123").equals("http://10.23.45.42:8123");
        assert Timeline.origin("http://10.23.45.42").equals("http://10.23.45.42");
        assert Timeline.origin("https://10.23.45.42:8443").equals("https://10.23.45.42:8443");
        assert Timeline.origin(" localhost:1234 ").equals("http://localhost:1234");
        assert Timeline.origin("HTTPS://TEST.EXAMPLE/").equals("https://test.example");
        for (String invalid : new String[]{"", "10.23.45.256", "10.23.045.42", "http://", "file:///tmp", "https://a:80@b", "https://a#token",
                "http://a:65536", "http://a:0", "http://a:","http://a?q=1", "http://a/path", "a\\@b"}) {
            try { Timeline.origin(invalid); throw new AssertionError(invalid); }
            catch (IllegalArgumentException expected) { }
        }
        System.out.println("Timeline and NAS origin checks passed.");
    }
}
