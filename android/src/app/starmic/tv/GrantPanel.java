package app.starmic.tv;

import android.app.AlertDialog;
import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Typeface;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.view.Gravity;
import android.widget.Button;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.TextView;

/** TV-owner-only consent flow. It never requests an image until activated. */
final class GrantPanel extends LinearLayout {
    private final Handler timer = new Handler(Looper.getMainLooper());
    private final AlertDialog dialog;
    private final RoomClient client;
    private final ImageView image;
    private final TextView status;
    private final Button refresh, cancel;
    private boolean open, active, busy;
    private long deadline;
    private int generation;
    private final Runnable expire = () -> stop("已过期", true);

    GrantPanel(Context context, AlertDialog dialog, RoomClient client) {
        super(context);
        this.dialog = dialog;
        this.client = client;
        setGravity(Gravity.CENTER);
        setOrientation(VERTICAL);
        setSaveEnabled(false);
        int padding = dp(12);
        setPadding(padding,padding,padding,padding);
        label("QQ 音乐扫码", 25, 0xfffaf8ff, 42, true);
        label("Music Assistant · 社区接入", 17, 0xffffaa90, 31, true);
        int size = Math.min(dp(242), getResources().getDisplayMetrics().heightPixels * 43 / 100);
        image = new ImageView(context);
        image.setScaleType(ImageView.ScaleType.FIT_CENTER);
        image.setSaveEnabled(false);
        image.setPadding(dp(7),dp(7),dp(7),dp(7));
        LayoutParams box = new LayoutParams(size,size);
        box.setMargins(0,dp(12),0,dp(5));
        addView(image,box);
        status = label("正在连接", 18, 0xfffaf8ff, 36, false);
        LinearLayout bar = new LinearLayout(context);
        bar.setGravity(Gravity.CENTER);
        addView(bar,new LayoutParams(-1,dp(55)));
        cancel = new Button(context);
        cancel.setText("取消");
        cancel.setOnClickListener(v -> dialog.cancel());
        refresh = new Button(context);
        refresh.setText("刷新");
        refresh.setOnClickListener(v -> start());
        bar.addView(cancel, new LayoutParams(dp(128),dp(52)));
        bar.addView(refresh, new LayoutParams(dp(128),dp(52)));
    }

    private TextView label(String text, int size, int color, int height, boolean bold) {
        TextView t = new TextView(getContext());
        t.setText(text);
        t.setTextSize(size);
        t.setTextColor(color);
        t.setGravity(Gravity.CENTER);
        t.setSingleLine();
        if (bold) t.setTypeface(Typeface.DEFAULT_BOLD);
        addView(t, new LayoutParams(-1,dp(height)));
        return t;
    }

    private int dp(int value) { return Math.round(getResources().getDisplayMetrics().density * value); }

    void show() {
        open = true;
        cancel.requestFocus();
        start();
    }

    private void start() {
        if (!open || busy || !dialog.isShowing()) return;
        stop("正在连接", true);
        active = true;
        deadline = SystemClock.elapsedRealtime() + 120000;
        timer.postAtTime(expire, SystemClock.uptimeMillis() + 120000);
        send("start");
    }

    private void send(String action) {
        if (!active || !open || busy || !dialog.isShowing()) return;
        if (SystemClock.elapsedRealtime() >= deadline) {
            expire.run();
            return;
        }
        final int request = generation;
        busy = true;
        refresh.setEnabled(false);
        client.grant(action, (state, bitmap, remaining) -> {
            if (request != generation || !active || !open || !dialog.isShowing()) return;
            busy = false;
            refresh.setEnabled(true);
            if ("connected".equals(state)) {
                success();
            } else if ("waiting".equals(state)) {
                long now = SystemClock.elapsedRealtime();
                if (remaining >= 0) deadline = Math.min(deadline,now + remaining * 1000L);
                if (deadline <= now) {
                    expire.run();
                    return;
                }
                if (bitmap != null) {
                    image.setBackgroundColor(0xffffffff);
                    image.setImageBitmap(bitmap);
                }
                status.setText(image.getDrawable() == null ? "正在连接" : "等待确认");
                timer.removeCallbacks(expire);
                timer.postDelayed(expire,deadline-now);
                timer.postDelayed(() -> send("poll"),2000);
            } else if ("expired".equals(state)) stop("已过期",false);
            else if ("cancelled".equals(state)) stop("已取消",false);
            else stop("连接失败",true);
        });
    }

    void success() {
        if (!open || !active) return;
        stop("已连接",false);
        refresh.setEnabled(false);
        cancel.setText("返回");
        timer.postDelayed(dialog::dismiss,750);
    }

    private void stop(String text, boolean abort) {
        generation++;
        timer.removeCallbacksAndMessages(null);
        image.setImageDrawable(null);
        image.setBackgroundColor(0x00000000);
        status.setText(text);
        refresh.setEnabled(true);
        busy = false;
        if (abort && active) client.grant("cancel",null);
        active = false;
    }

    void close() {
        open = false;
        stop("",true);
    }
}
