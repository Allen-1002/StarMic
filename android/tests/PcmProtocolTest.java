package app.starmic.tv;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

public final class PcmProtocolTest {
    static final class Frames {
        final ByteArrayOutputStream buffer = new ByteArrayOutputStream();
        final DataOutputStream out = new DataOutputStream(buffer);
        Frames() throws IOException { out.writeBytes("SM01"); }
        Frames frame(int type, int size) throws IOException {
            out.writeByte(type); out.writeInt(size); return this;
        }
        Frames format(int hz, int channels, int bits) throws IOException {
            frame(1,6); out.writeInt(hz); out.writeByte(channels); out.writeByte(bits); return this;
        }
        Frames pcm(int size) throws IOException {
            frame(2,size);
            for (int i = 0; i < size; ++i) out.writeByte(i);
            return this;
        }
        byte[] data() { return buffer.toByteArray(); }
    }

    static final class Counter implements PcmProtocol.Output {
        final List<String> events = new ArrayList<>();
        @Override public void ready() { events.add("ready"); }
        @Override public void reset() { events.add("reset"); }
        @Override public void samples(int hz, byte[] data, int n) {
            events.add(hz + ":" + n);
            for (int i = 0; i < n; ++i) assert data[i] == (byte)i;
        }
    }

    static Counter read(byte[] data, boolean valid) {
        Counter c = new Counter();
        try {
            PcmProtocol.read(new ByteArrayInputStream(data) {
                @Override public synchronized int read(byte[] b, int off, int n) {
                    return super.read(b,off,Math.min(3,n));
                }
            },c);
            throw new AssertionError("No EOF");
        } catch (EOFException e) {
            assert valid : "Unexpected EOF for malformed input";
        } catch (IOException e) {
            assert !valid : e;
        }
        return c;
    }

    public static void main(String[] args) throws Exception {
        Frames f = new Frames().frame(0,0).format(44100,2,16).pcm(12).frame(3,0).pcm(4)
                .frame(4,0).format(48000,2,16).pcm(65536);
        assert read(f.data(),true).events.equals(Arrays.asList("ready","reset","44100:12",
                "reset","44100:4","reset","reset","48000:65536","reset"));
        byte[] cut = new Frames().format(44100,2,16).pcm(12).data();
        assert read(Arrays.copyOf(cut,cut.length-1),true).events.equals(Arrays.asList("ready","reset","reset"));
        read(new byte[4],false);
        read(new Frames().pcm(4).data(),false);
        read(new Frames().format(44100,2,16).frame(4,0).pcm(4).data(),false);
        read(new Frames().format(96000,2,16).data(),false);
        read(new Frames().format(48000,1,16).data(),false);
        read(new Frames().format(48000,2,24).data(),false);
        read(new Frames().frame(1,7).data(),false);
        for (int i : new int[]{0,3,4,5}) read(new Frames().frame(i,1).data(),false);
        for (int size : new int[]{-1,0,1,6,65540,Integer.MAX_VALUE})
            read(new Frames().format(44100,2,16).frame(2,size).data(),false);
        System.out.println("SM01 framing, fragmentation, pause, stop, renegotiation and bounds passed.");
    }
}
