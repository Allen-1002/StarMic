package app.starmic.tv;

import java.io.IOException;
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
        throw new IOException("Invalid video range");
    }
}
