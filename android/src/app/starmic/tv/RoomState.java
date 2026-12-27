package app.starmic.tv;

import android.os.SystemClock;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

final class RoomState {
    final long version, received, duration, base;
    final boolean demo, library, canConnect, canLogout, outputReady, paused, vocal, backing, connected, playing;
    final String title, artist, entry, instance, next, sourceStatus, playbackError, providerLabel, roomName;
    final int count, volume;
    final String mv;
    final long mvOffsetMs;
    final boolean mvAvailable, mvOnline;
    final boolean canReduce, hasPrevious, canSeek;
    final String[] lines;
    final long[] times;
    final LyricTiming[] timing;

    RoomState(JSONObject state) throws JSONException {
        received = SystemClock.elapsedRealtime();
        version = state.getLong("version");
        demo = "demo".equals(state.getString("mode"));
        library = "library".equals(state.getString("mode"));
        String name = state.optString("roomName", "").trim();
        roomName = name.length() > 30 ? name.substring(0,29) + "…" : name;
        canLogout = library && state.optBoolean("canLogout");
        canConnect = library && !canLogout && state.optBoolean("canConnect") && !state.optBoolean("outputReady");
        sourceStatus = state.optString("sourceStatus", "");
        playbackError = state.optString("playbackError", "");
        providerLabel = state.optString("providerLabel", "");
        outputReady = state.optBoolean("outputReady");
        paused = state.optBoolean("paused");
        connected = state.optBoolean("connected");
        vocal = state.optBoolean("vocal", library);
        volume = Math.max(0,Math.min(100,state.optInt("volume",100)));
        instance = state.optString("instance");
        JSONObject song = state.optJSONObject("current");
        playing = (library || demo) && song != null;
        String clip = state.optString("mv","");
        Object kind=state.opt("mvOnline");
        mvOnline = Boolean.TRUE.equals(kind);
        boolean knownSource=kind==null || kind instanceof Boolean;
        mv = playing && knownSource && (!mvOnline || library) && VideoPolicy.valid(clip) ? clip : "";
        mvOffsetMs = state.optLong("mvOffsetMs",0);
        mvAvailable = playing && (song.optBoolean("mvAvailable") || !mv.isEmpty());
        entry = playing ? song.getString("entryId") : "";
        base = playing ? Math.max(0, state.optLong("positionMs")) : 0;
        duration = playing ? Math.max(0, song.optLong("durationMs")) : 0;
        title = playing ? song.optString("title") : "";
        artist = playing ? song.optString("artist") : "";
        backing = playing && song.optBoolean("backing");
        canReduce = library && playing && !backing && state.optBoolean("canReduce");
        canSeek = playing && state.optBoolean("canSeek");
        hasPrevious = playing && state.optBoolean("hasPrevious");
        JSONArray queue = state.optJSONArray("queue");
        count = queue == null ? 0 : queue.length();
        next = count == 0 ? "" : queue.getJSONObject(0).optString("title");
        JSONArray lyrics = state.optJSONArray("lyrics");
        int n = !playing || lyrics == null ? 0 : lyrics.length();
        times = new long[n];
        lines = new String[n];
        timing = new LyricTiming[n];
        for (int i = 0; i < n; i++) {
            JSONObject item = lyrics.getJSONObject(i);
            times[i] = Math.max(i == 0 ? 0 : times[i-1], item.getLong("atMs"));
            lines[i] = item.getString("text");
            timing[i] = wordTiming(lines[i],item.optJSONArray("words"));
        }
    }

    private static LyricTiming wordTiming(String line,JSONArray words) {
        if (words==null || words.length()==0 || words.length()>1024) return null;
        int n=words.length();
        String[] text=new String[n];
        long[] at=new long[n], end=new long[n];
        for (int i=0;i<n;i++) {
            JSONObject word=words.optJSONObject(i);
            if (word==null) return null;
            at[i]=word.optLong("atMs",-1);
            end[i]=word.optLong("endMs",-1);
            text[i]=word.optString("text","");
        }
        return LyricTiming.words(line,at,end,text);
    }

    long lineEnd(int index) {
        return index+1<times.length ? times[index+1] : duration;
    }

    long position() {
        return Timeline.at(base, received, SystemClock.elapsedRealtime(), duration, paused);
    }
}
