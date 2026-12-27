package app.starmic.tv;

import java.text.BreakIterator;
import java.util.Locale;

/** Absolute millisecond intervals, mapped to UTF-16 offsets for Android Paint. */
final class LyricTiming {
    final long[] starts, ends;
    final int[] edges;

    private LyricTiming(long[] starts, long[] ends, int[] edges) {
        this.starts = starts;
        this.ends = ends;
        this.edges = edges;
    }

    // Malformed optional word timing should not prevent an otherwise usable
    // line (or the rest of the room state) from being displayed.
    static LyricTiming words(String line, long[] at, long[] until, String[] words) {
        int n=words.length;
        if (n==0 || at.length!=n || until.length!=n) return null;
        int[] offsets=new int[n+1];
        for (int i=0;i<n;i++) {
            if (at[i]<0 || until[i]<=at[i] || (i>0 && at[i]<=at[i-1])
                    || words[i]==null || words[i].isEmpty() || !line.startsWith(words[i],offsets[i])) return null;
            offsets[i+1]=offsets[i]+words[i].length();
            if (offsets[i+1]<line.length() && Character.isLowSurrogate(line.charAt(offsets[i+1]))) return null;
        }
        return offsets[n]==line.length() ? new LyricTiming(at,until,offsets) : null;
    }

    static LyricTiming estimate(String line, long start, long next) {
        if (line.isEmpty()) return null;
        BreakIterator chars=BreakIterator.getCharacterInstance(Locale.ROOT);
        chars.setText(line);
        int count=0;
        chars.first();
        while (chars.next()!=BreakIterator.DONE) count++;
        if (count==0) return null;
        // For the final line of an unknown-length stream use a bounded estimate.
        long span=next>start ? next-start : Math.max(1800,Math.min(9000,320L*count));
        long[] at=new long[count], until=new long[count];
        int[] offsets=new int[count+1];
        chars.first();
        for (int i=0;i<count;i++) {
            at[i]=i==0 ? start : until[i-1];
            long delta=(long)(span*((i+1d)/count));
            until[i]=start+Math.min(Long.MAX_VALUE-start,delta);
            offsets[i+1]=chars.next();
        }
        return new LyricTiming(at,until,offsets);
    }

    // widths are cumulative advances of the fully shaped text, not slices
    // of separately rendered words. A gap holds the completed word's edge.
    float sweep(long position, float[] widths) {
        int i=Timeline.line(starts,position);
        if (i<0) return 0;
        float left=widths[edges[i]], right=widths[edges[i+1]];
        long end=i+1<starts.length ? Math.min(ends[i], starts[i+1]) : ends[i];
        if (position>=end) return right;
        return left+(right-left)*((position-starts[i])/(float)(end-starts[i]));
    }
}
