package app.starmic.tv;

import android.graphics.Bitmap;
import android.media.AudioManager;
import android.graphics.BitmapFactory;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.util.Base64;

import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/** One immutable origin per room. All callbacks are fenced by the client lifetime. */
final class RoomClient {
    interface Sink {
        void session(String token);
        void pairing(String code, Bitmap image, long deadline, boolean demoEnabled);
        void state(RoomState room);
        void connection(boolean online, String text);
        void commandError(String text);
        void audioStatus(String text);
        void expired();
        void unreachable();
        void demoDisabled();
        void enrollmentRequired(boolean retry);
    }

    private final Sink sink;
    private final AudioManager manager;
    private LiveAudio audio;
    private RoomState current;
    private final String server;
    private final Handler main = new Handler(Looper.getMainLooper());
    private final ExecutorService sync = Executors.newSingleThreadExecutor();
    private final ExecutorService writes = Executors.newSingleThreadExecutor();
    private final ExecutorService pairing = Executors.newSingleThreadExecutor();
    private final ExecutorService grants = Executors.newSingleThreadExecutor();
    // Best-effort, bounded, independent from polling, commands, decoding and audio.
    private final ExecutorService pictureReports = new ThreadPoolExecutor(0,1,15,TimeUnit.SECONDS,
            new ArrayBlockingQueue<>(8), task -> new Thread(task,"starmic-picture-report"),
            new ThreadPoolExecutor.DiscardPolicy());
    private final Set<HttpURLConnection> active = ConcurrentHashMap.newKeySet();
    private volatile String token;
    private volatile boolean closed;
    private volatile boolean fetching;
    private volatile long newest = -1;

    RoomClient(String origin, String session, Sink sink, AudioManager manager) {
        this.manager = manager;
        server = Timeline.origin(origin);
        token = session;
        this.sink = sink;
    }

    void start(boolean demo) { start(demo, null); }

    void enroll(char[] digits) {
        if (closed || !token.isEmpty() || digits.length != 8) {
            Arrays.fill(digits, '\0');
            return;
        }
        start(false, digits);
    }

    private void start(boolean demo, char[] digits) {
        sync.execute(() -> {
            boolean initial = true;
            boolean sendOnce = digits != null;
            int retry = 0;
            while (!closed) {
                boolean enrolling = sendOnce;
                sendOnce = false;
                try {
                    String statusPath = "/api/state" + (initial ? "" : "?since=" + newest + "&wait=15");
                    long started = SystemClock.elapsedRealtime();
                    long before = newest;
                    JSONObject value;
                    JSONObject codeInfo = null;
                    if (token.isEmpty()) {
                        JSONObject created = enrolling ? issueWithPin(digits) :
                                json("/api/tv", new JSONObject().put("demo", demo));
                        String issued = created.getString("token");
                        if (issued.isEmpty()) throw new IOException();
                        value = created.getJSONObject("state");
                        codeInfo = created;
                    } else {
                        value = json(statusPath, null);
                        if (initial) loadCode(null, false);
                    }
                    RoomState validated = new RoomState(value);
                    if (codeInfo != null) {
                        String issued = codeInfo.getString("token");
                        token = issued;
                        post(() -> sink.session(issued));
                        loadCode(codeInfo, false);
                    }
                    accept(validated);
                    if (initial || retry != 0) post(() -> sink.connection(true, ""));
                    initial = false;
                    retry = 0;
                    if (before == newest && SystemClock.elapsedRealtime() - started < 250) sleep(250);
                } catch (Exception e) {
                    if (unauthorized(e) || closed) return;
                    if (!demo && token.isEmpty() && e instanceof ApiError
                            && ((ApiError)e).status == 403 && "TV_PIN".equals(((ApiError)e).code)) {
                        post(() -> sink.enrollmentRequired(enrolling));
                        return;
                    }
                    if (demo && e instanceof ApiError && ((ApiError)e).status == 403) {
                        post(sink::demoDisabled);
                        return;
                    }
                    if (e instanceof ApiError && ((ApiError)e).status == 403) {
                        post(() -> sink.connection(false, "访问被拒绝"));
                        return;
                    }
                    post(() -> sink.connection(false, message(e, "正在重连")));
                    if (initial && retry == 0 && !enrolling && !(e instanceof ApiError))
                        post(sink::unreachable);
                    sleep(Math.min(12000, 1000L << Math.min(retry++, 4)));
                }
            }
        });
    }

    // Sent once on the same immutable origin that requested TV enrollment.
    // Never retain the digits as a String, URL, preference or retry payload.
    private JSONObject issueWithPin(char[] digits) throws Exception {
        byte[] body = "{\"demo\":false,\"pin\":\"00000000\"}".getBytes(StandardCharsets.US_ASCII);
        try {
            for (int i = 0; i < digits.length; ++i) {
                if (digits[i] < '0' || digits[i] > '9') throw new IOException();
                body[body.length - 10 + i] = (byte) digits[i];
            }
            return new JSONObject(new String(request("/api/tv", body), StandardCharsets.UTF_8));
        } finally {
            Arrays.fill(digits, '\0');
            Arrays.fill(body, (byte)0);
        }
    }

    private synchronized void accept(RoomState state) {
        if (state.version < newest || closed) return;
        newest = state.version;
        post(() -> {
            if (state.version != newest) return;
            current = state;
            syncAudio(state);
            sink.state(state);
        });
    }

    // Called on the UI thread. The audio transport must already be attached
    // while the library room is idle so the gateway can register this player.
    private void syncAudio(RoomState state) {
        if (!state.library) {
            if (audio != null) audio.close();
            audio = null;
            sink.audioStatus("");
            return;
        }
        if (audio == null) {
            audio = new LiveAudio(server, token, manager, new LiveAudio.Listener() {
                @Override public void status(String message) {
                    post(() -> { if (current.library) sink.audioStatus(message); });
                }
                @Override public void pauseForFocus() {
                    post(() -> {
                        if (current.library && current.playing && !current.paused) send(current, "pause");
                    });
                }
                @Override public void expired() { post(sink::expired); }
            });
            audio.start();
        }
        audio.onState(state.playing, state.paused);
    }

    synchronized void loadCode(JSONObject initial, boolean renew) {
        if (closed || fetching || token.isEmpty()) return;
        fetching = true;
        pairing.execute(() -> {
            try {
                JSONObject info = initial != null ? initial : json(renew ? "/api/tv/code?renew=1" : "/api/tv/code", null);
                boolean demoEnabled = info.optBoolean("demoEnabled", true);
                String code = info.getString("code");
                if (!code.matches("[0-9]{6}")) throw new IOException();
                long expires = SystemClock.elapsedRealtime() + Math.max(1, info.optLong("expiresIn", 300)) * 1000;
                post(() -> sink.pairing(code, null, expires, demoEnabled));
                byte[] png = exchange("/api/tv/qr", null);
                BitmapFactory.Options opts = new BitmapFactory.Options();
                opts.inJustDecodeBounds = true;
                BitmapFactory.decodeByteArray(png, 0, png.length, opts);
                if (opts.outWidth < 1 || opts.outWidth > 2048 || opts.outHeight < 1 || opts.outHeight > 2048)
                    throw new IOException();
                Bitmap image = BitmapFactory.decodeByteArray(png, 0, png.length);
                if (image == null) throw new IOException();
                post(() -> sink.pairing(code, image, expires, demoEnabled));
            } catch (Exception e) {
                if (!unauthorized(e)) post(() -> sink.commandError(message(e, "点歌码读取失败")));
            } finally {
                fetching = false;
            }
        });
    }

    interface GrantCallback {
        void result(String status, Bitmap image, int expiresIn);
    }

    // The QR is a short-lived grant, not a room pairing code. Never put it in
    // preferences, a query string, a log, a share intent, or any external view.
    void grant(String action, GrantCallback callback) {
        if (closed || token.isEmpty()) return;
        grants.execute(() -> {
            try {
                JSONObject reply = json("/api/tv/connect", new JSONObject().put("action", action));
                if (callback == null) return;
                String status = reply.getString("status");
                int expires = reply.optInt("expiresIn", -1);
                String raw = reply.optString("image", "");
                Bitmap image = "waiting".equals(status) && !raw.isEmpty() ? decodeGrant(raw) : null;
                post(() -> callback.result(status, image, expires));
            } catch (Exception failure) {
                if (!unauthorized(failure) && callback != null) post(() -> callback.result("error", null, 0));
            }
        });
    }

    private static Bitmap decodeGrant(String encoded) throws IOException {
        if (encoded.length() > 768 * 1024) throw new IOException();
        byte[] png = Base64.decode(encoded, Base64.DEFAULT);
        try {
            BitmapFactory.Options options = new BitmapFactory.Options();
            options.inJustDecodeBounds = true;
            BitmapFactory.decodeByteArray(png, 0, png.length, options);
            if (!"image/png".equals(options.outMimeType) || options.outWidth <= 0 ||
                    options.outWidth > 1600 || options.outHeight <= 0 || options.outHeight > 1600) throw new IOException();
            Bitmap bitmap = BitmapFactory.decodeByteArray(png, 0, png.length);
            if (bitmap == null) throw new IOException();
            return bitmap;
        } finally {
            Arrays.fill(png,(byte)0);
        }
    }

    VideoInput openVideo(String id, boolean online) {
        if (closed) throw new IllegalStateException("Room closed");
        return new VideoInput(server,id,token,online);
    }

    void reportPicture(String id,String entry,String result) {
        if (closed || token.isEmpty() || !VideoPolicy.valid(id) || entry.isEmpty()) return;
        pictureReports.execute(() -> {
            if (closed) return;
            try {
                exchange("/api/tv/mv/"+id+"/report",
                        new JSONObject().put("action",result).put("entryId",entry));
            } catch (Exception ignored) {
                // Older servers may not implement the endpoint. Never invalidate
                // a room, log response details or retry a telemetry report.
            }
        });
    }

    void send(RoomState current, String action) {
        submit(current, action, -1);
    }

    void seek(RoomState current, boolean forward) {
        if (current == null || !current.canSeek) return;
        submit(current, "seek", Timeline.seekTarget(current.position(),current.duration,forward));
    }

    private void submit(RoomState current, String action, long position) {
        if (closed || token.isEmpty() || current == null || !current.playing) return;
        if ("mv".equals(action) && !current.mvAvailable) return;
        if ("previous".equals(action) && !current.hasPrevious) return;
        if ("vocal".equals(action) && !current.canReduce && !current.backing) return;
        if ("seek".equals(action) && (!current.canSeek || position < 0)) return;
        writes.execute(() -> {
            try {
                boolean ended = "ended".equals(action);
                JSONObject body = new JSONObject()
                        .put("entryId", current.entry)
                        .put("requestId", UUID.randomUUID().toString())
                        .put(ended ? "instance" : "action", ended ? current.instance : action);
                if ("seek".equals(action)) body.put("positionMs", position);
                if ("vocal".equals(action) && current.library) body.put("vocal", !current.vocal);
                accept(new RoomState(json(ended ? "/api/player/ended" : "/api/control", body)));
            } catch (Exception e) {
                if (!unauthorized(e) && !"ended".equals(action))
                    post(() -> sink.commandError(message(e, "操作未完成")));
            }
        });
    }

    private void post(Runnable callback) {
        if (!closed) main.post(() -> { if (!closed) callback.run(); });
    }

    private boolean unauthorized(Exception e) {
        if (!(e instanceof ApiError) || ((ApiError)e).status != 401) return false;
        post(sink::expired);
        return true;
    }

    private static String message(Exception e, String fallback) {
        if (e instanceof ApiError && e.getMessage() != null && !e.getMessage().isEmpty())
            return e.getMessage();
        return fallback;
    }

    private static void sleep(long ms) {
        try { Thread.sleep(ms); } catch (InterruptedException ignored) { Thread.currentThread().interrupt(); }
    }

    void close() {
        closed = true;
        if (audio != null) audio.close();
        audio = null;
        sync.shutdownNow();
        writes.shutdownNow();
        pairing.shutdownNow();
        grants.shutdownNow();
        pictureReports.shutdownNow();
        new Thread(() -> {
            for (HttpURLConnection c : active) c.disconnect();
        }, "tv-disconnect").start();
    }

    private static final class ApiError extends IOException {
        final int status;
        final String code;
        ApiError(int status, String detail) { this(status, detail, ""); }
        ApiError(int status, String detail, String code) {
            super(detail);
            this.status = status;
            this.code = code;
        }
    }

    private JSONObject json(String path, JSONObject data) throws Exception {
        return new JSONObject(new String(exchange(path, data), StandardCharsets.UTF_8));
    }

    private byte[] exchange(String path, JSONObject data) throws Exception {
        return request(path, data == null ? null : data.toString().getBytes(StandardCharsets.UTF_8));
    }

    private byte[] request(String path, byte[] body) throws Exception {
        HttpURLConnection c = (HttpURLConnection) new URL(server + path).openConnection();
        active.add(c);
        try {
            if (closed) throw new IOException();
            c.setInstanceFollowRedirects(false);
            c.setRequestProperty("X-StarMic-Version", Defaults.VERSION);
            c.setUseCaches(false);
            c.setConnectTimeout(4500);
            c.setReadTimeout(path.startsWith("/api/state?") || path.equals("/api/tv/connect") ? 22000 : 6500);
            if (!token.isEmpty()) c.setRequestProperty("Authorization", "Bearer " + token);
            if (body != null) {
                c.setRequestMethod("POST");
                c.setDoOutput(true);
                c.setRequestProperty("Content-Type", "application/json");
                c.setFixedLengthStreamingMode(body.length);
                try (OutputStream out = c.getOutputStream()) { out.write(body); }
            }
            int status = c.getResponseCode();
            boolean ok = status >= 200 && status < 300;
            if (status == 401) throw new ApiError(status, "");
            if (status >= 300 && status < 400) throw new ApiError(status, "不支持重定向");
            byte[] bytes;
            try (InputStream in = ok ? c.getInputStream() : c.getErrorStream()) {
                if (in == null) throw new ApiError(status, "");
                ByteArrayOutputStream buffer = new ByteArrayOutputStream();
                byte[] chunk = new byte[8192];
                int read;
                while ((read = in.read(chunk)) != -1) {
                    if (closed || buffer.size() + read > 1024 * 1024) throw new IOException();
                    buffer.write(chunk, 0, read);
                }
                bytes = buffer.toByteArray();
            }
            if (!ok) {
                JSONObject error = new JSONObject(new String(bytes, StandardCharsets.UTF_8));
                String detail = error.optString("error");
                throw new ApiError(status, detail.length() > 45 ? "" : detail, error.optString("code"));
            }
            return bytes;
        } finally {
            active.remove(c);
            c.disconnect();
        }
    }
}
