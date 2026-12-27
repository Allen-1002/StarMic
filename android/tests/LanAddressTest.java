package app.starmic.tv;

import java.net.InetAddress;
import java.nio.charset.StandardCharsets;

public final class LanAddressTest {
    static boolean valid(String line) {
        byte[] bytes = line.getBytes(StandardCharsets.UTF_8);
        return LanAddress.announcement(bytes,bytes.length);
    }
    static boolean same(String host,String local,int prefix) throws Exception {
        return LanAddress.matches(InetAddress.getByName(host),InetAddress.getByName(local),prefix);
    }
    public static void main(String[] args) throws Exception {
        assert valid("STARMIC/1 9321");
        assert !valid("STARMIC/1 9321\n");
        assert !valid("STARMIC/1 9321 http://other");
        assert !valid("STARMIC/2 9321");
        assert !valid("STARMIC/1 22");
        assert !valid("STARMIC/1 09321");
        assert !valid("STARMIC/1 9321\0");
        assert same("10.23.45.42","10.23.45.20",24);
        assert !same("10.23.45.42","10.23.45.20",27);
        assert !same("10.23.45.255","10.23.45.20",24);
        assert !same("10.23.45.0","10.23.45.20",24);
        assert !same("10.23.45.20","10.23.45.20",24);
        assert same("172.30.254.8","172.30.1.3",16);
        assert same("10.0.2.2","10.0.2.15",24);
        assert !same("10.0.3.1","10.0.2.15",24);
        assert !same("127.0.0.1","127.0.0.5",24);
        assert !same("172.32.0.1","172.32.0.2",24);
        assert !same("192.168.1.1","10.0.0.2",0);
        assert !same("::1","10.0.0.2",24);
        assert !same("169.254.0.1","169.254.0.2",16);
        assert !same("224.0.0.1","192.168.1.2",24);
        System.out.println("Passive LAN beacon and source subnet checks passed.");
    }
}
