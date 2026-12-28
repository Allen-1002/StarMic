package app.starmic.tv;

public final class VideoPacerTest {
    public static void main(String[] args) {
        VideoPacer p=new VideoPacer();
        // Input starts at a keyframe two seconds before the requested position.
        // Playback advances as fast as decoding, so the legacy test never draws.
        p.seek(2000);
        int first=-1, visible=0, oldVisible=0;
        for (int n=0;n<220;n++) {
            long pts=40L*n, now=41L*n, song=2000+now;
            if (pts>=song-55) oldVisible++;
            if (p.shouldPresent(pts,song,now)) {
                if (first==-1) first=n;
                p.sent(now);
                visible++;
            }
        }
        assert oldVisible==0;
        assert first==49 && visible==171;
        // Fast preroll drops superseded pictures but still emits a visible cadence.
        p.seek(7300);
        assert !p.shouldPresent(7200,7750,0);
        assert p.shouldPresent(7280,7750,1);
        p.sent(1);
        assert !p.shouldPresent(7320,7750,8);
        assert p.shouldPresent(7360,7750,29);
        p.sent(29);
        assert p.shouldPresent(7680,7750,34);
        // A seek must not inherit a previous frame or a previous catch-up timer.
        p.seek(225);
        assert !p.shouldPresent(0,225,500);
        assert p.shouldPresent(200,225,520);
        p.sent(520);
        assert !p.needsRecovery(200,1700,520,false);
        assert !p.needsRecovery(240,1740,560,false);
        assert p.needsRecovery(280,1780,600,false);
        assert !p.needsRecovery(350,1790,700,false);
        assert !p.needsRecovery(370,1990,3200,false);
        assert !p.needsRecovery(370,1990,18000,true);
        assert !p.needsRecovery(2150,2190,19000,false);
        // Brief network jitter should not produce a long series of flushes.
        p.seek(0);
        assert p.shouldPresent(0,400,0);
        p.sent(0);
        assert !p.needsRecovery(40,2000,2500,false);
        assert !p.needsRecovery(2040,2100,2550,false);
        assert !p.needsRecovery(3000,4000,3500,false);
        assert !p.needsRecovery(3080,4200,3600,false);
        assert p.needsRecovery(4500,5400,4500,false);
        System.out.println("First frame, moving target, seek preroll, late-frame cadence and recovery bounds passed.");
    }
}
