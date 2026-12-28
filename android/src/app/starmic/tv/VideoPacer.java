package app.starmic.tv;

/** A seek has a fixed preroll boundary. A running song has a moving clock. */
final class VideoPacer {
    private static final long PREROLL_TOLERANCE_MS = 55;
    private static final long LATE_FRAME_INTERVAL_MS = 28;
    private static final long LATE_FRAME_MS = 90;
    private static final long LAG_LIMIT_MS = 650;
    private long floor, submittedAt, behindSince, nextRecovery, firstAt;
    private boolean submitted;

    void seek(long targetMs) {
        floor=Math.max(0,targetMs-PREROLL_TOLERANCE_MS);
        submitted=false;
        firstAt=submittedAt=behindSince=nextRecovery=-1;
    }

    boolean shouldPresent(long ptsMs,long targetMs,long nowMs) {
        if (!submitted) return ptsMs>=floor;
        // When a decoder is paced at display rate it may never catch a moving
        // 55 ms cutoff. Keep motion visible while draining any faster backlog.
        return ptsMs>=targetMs-LATE_FRAME_MS || nowMs-submittedAt>=LATE_FRAME_INTERVAL_MS;
    }

    void sent(long nowMs) {
        if (!submitted) firstAt=nowMs;
        submitted=true;
        submittedAt=nowMs;
    }

    boolean needsRecovery(long ptsMs,long targetMs,long nowMs,boolean paused) {
        if (paused || !submitted || targetMs-ptsMs<LAG_LIMIT_MS) {
            behindSince=-1;
            return false;
        }
        if (behindSince<0) behindSince=nowMs;
        // Hardware that only sustains realtime cannot drain GOP preroll.
        // Correct early enough not to miss the next sync sample, but let
        // faster decoders drain a backlog without an unnecessary seek.
        boolean starting=nowMs-firstAt<500;
        if (nowMs-behindSince<(starting?80:1000) || nowMs<nextRecovery) return false;
        // Never repeatedly flush the same long GOP. Keep the previous frame
        // on the surface while reading toward a newer keyframe.
        nextRecovery=nowMs+12000;
        behindSince=-1;
        return true;
    }
}
