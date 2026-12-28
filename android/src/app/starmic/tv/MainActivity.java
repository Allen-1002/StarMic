package app.starmic.tv;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.SharedPreferences;
import android.graphics.Bitmap;
import android.media.AudioManager;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.text.InputType;
import android.view.KeyEvent;
import android.view.inputmethod.EditorInfo;
import android.view.View;
import android.view.WindowManager;
import android.widget.EditText;
import android.widget.FrameLayout;

public final class MainActivity extends Activity implements RoomClient.Sink {
    private final TvUpdater updates = new TvUpdater(this);
    private final Handler main = new Handler(Looper.getMainLooper());
    private SharedPreferences prefs;
    private RoomClient client;
    private Stage stage;
    private MovieLayer movie;
    private String server, ended = "";
    private long nextRenew;
    private boolean demo;
    private AlertDialog dialog;
    private GrantPanel grant;
    private LanDiscovery discovery;
    private boolean autoDiscovery, renewed;
    private AlertDialog discoveryBox;

    @Override public void dump(String prefix,java.io.FileDescriptor fd,
                               java.io.PrintWriter writer,String[] args) {
        if (movie!=null) movie.dump(writer);
    }

    @Override public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        prefs = getSharedPreferences("room", MODE_PRIVATE);
        server = prefs.getString("origin", Defaults.NAS);
        demo = prefs.getBoolean("demo", false);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        stage = new Stage(this, this::action);
        FrameLayout layers = new FrameLayout(this);
        movie = new MovieLayer(this,stage);
        layers.addView(movie,new FrameLayout.LayoutParams(-1,-1));
        layers.addView(stage,new FrameLayout.LayoutParams(-1,-1));
        setContentView(layers);
        stage.requestFocus();
    }

    @Override protected void onStart() {
        super.onStart();
        updates.newVisit();
        renewed = false;
        connect(savedToken());
    }

    @Override protected void onResume() {
        super.onResume();
        updates.resumed();
    }

    boolean canShowUpdate() {
        return stage.online && !isFinishing() && !isDestroyed()
                && (dialog==null || !dialog.isShowing()) && discovery==null;
    }

    boolean canOfferUpdate() {
        return canShowUpdate() && stage.room!=null && !stage.room.playing
                && (!stage.room.library || stage.room.outputReady || stage.room.canConnect || stage.room.canLogout);
    }

    @Override protected void onDestroy() {
        movie.destroy();
        super.onDestroy();
    }

    @Override protected void onStop() {
        movie.stop();
        updates.stop();
        stopDiscovery();
        if (dialog != null) dialog.dismiss();
        main.removeCallbacksAndMessages(null);
        if (client != null) client.close();
        client = null;
        super.onStop();
    }

    @SuppressWarnings("deprecation")
    @Override public void onWindowFocusChanged(boolean focus) {
        super.onWindowFocusChanged(focus);
        if (focus) getWindow().getDecorView().setSystemUiVisibility(
                View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY | View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN);
    }

    private String savedToken() {
        String saved = prefs.getString("origin", Defaults.NAS);
        return server.equals(saved) ? prefs.getString("token", "") : "";
    }

    private void connect(String token) {
        movie.stop();
        updates.begin(server);
        stopDiscovery();
        if (client != null) client.close();
        nextRenew = SystemClock.elapsedRealtime() + 10000;
        stage.reset(demo);
        main.removeCallbacks(tick);
        if (server.isEmpty()) {
            client = null;
            connection(false, "等待连接");
            discover(false);
            return;
        }
        main.post(tick);
        client = new RoomClient(server, token, this, getSystemService(AudioManager.class));
        client.start(demo);
    }

    private void create(boolean demoMode) {
        demo = demoMode;
        renewed = false;
        connect("");
    }

    private final Runnable tick = new Runnable() {
        @Override public void run() {
            if (client == null) return;
            long now = SystemClock.elapsedRealtime();
            if (stage.online && now >= nextRenew) {
                nextRenew = now + 10000;
                stage.code = "";
                stage.qr = null;
                stage.invalidate();
                client.loadCode(null, false);
            }
            RoomState current = stage.room;
            boolean running = stage.online && current != null && current.playing && !current.paused;
            if (running && current.demo && current.duration > 0 && current.position() >= current.duration
                    && !ended.equals(current.instance)) {
                ended = current.instance;
                client.send(current, "ended");
            }
            boolean clear = stage.errorUntil > 0 && now >= stage.errorUntil;
            if (clear) stage.errorUntil = 0;
            if (clear) stage.invalidate();
            updates.idle();
            main.postDelayed(this, running ? 80 : 500);
        }
    };

    private void protectOverlay(android.app.Dialog overlay) {
        // Some TV system images keep the underlying surface protected after a
        // secure IME closes. Explicitly scope protection to this overlay's life.
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        overlay.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
    }

    private void unprotectStage(android.app.Dialog overlay) {
        overlay.getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SECURE);
        if (dialog != null && dialog != overlay && dialog.isShowing()) return;
        getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SECURE);
        stage.requestFocus();
        stage.postInvalidateOnAnimation();
    }

    @Override public void enrollmentRequired(boolean retry) {
        stopDiscovery();
        connection(false, "等待设备码");
        if (client == null || (dialog != null && dialog.isShowing())) return;
        RoomClient target = client;
        AlertDialog prompt = new AlertDialog.Builder(this).setTitle("设备码").create();
        PinPad pad = new PinPad(this, prompt, digits -> {
            if (client != target) {
                java.util.Arrays.fill(digits, (char)0);
                return;
            }
            connection(false, "正在连接");
            target.enroll(digits);
        }, retry);
        prompt.setView(pad);
        dialog = prompt;
        protectOverlay(prompt);
        prompt.setOnDismissListener(d -> {
            pad.clear();
            unprotectStage(prompt);
            if (dialog == prompt) dialog = null;
        });
        prompt.show();
        pad.focusFirst();
    }

    private void showGrant() {
        if (client == null || !stage.online || stage.room == null || !stage.room.canConnect ||
                (dialog != null && dialog.isShowing())) return;
        AlertDialog overlay = new AlertDialog.Builder(this).create();
        GrantPanel panel = new GrantPanel(this, overlay, client);
        overlay.setView(panel);
        protectOverlay(overlay);
        overlay.setOnDismissListener(d -> {
            panel.close();
            unprotectStage(overlay);
            if (dialog == overlay) dialog = null;
            if (grant == panel) grant = null;
        });
        dialog = overlay;
        grant = panel;
        overlay.show();
        panel.show();
    }

    private void confirmLogout() {
        if (client == null || !stage.online || stage.room == null || !stage.room.canLogout ||
                stage.loggingOut || (dialog != null && dialog.isShowing())) return;
        RoomClient target = client;
        AlertDialog prompt = new AlertDialog.Builder(this)
                .setTitle("所有歌房退出 QQ 音乐？")
                .setNegativeButton("取消", null)
                .setPositiveButton("退出", (d, which) -> {
                    if (client != target || !stage.online || stage.room == null ||
                            !stage.room.canLogout || stage.loggingOut) return;
                    stage.loggingOut = true;
                    stage.updateButtons();
                    stage.invalidate();
                    target.grant("logout", (status, ignored, ttl) -> {
                        boolean success = "disconnected".equals(status);
                        // Keep a successful command latched until fresh state
                        // withdraws canLogout. Never repeat an ambiguous POST.
                        stage.loggingOut = success && stage.room != null && stage.room.canLogout;
                        stage.updateButtons();
                        commandError(success ? "已退出 QQ 音乐" : "退出失败");
                    });
                }).create();
        dialog = prompt;
        prompt.show();
        prompt.getButton(AlertDialog.BUTTON_NEGATIVE).requestFocus();
    }

    private void chooseServer(String next) {
        renewed = false;
        if (!server.equals(next)) {
            server = next;
            // A selected host must issue a fresh room. Never migrate a token,
            // a PIN or demo selection merely because a beacon was received.
            demo = false;
            connect("");
        } else connect(savedToken());
    }

    private void stopDiscovery() {
        if (discovery != null) discovery.close();
        discovery = null;
        autoDiscovery = false;
        if (discoveryBox != null) discoveryBox.dismiss();
        discoveryBox = null;
    }

    private void discover(boolean automatic) {
        if (dialog != null && dialog.isShowing()) return;
        stopDiscovery();
        autoDiscovery = automatic;
        RoomClient target = client;
        discovery = new LanDiscovery(this, origins -> {
            if (client != target || (automatic && stage.online)) return;
            stopDiscovery();
            if (dialog != null && dialog.isShowing()) return;
            if (automatic && origins.length == 0) {
                commandError("未发现星麦");
                return;
            }
            AlertDialog.Builder result = new AlertDialog.Builder(this)
                    .setTitle(origins.length == 0 ? "未发现星麦" : "选择服务器")
                    .setNegativeButton("取消",null)
                    .setNeutralButton("手动输入 IP", (d,which) -> main.post(this::editServer));
            if (origins.length > 0)
                result.setItems(origins, (d,i) -> chooseServer(origins[i]));
            dialog = result.show();
        });
        if (!automatic) {
            AlertDialog pending = new AlertDialog.Builder(this).setTitle("正在发现星麦")
                    .setNegativeButton("取消", (d,which) -> stopDiscovery())
                    .setNeutralButton("手动输入 IP", (d,which) -> {
                        stopDiscovery();
                        main.post(this::editServer);
                    }).create();
            pending.setOnCancelListener(d -> stopDiscovery());
            dialog = discoveryBox = pending;
            pending.show();
        }
        discovery.start();
    }

    @Override public void unreachable() {
        if (!stage.online && discovery == null) discover(true);
    }

    private void editServer() {
        stopDiscovery();
        if (dialog != null && dialog.isShowing()) return;
        EditText field = new EditText(this);
        field.setSingleLine(true);
        field.setText(server);
        field.setSelectAllOnFocus(true);
        field.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI
                | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        field.setImeOptions(EditorInfo.IME_ACTION_DONE | EditorInfo.IME_FLAG_NO_EXTRACT_UI);
        AlertDialog prompt = new AlertDialog.Builder(this).setTitle("手动输入 IP").setView(field)
                .setPositiveButton("连接", null).setNegativeButton("取消", null)
                .setNeutralButton("自动发现",(d,which) -> main.post(() -> discover(false))).create();
        dialog = prompt;
        View.OnClickListener submit = v -> {
            if (!prompt.isShowing()) return;
            try {
                String next = Timeline.origin(field.getText().toString());
                prompt.dismiss();
                chooseServer(next);
            } catch (IllegalArgumentException e) {
                field.setError("地址无效");
            }
        };
        prompt.setOnShowListener(d -> prompt.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(submit));
        field.setOnEditorActionListener((v, action, key) -> {
            if (action == EditorInfo.IME_ACTION_DONE || (key != null
                    && key.getKeyCode() == KeyEvent.KEYCODE_ENTER && key.getAction() == KeyEvent.ACTION_DOWN)) {
                submit.onClick(v);
                return true;
            }
            return false;
        });
        prompt.show();
        field.requestFocus();
    }

    private void action(String action) {
        if (client == null && !("server".equals(action) || "discover".equals(action)
                || "reconnect".equals(action))) return;
        switch (action) {
            case "update": updates.check(true); break;
            case "retry-mv": movie.retry(); break;
            case "grant": showGrant(); break;
            case "server": editServer(); break;
            case "discover": discover(false); break;
            case "logout": confirmLogout(); break;
            case "demo": create(true); break;
            case "live": create(false); break;
            case "refresh": client.loadCode(null, true); break;
            case "reconnect": renewed = false; connect(savedToken()); break;
            case "pair":
                stage.showPair = !stage.showPair;
                stage.updateButtons();
                stage.invalidate();
                break;
            default:
                if (stage.online) client.send(stage.room, action);
        }
    }

    @Override public boolean onKeyDown(int key, KeyEvent event) {
        if (key == KeyEvent.KEYCODE_BACK && stage.showPair) {
            action("pair");
            return true;
        }
        if (key == KeyEvent.KEYCODE_MENU) {
            editServer();
            return true;
        }
        RoomState room = stage.room;
        if (room != null && room.playing && event.getRepeatCount() == 0) {
            if (key == KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE || key == KeyEvent.KEYCODE_MEDIA_PLAY
                    || key == KeyEvent.KEYCODE_MEDIA_PAUSE || key == KeyEvent.KEYCODE_SPACE) {
                action(key == KeyEvent.KEYCODE_MEDIA_PLAY ? "resume" :
                        key == KeyEvent.KEYCODE_MEDIA_PAUSE ? "pause" : room.paused ? "resume" : "pause");
                return true;
            }
            if (key == KeyEvent.KEYCODE_MEDIA_NEXT) { action("next"); return true; }
            if (key == KeyEvent.KEYCODE_MEDIA_PREVIOUS) {
                if (room.hasPrevious) action("previous");
                return true;
            }
            if (key == KeyEvent.KEYCODE_MEDIA_FAST_FORWARD || key == KeyEvent.KEYCODE_MEDIA_REWIND) {
                if (stage.online && client != null && room.canSeek)
                    client.seek(room, key == KeyEvent.KEYCODE_MEDIA_FAST_FORWARD);
                return true;
            }
        }
        return super.onKeyDown(key, event);
    }

    @Override public void session(String token) {
        prefs.edit().putString("origin", server).putBoolean("demo", demo).putString("token", token).apply();
    }

    @Override public void pairing(String code, Bitmap image, long expiry, boolean demoEnabled) {
        if (stage.demoEnabled != demoEnabled) {
            stage.demoEnabled = demoEnabled;
            stage.updateButtons();
        }
        stage.code = code;
        stage.qr = image;
        nextRenew = expiry;
        stage.invalidate();
    }

    @Override public void state(RoomState room) {
        if (grant != null && !room.canConnect && dialog != null) {
            if (!room.library) dialog.dismiss();
            else if (room.outputReady) grant.success();
        }
        if (stage.room != null && stage.room.playing != room.playing) stage.showPair = false;
        stage.room = room;
        if (stage.online) movie.sync(client, room);
        if (!room.canLogout) stage.loggingOut = false;
        stage.demo = room.demo;
        stage.updateButtons();
        stage.invalidate();
    }

    @Override public void connection(boolean online, String message) {
        if (!online && grant != null && dialog != null) dialog.dismiss();
        if (online && autoDiscovery) stopDiscovery();
        stage.online = online;
        if (online) movie.sync(client,stage.room);
        else movie.stop();
        stage.connection = message;
        updates.connection(online);
        stage.updateButtons();
        stage.invalidate();
    }

    @Override public void audioStatus(String message) {
        stage.audioStatus = message;
        stage.invalidate();
    }

    @Override public void commandError(String message) {
        stage.error = message;
        stage.errorUntil = SystemClock.elapsedRealtime() + 3200;
        stage.invalidate();
    }

    @Override public void demoDisabled() {
        stage.demoEnabled = false;
        create(false);
        commandError("演示未开启");
    }

    @Override public void expired() {
        if (client == null) return;
        client.close();
        boolean priorSession = !savedToken().isEmpty();
        if (priorSession) prefs.edit().remove("token").apply();
        if (dialog != null && dialog.isShowing()) dialog.dismiss();
        stopDiscovery();
        if (priorSession && !renewed) {
            renewed = true;
            connect("");
            return;
        }
        stage.code = "";
        stage.qr = null;
        connection(false, "歌房已过期");
    }
}
