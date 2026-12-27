package app.starmic.tv;

import android.annotation.TargetApi;
import android.media.AudioAttributes;
import android.media.AudioFocusRequest;
import android.media.AudioFormat;
import android.media.AudioManager;
import android.media.AudioTrack;
import android.os.Build;
import android.os.SystemClock;
import android.util.Log;
import java.io.BufferedInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;

/**
 * The room gateway is the only media peer. Audio framing, not the independently
 * delivered UI snapshots, determines exactly which samples to play and flush.
 */
final class LiveAudio implements PcmProtocol.Output {
    interface Listener {
        void status(String label);
        void pauseForFocus();
        void expired();
    }

    private final String server, token;
    private final Listener listener;
    private final AudioManager manager;
    private final AudioAttributes attributes = new AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
            .build();
    private final Thread worker = new Thread(this::run, "starmic-pcm");
    private volatile HttpURLConnection connection;
    private volatile boolean closed;
    // Track and audio focus ownership are protected by this monitor. Neither
    // reading the socket nor waiting for output capacity ever holds the lock.
    private AudioTrack track;
    private AudioManager.OnAudioFocusChangeListener owner;
    private Object request;
    private boolean interrupted, sawPause;
    private long lastFrames;
    private boolean verifiedHead;

    LiveAudio(String server, String token, AudioManager manager, Listener listener) {
        this.server = Timeline.origin(server);
        this.token = token;
        this.manager = manager;
        this.listener = listener;
    }

    void start() { worker.start(); }

    private void run() {
        int attempts = 0;
        while (!closed) {
            long started = SystemClock.elapsedRealtime();
            HttpURLConnection http = null;
            try {
                http = (HttpURLConnection) new URL(server + "/api/tv/audio").openConnection();
                connection = http;
                if (closed) return;
                http.setConnectTimeout(4500);
                http.setReadTimeout(13000);
                http.setUseCaches(false);
                http.setInstanceFollowRedirects(false);
                http.setRequestProperty("X-StarMic-Version", Defaults.VERSION);
                http.setRequestProperty("Authorization", "Bearer " + token);
                http.setRequestProperty("Accept", "application/octet-stream");
                http.setRequestProperty("Accept-Encoding", "identity");
                int status = http.getResponseCode();
                if (status == 401) {
                    listener.expired();
                    return;
                }
                String type = http.getContentType();
                if (status != 200 || type == null ||
                        !"application/octet-stream".equalsIgnoreCase(type.split(";",2)[0].trim()))
                    throw new IOException("Invalid audio response");
                try (InputStream input = new BufferedInputStream(http.getInputStream(), 8192)) {
                    PcmProtocol.read(input, this);
                }
            } catch (IOException | RuntimeException failure) {
                // Intentionally never log a URL, bearer credential or response body.
                if (!closed) listener.status("音频重连中");
            } finally {
                reset();
                if (http != null) http.disconnect();
                connection = null;
            }
            if (closed) return;
            if (SystemClock.elapsedRealtime() - started >= 15000) attempts = 0;
            try { Thread.sleep(500L << Math.min(attempts++,4)); }
            catch (InterruptedException stopped) { return; }
        }
    }

    @Override public void ready() {
        if (!closed) listener.status("");
    }

    @Override public synchronized void reset() {
        if (track != null) {
            try {
                track.pause();
                track.flush();
            } catch (IllegalStateException ignored) {
                // A dead audio server can invalidate an otherwise initialized track.
            } finally {
                track.release();
                track = null;
            }
        }
        abandonFocus();
    }

    synchronized void onState(boolean playing, boolean paused) {
        // Never let a late gain notification restart audio after an interruption.
        // Require an explicit transition through paused/idle and back to playing.
        if (!interrupted) return;
        if (!playing || paused) sawPause = true;
        else if (sawPause) {
            interrupted = sawPause = false;
            listener.status("");
        }
    }

    private synchronized void lost(AudioManager.OnAudioFocusChangeListener who, int change) {
        if (!closed && owner == who && change < 0) interruptOutput();
    }

    private void interruptOutput() {
        interrupted = true;
        sawPause = false;
        reset();
        listener.status("音频焦点已释放");
        listener.pauseForFocus();
    }

    @SuppressWarnings("deprecation")
    private boolean obtainFocus() {
        if (manager == null) return false;
        owner = new AudioManager.OnAudioFocusChangeListener() {
            @Override public void onAudioFocusChange(int change) { lost(this, change); }
        };
        if (Build.VERSION.SDK_INT >= 26) {
            request = Focus26.acquire(manager, owner, attributes);
            return request != null;
        }
        return manager.requestAudioFocus(owner, AudioManager.STREAM_MUSIC, AudioManager.AUDIOFOCUS_GAIN)
                == AudioManager.AUDIOFOCUS_REQUEST_GRANTED;
    }

    @SuppressWarnings("deprecation")
    private void abandonFocus() {
        AudioManager.OnAudioFocusChangeListener old = owner;
        owner = null;
        if (old == null) return;
        if (Build.VERSION.SDK_INT >= 26) {
            if (request != null) Focus26.abandon(manager, request);
            request = null;
        } else manager.abandonAudioFocus(old);
    }

    @TargetApi(26)
    private static final class Focus26 {
        static Object acquire(AudioManager manager, AudioManager.OnAudioFocusChangeListener owner,
                              AudioAttributes attributes) {
            AudioFocusRequest target = new AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
                    .setAudioAttributes(attributes)
                    .setWillPauseWhenDucked(true)
                    .setOnAudioFocusChangeListener(owner)
                    .build();
            return manager.requestAudioFocus(target) == AudioManager.AUDIOFOCUS_REQUEST_GRANTED ? target : null;
        }

        static void abandon(AudioManager manager, Object target) {
            manager.abandonAudioFocusRequest((AudioFocusRequest) target);
        }
    }

    private void open(int rate) throws IOException {
        int min = AudioTrack.getMinBufferSize(rate, AudioFormat.CHANNEL_OUT_STEREO,
                AudioFormat.ENCODING_PCM_16BIT);
        if (min <= 0 || min > rate * PcmProtocol.FRAME_BYTES / 2)
            throw new IOException("Unsupported PCM format");
        if (!obtainFocus()) {
            interruptOutput();
            return;
        }
        // The gateway paces the stream. Keep ~160ms at most in our requested
        // hardware buffer unless the device explicitly requires more.
        int bytes = Math.max(min, rate * 160 / 1000 * PcmProtocol.FRAME_BYTES);
        AudioFormat format = new AudioFormat.Builder()
                .setChannelMask(AudioFormat.CHANNEL_OUT_STEREO)
                .setSampleRate(rate).setEncoding(AudioFormat.ENCODING_PCM_16BIT).build();
        track = new AudioTrack.Builder().setAudioAttributes(attributes)
                .setAudioFormat(format).setBufferSizeInBytes(bytes)
                .setTransferMode(AudioTrack.MODE_STREAM).build();
        if (track.getState() != AudioTrack.STATE_INITIALIZED) throw new IOException("AudioTrack init");
        lastFrames = 0;
        verifiedHead = false;
        track.play();
    }

    @Override public void samples(int rate, byte[] data, int length) throws IOException {
        // No unbounded receive queue. Process one packet at a time, applying
        // transport backpressure while Android's bounded output buffer is full.
        int offset = 0;
        long lastWrite = SystemClock.elapsedRealtime();
        while (offset < length) {
            synchronized (this) {
                if (closed || interrupted) return;
                if (track == null) {
                    if (offset != 0) return;
                    open(rate);
                    if (track == null) return;
                }
                int count = track.write(data, offset, length - offset, AudioTrack.WRITE_NON_BLOCKING);
                if (count < 0 || count % PcmProtocol.FRAME_BYTES != 0)
                    throw new IOException("AudioTrack write");
                if (count > 0) {
                    offset += count;
                    lastWrite = SystemClock.elapsedRealtime();
                    if (!verifiedHead) {
                        long frames = track.getPlaybackHeadPosition() & 0xffffffffL;
                        if (frames > lastFrames && lastFrames > 0) {
                            verifiedHead = true;
                            Log.i("StarMicAudio", "AudioTrack active hz=" + rate + " frames=" + frames);
                        }
                        lastFrames = frames;
                    }
                    continue;
                }
            }
            if (SystemClock.elapsedRealtime() - lastWrite > 900) throw new IOException("Output stalled");
            try { Thread.sleep(4); }
            catch (InterruptedException done) { throw new IOException("Closed"); }
        }
    }

    void close() {
        closed = true;
        worker.interrupt();
        reset();
        HttpURLConnection http = connection;
        if (http != null) new Thread(http::disconnect, "starmic-audio-stop").start();
    }
}
