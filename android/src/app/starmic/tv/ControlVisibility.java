package app.starmic.tv;

/** Independent of server polling. Only playback transitions and real input reset inactivity. */
final class ControlVisibility {
    static final long TIMEOUT = 5000;
    private static final long FADE = 240;
    private String entry="",instance="";
    private boolean running;
    private long until;

    void update(boolean active,String song,String generation,long now) {
        if (!active || !running || !entry.equals(song) || !instance.equals(generation))
            until=now+TIMEOUT;
        running=active;
        entry=song;
        instance=generation;
    }

    boolean wake(long now) {
        boolean hidden=running && now>=until;
        until=now+TIMEOUT;
        return hidden;
    }

    float opacity(long now) {
        if (!running || now<=until-FADE) return 1;
        if (now>=until) return 0;
        return ease((until-now)/(float)FADE);
    }

    static float ease(float t) {
        return t*t*(3f-2f*t);
    }
}
