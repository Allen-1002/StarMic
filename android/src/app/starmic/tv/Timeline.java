package app.starmic.tv;

import java.net.URI;
import java.util.Locale;

/** Time advances from a fresh server snapshot, never from a repeating UI counter. */
final class Timeline {
    static long at(long base, long received, long now, long duration, boolean paused) {
        long delta = paused || now <= received ? 0 : now - received;
        long cap = duration > 0 ? duration : Long.MAX_VALUE;
        long start = Math.min(cap, Math.max(0, base));
        return start + Math.min(delta, cap - start);
    }

    static long seekTarget(long position, long duration, boolean forward) {
        long end = duration > 0 ? duration - 1 : Long.MAX_VALUE;
        long now = Math.max(0,Math.min(end,position));
        return forward ? now + Math.min(10000L,end-now) : Math.max(0,now-10000L);
    }

    static int line(long[] times, long position) {
        int start = 0, end = times.length;
        while (start < end) {
            int mid = start + (end - start) / 2;
            if (times[mid] <= position) start = mid + 1;
            else end = mid;
        }
        return start - 1;
    }

    static String clock(long ms) {
        long secs = Math.max(0, ms) / 1000;
        return String.format(Locale.ROOT, "%02d:%02d", secs / 60, secs % 60);
    }

    static String origin(String input) {
        String raw = input.trim();
        if (!raw.contains("://")) {
            if (raw.matches("[0-9]{1,3}(\\.[0-9]{1,3}){3}/?")) {
                String host = raw.replace("/", "");
                for (String octet : host.split("\\."))
                    if ((octet.length()>1 && octet.startsWith("0")) || Integer.parseInt(octet)>255)
                        throw new IllegalArgumentException("Invalid IPv4 address");
                raw = host + ":9321";
            }
            raw = "http://" + raw;
        }
        URI uri = URI.create(raw);
        if (!("http".equalsIgnoreCase(uri.getScheme()) || "https".equalsIgnoreCase(uri.getScheme()))
                || uri.getHost() == null || uri.getRawUserInfo() != null || uri.getRawQuery() != null
                || uri.getRawFragment() != null || uri.getPort() == 0 || uri.getPort() > 65535
                || uri.getRawAuthority().endsWith(":")
                || !("".equals(uri.getRawPath()) || "/".equals(uri.getRawPath()))) {
            throw new IllegalArgumentException("Invalid NAS origin");
        }
        return uri.getScheme().toLowerCase(Locale.ROOT) + "://" + uri.getRawAuthority().toLowerCase(Locale.ROOT);
    }
}
