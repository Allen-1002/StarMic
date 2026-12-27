package app.starmic.tv;

import android.graphics.Canvas;
import android.graphics.LinearGradient;
import android.graphics.Paint;
import android.graphics.Shader;
import android.graphics.Typeface;
import java.text.BreakIterator;
import java.util.Locale;

/** Measured only on a line/snapshot change. The frame loop reuses the shaped line. */
final class KaraokeLine {
    private static final float UNITS = 100f;
    private static final float SAFE_WIDTH = 1632f;
    private static final int UPCOMING = 0xffe8e7f4;
    private static final Shader SUNSET = new LinearGradient(0,-83,0,14,
            new int[]{0xffffe7af,0xffffa470,0xffff776d},new float[]{0,.52f,1},Shader.TileMode.CLAMP);
    private final Paint ink = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.SUBPIXEL_TEXT_FLAG);
    private final float[] widths;
    private final LyricTiming timing;
    private final String line;
    private final int split;
    private final float scale;
    private final long start, end;
    private final LyricTiming given;

    KaraokeLine(RoomState state, int index, Typeface font) {
        line=state.lines[index];
        start=state.times[index];
        end=state.lineEnd(index);
        given=state.timing[index];
        timing=given!=null ? given : LyricTiming.estimate(line,start,end);
        ink.setTypeface(font);
        ink.setTextSize(UNITS);
        widths=new float[line.length()+1];
        ink.getTextWidths(line,widths);
        float sum=0;
        for (int i=0;i<line.length();i++) {
            float width=widths[i];
            widths[i]=sum;
            sum+=width;
        }
        widths[line.length()]=sum;
        // Keep long CJK lines readable. Split at a cluster boundary and prefer
        // punctuation or a word break close to the midpoint.
        split = sum>SAFE_WIDTH/0.76f ? wrap() : line.length();
        float max=Math.max(widths[split],sum-widths[split]);
        scale=Math.min(split<line.length() ? .89f : 1.12f, SAFE_WIDTH/Math.max(1f,max));
    }

    boolean matches(RoomState state,int index) {
        return start==state.times[index] && end==state.lineEnd(index)
                && given==state.timing[index] && line.equals(state.lines[index]);
    }

    private int wrap() {
        BreakIterator it=BreakIterator.getCharacterInstance(Locale.ROOT);
        it.setText(line);
        float half=widths[line.length()]/2f, best=Float.POSITIVE_INFINITY;
        int chosen=line.length();
        for (int i=it.next();i!=BreakIterator.DONE && i<line.length();i=it.next()) {
            int a=line.codePointBefore(i), b=line.codePointAt(i);
            float score=Math.abs(widths[i]-half);
            if ("，。！？、：；…,.!?;:）】》”".indexOf(b)>=0 || "（【《“".indexOf(a)>=0) score+=280;
            if (a<128 && b<128 && Character.isLetterOrDigit(a) && Character.isLetterOrDigit(b)) score+=270;
            if (Character.isWhitespace(a) || "，。！？、：；…,.!?".indexOf(a)>=0) score-=105;
            if (score<best) {chosen=i;best=score;}
        }
        return chosen;
    }

    void draw(Canvas c, long position, float baseline, float entrance) {
        draw(c,position,baseline,entrance,false);
    }

    void draw(Canvas c, long position, float baseline, float entrance, boolean video) {
        if (line.isEmpty() || timing==null) return;
        float edge=timing.sweep(position,widths);
        boolean wrapped=split<line.length();
        float zoom=scale*(.965f+.035f*entrance);
        c.save();
        c.translate(960,baseline);
        c.scale(zoom,zoom);
        row(c,0,split,wrapped ? -65f : 0,edge,video);
        if (wrapped) row(c,split,line.length(),56f,edge,video);
        c.restore();
    }

    private void row(Canvas c,int from,int to,float baseline,float edge,boolean video) {
        // Always paint the complete run. Clipping a second pass preserves
        // shaping, kerning, combining marks and CJK glyphs at the moving edge.
        float advance=widths[to]-widths[from];
        if (advance<=0) return;
        float width=ink.measureText(line,from,to);
        float left=-width/2;
        c.save();
        c.translate(left,baseline);
        ink.setShader(null);
        if (video) {
            ink.setColor(0xaa0a0913);
            ink.setStrokeJoin(Paint.Join.ROUND);
            ink.setStyle(Paint.Style.STROKE);
            ink.setStrokeWidth(7);
            c.drawText(line,from,to,0,0,ink);
            ink.setStyle(Paint.Style.FILL);
        }
        ink.setColor(UPCOMING);
        c.drawText(line,from,to,0,0,ink);
        float fraction=(edge-widths[from])/advance;
        if (fraction>0) {
            if (fraction<1) c.clipRect(-32,-130,width*fraction,48);
            ink.setColor(0xffffffff);
            ink.setShader(SUNSET);
            c.drawText(line,from,to,0,0,ink);
        }
        c.restore();
    }
}
