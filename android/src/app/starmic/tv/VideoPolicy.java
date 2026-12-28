package app.starmic.tv;

import java.io.IOException;
import java.net.URI;
import java.net.ProtocolException;
import java.net.SocketTimeoutException;
import javax.net.ssl.SSLException;
import java.net.URL;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Local MV identifiers are data, never locations supplied by an upstream provider. */
final class VideoPolicy {
    private static final Pattern ID = Pattern.compile("[0-9a-f]{24}");
    private static final Pattern CONTENT_RANGE = Pattern.compile("bytes ([0-9]+)-([0-9]+)/([0-9]+)");
    static final int BLOCK = 256 * 1024;

    static boolean valid(String id) {
        return id != null && ID.matcher(id).matches();
    }

    static String address(String server, String id) {
        if (!valid(id)) throw new IllegalArgumentException("Invalid video id");
        return Timeline.origin(server) + "/api/tv/mv/" + id;
    }

    static URL authorizedVideo(String raw, String expectedId, String id, long size, long format)
            throws IOException {
        if (!valid(expectedId) || !expectedId.equals(id) || size<=0 || size>64L*1024*1024*1024 ||
                (format!=264 && format!=265) || raw==null || raw.length()>16384)
            throw new IOException("Invalid video session");
        try {
            URI uri = new URI(raw);
            String host=uri.getHost();
            if (host!=null && host.length()<=253 && "https".equalsIgnoreCase(uri.getScheme())
                    && host.toLowerCase(Locale.ROOT).endsWith(".qq.com")
                    && host.matches("[a-zA-Z0-9.-]+") && !host.startsWith(".") && !host.contains("..")
                    && uri.getRawUserInfo()==null && uri.getRawFragment()==null
                    && (uri.getPort()==-1 || uri.getPort()==443)
                    && (host.equalsIgnoreCase(uri.getRawAuthority())
                        || (host+":443").equalsIgnoreCase(uri.getRawAuthority()))
                    && uri.getRawPath()!=null && uri.getRawPath().startsWith("/") && uri.getRawPath().length()>1
                    && raw.indexOf('\\')<0) {
                URL address=uri.toURL();
                if (host.equalsIgnoreCase(address.getHost()) && address.getUserInfo()==null
                        && address.getPort()==uri.getPort()) return address;
            }
        } catch (Exception ignored) {
            // An exception from URI/URL may carry the private signed address.
        }
        throw new IOException("Invalid video host");
    }

    // Use Android's canonical MIME rather than a device-specific component
    // name or the file extension. No fallback to an unrelated track.
    static String decoderMime(long format,String mime) {
        if (format==264 && ("video/avc".equalsIgnoreCase(mime) || "video/h264".equalsIgnoreCase(mime)))
            return "video/avc";
        if (format==265 && ("video/hevc".equalsIgnoreCase(mime) || "video/h265".equalsIgnoreCase(mime)))
            return "video/hevc";
        return null;
    }

    static String failure(Throwable problem,String fallback) {
        // Never serialize exception text. Android can wrap network failures.
        for (int depth=0;problem!=null && depth<6;depth++,problem=problem.getCause()) {
            if (problem instanceof SSLException) return "tls";
            if (problem instanceof SocketTimeoutException) return "timeout";
            if (problem instanceof ProtocolException) return "range";
        }
        return fallback;
    }

    static long rangeEnd(String header,long start,long limit,long size) throws IOException {
        Matcher m=CONTENT_RANGE.matcher(header==null ? "" : header);
        if (m.matches()) {
            try {
                long last=Long.parseLong(m.group(2));
                if (0<=start && start<=last && last<limit && limit<=size
                        && Long.parseLong(m.group(1))==start && Long.parseLong(m.group(3))==size)
                    return last+1;
            } catch (NumberFormatException ignored) { }
        }
        throw new ProtocolException("Invalid video range");
    }

    static long target(long position, long offset) {
        if (offset > 0 && position > Long.MAX_VALUE - offset) return Long.MAX_VALUE;
        return position + offset;
    }

    static long rangeSize(String header, long start, long knownSize) throws IOException {
        Matcher m = CONTENT_RANGE.matcher(header == null ? "" : header);
        if (m.matches()) {
            try {
                long total = Long.parseLong(m.group(3));
                if (start >= 0 && start < total && Long.parseLong(m.group(1)) == start &&
                        Long.parseLong(m.group(2)) == start + Math.min(total-start,BLOCK) - 1 &&
                        (knownSize < 0 || total == knownSize)) return total;
            } catch (NumberFormatException ignored) { }
        }
        throw new ProtocolException("Invalid video range");
    }
}
