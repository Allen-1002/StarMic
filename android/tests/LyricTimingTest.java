package app.starmic.tv;

public final class LyricTimingTest {
    private static void equal(float actual,float expected) {
        assert Math.abs(expected-actual)<0.001f : actual+" vs "+expected;
    }
    public static void main(String[] args) {
        String line = "星麦 TV";
        float[] widths = {0,100,200,230,300,365};
        LyricTiming timed=LyricTiming.words(line,new long[]{1200,2000,3200},
                new long[]{1800,3000,3700},new String[]{"星","麦 ","TV"});
        equal(timed.sweep(0,widths),0);
        equal(timed.sweep(1500,widths),50);
        equal(timed.sweep(1950,widths),100);
        equal(timed.sweep(2500,widths),165);
        equal(timed.sweep(3200,widths),230);
        equal(timed.sweep(3700,widths),365);
        equal(timed.sweep(90000,widths),365);
        equal(timed.sweep(1350,widths),25);
        LyricTiming overlap=LyricTiming.words("测试", new long[]{5,15},new long[]{30,40},new String[]{"测","试"});
        equal(overlap.sweep(10,new float[]{0,20,40}),10);
        equal(overlap.sweep(15,new float[]{0,20,40}),20);
        LyricTiming estimate=LyricTiming.estimate(line,1000,6000);
        equal(estimate.sweep(3000,widths),200);
        equal(estimate.sweep(3500,widths),215);
        equal(estimate.sweep(6000,widths),365);
        LyricTiming emoji=LyricTiming.estimate("星🌟麦",0,3000);
        equal(emoji.sweep(1500,new float[]{0,100,225,225,325}),162.5f);
        equal(LyricTiming.estimate("字",100,0).sweep(10000,new float[]{0,54}),54);
        assert LyricTiming.words("字",new long[]{2},new long[]{1},new String[]{"字"})==null;
        assert LyricTiming.words("字",new long[]{1},new long[]{2},new String[]{"错"})==null;
        assert LyricTiming.words("字",new long[]{1},new long[]{2},new String[]{""})==null;
        assert LyricTiming.estimate("",0,0)==null;
        System.out.println("Lyric word timing, gaps, seeks, measured glyphs and fallback passed.");
    }
}
