package app.starmic.tv;

import android.content.Context;
import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.wifi.WifiManager;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.HttpURLConnection;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Proxy;
import java.net.SocketTimeoutException;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashSet;

/** One short, cancellable listener. Never sends scans, account or room credentials. */
final class LanDiscovery {
    interface Callback { void results(String[] origins); }

    private final Context app;
    private final Callback callback;
    private final Handler main = new Handler(Looper.getMainLooper());
    private volatile boolean stopped;
    private volatile DatagramSocket socket;
    private volatile HttpURLConnection probe;

    LanDiscovery(Context context, Callback callback) {
        app = context.getApplicationContext();
        this.callback = callback;
    }

    void start() { new Thread(this::listen, "starmic-discovery").start(); }

    void close() {
        stopped = true;
        DatagramSocket listener = socket;
        if (listener != null) listener.close();
        HttpURLConnection active = probe;
        if (active != null) new Thread(active::disconnect,"starmic-probe-close").start();
    }

    @SuppressWarnings("deprecation")
    private Network matchingNetwork(InetAddress peer) {
        ConnectivityManager manager = app.getSystemService(ConnectivityManager.class);
        if (manager == null || !peer.isSiteLocalAddress()) return null;
        for (Network network: manager.getAllNetworks()) {
            NetworkCapabilities caps = manager.getNetworkCapabilities(network);
            if (caps == null || caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
                    || !(caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ||
                         caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET))) continue;
            LinkProperties properties = manager.getLinkProperties(network);
            if (properties == null) continue;
            for (LinkAddress local : properties.getLinkAddresses())
                if (LanAddress.matches(peer, local.getAddress(), local.getPrefixLength())) return network;
        }
        return null;
    }

    private void listen() {
        LinkedHashSet<String> seen = new LinkedHashSet<>(), found = new LinkedHashSet<>();
        WifiManager.MulticastLock lock = null;
        final long deadline = SystemClock.elapsedRealtime() + 6000;
        try (DatagramSocket listener = new DatagramSocket(null)) {
            socket = listener;
            if (stopped) return;
            listener.setReuseAddress(true);
            listener.bind(new InetSocketAddress("0.0.0.0", LanAddress.PORT));
            listener.setSoTimeout(500);
            try {
                WifiManager wifi = app.getSystemService(WifiManager.class);
                if (wifi != null) {
                    lock = wifi.createMulticastLock("StarMic.discovery");
                    lock.acquire();
                }
            } catch (RuntimeException noWifi) { lock = null; }
            byte[] data = new byte[64];
            while (!stopped && SystemClock.elapsedRealtime() < deadline && seen.size() < 8) {
                DatagramPacket packet = new DatagramPacket(data,data.length);
                try { listener.receive(packet); }
                catch (SocketTimeoutException timeout) { continue; }
                if (LanAddress.announcement(data,packet.getLength()))
                    check(packet.getAddress(),seen,found);
            }
        } catch (Exception ignored) {
            // Some devices or routers block UDP. Manual input stays available.
        } finally {
            if (lock != null && lock.isHeld()) lock.release();
            socket = null;
            if (!stopped) main.post(() -> {
                if (!stopped) callback.results(found.toArray(new String[0]));
            });
        }
    }

    private void check(InetAddress sender, LinkedHashSet<String> seen, LinkedHashSet<String> found) {
        if (stopped || !sender.isSiteLocalAddress()) return;
        String host = sender.getHostAddress();
        if (host == null || seen.contains(host)) return;
        Network network = matchingNetwork(sender);
        if (network == null) return;
        seen.add(host);
        String origin = "http://" + host + ":9321";
        HttpURLConnection c = null;
        try {
            c = (HttpURLConnection)network.openConnection(new URL(origin + "/api/health"),Proxy.NO_PROXY);
            probe = c;
            if (stopped) return;
            c.setConnectTimeout(850);
            c.setReadTimeout(950);
            c.setInstanceFollowRedirects(false);
            c.setRequestProperty("X-StarMic-Version", Defaults.VERSION);
            c.setUseCaches(false);
            c.setRequestProperty("Accept","application/json");
            if (c.getResponseCode() != 200) return;
            try (InputStream input = c.getInputStream()) {
                ByteArrayOutputStream output = new ByteArrayOutputStream();
                byte[] bytes = new byte[512];
                int n;
                long limit = SystemClock.elapsedRealtime()+1200;
                while ((n=input.read(bytes))!=-1) {
                    if (stopped || output.size()+n>4096 || SystemClock.elapsedRealtime()>limit) return;
                    output.write(bytes,0,n);
                }
                JSONObject json = new JSONObject(new String(output.toByteArray(),StandardCharsets.UTF_8));
                if ("StarMic".equals(json.opt("name")) && Boolean.TRUE.equals(json.opt("lanJoin"))) found.add(origin);
            }
        } catch (Exception ignored) {
            // A malformed or unreachable advertisement is not a candidate.
        } finally {
            probe = null;
            if (c != null) c.disconnect();
        }
    }
}
