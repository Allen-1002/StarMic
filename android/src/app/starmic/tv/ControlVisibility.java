package app.starmic.tv;

/** One clock for the top status row, moving song information and bottom controls. */
final class ControlVisibility {
    static final int TIMEOUT = 5000;
    private static final int FADE = 240;
    private static final int REVEAL = 190;
    private String entry="",instance="";
    private boolean running;
    private long until, revealAt;
    private float revealFrom=1;

    void update(boolean active,String song,String generation,long now) {
        if (song.isEmpty() || !entry.equals(song) || !instance.equals(generation)) {
            // Pairing and a new track start with the controls fully visible.
            revealFrom=1;
            until=now+TIMEOUT;
        } else if (!active || !running) {
            if (running) reveal(now);
            until=now+TIMEOUT;
        }
        running=active;
        entry=song;
        instance=generation;
    }

    private void reveal(long now) {
        if (running && now>until-FADE) {
            revealFrom=opacity(now);
            revealAt=now;
        }
    }

    boolean wake(long now) {
        boolean hidden=running && now>=until;
        reveal(now);
        until=now+TIMEOUT;
        return hidden;
    }

    float opacity(long now) {
        if (revealFrom<1 && now<revealAt+REVEAL)
            return revealFrom+(1-revealFrom)*ease(Math.max(0,now-revealAt)/(float)REVEAL);
        if (!running || now<=until-FADE) return 1;
        if (now>=until) return 0;
        return ease((until-now)/(float)FADE);
    }

    boolean animating(long now) {
        return (revealFrom<1 && now<revealAt+REVEAL) ||
                (running && now>=until-FADE && now<until);
    }

    static float songLift(boolean movie,float controls) {
        // Align the title with the former logo and keep the next song alongside.
        return (movie?98f:132f)*(1-controls);
    }

    static float ease(float t) {
        return t*t*(3f-2f*t);
    }
}
