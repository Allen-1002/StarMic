package app.starmic.tv;

import java.net.Inet4Address;
import java.net.InetAddress;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;

/** Passive advertisements contain no host or URL. Only the observed sender is eligible. */
final class LanAddress {
    static final int PORT = 39321;
    private static final byte[] ANNOUNCEMENT = "STARMIC/1 9321".getBytes(StandardCharsets.US_ASCII);

    static boolean announcement(byte[] bytes, int count) {
        return count == ANNOUNCEMENT.length && count <= bytes.length &&
                Arrays.equals(ANNOUNCEMENT, Arrays.copyOf(bytes, count));
    }

    static boolean matches(InetAddress host, InetAddress me, int prefix) {
        if (!(host instanceof Inet4Address) || !(me instanceof Inet4Address)
                || !host.isSiteLocalAddress() || !me.isSiteLocalAddress() || host.equals(me)
                || prefix < 1 || prefix > 31) return false;
        int local = bits(me), peer = bits(host);
        int mask = -1 << (32-prefix);
        if ((local & mask) != (peer & mask)) return false;
        // /31 is point-to-point. Other networks reserve both boundary addresses.
        return prefix == 31 || ((peer & ~mask) != 0 && (peer & ~mask) != ~mask);
    }

    private static int bits(InetAddress host) {
        int result = 0;
        for (byte octet : host.getAddress()) result = (result << 8) | (octet & 255);
        return result;
    }
}
