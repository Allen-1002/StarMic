package app.starmic.tv;

import java.io.DataInputStream;
import java.io.IOException;
import java.io.InputStream;

/** StarMic room stream. Numeric headers are big endian, sample bytes stay little endian. */
final class PcmProtocol {
    static final int FRAME_BYTES = 4;
    static final int MAX_PACKET = 64 * 1024;

    interface Output {
        void ready();
        void reset();
        void samples(int rate, byte[] data, int length) throws IOException;
    }

    private static void require(boolean ok) throws IOException {
        if (!ok) throw new IOException("Invalid room audio framing");
    }

    static void read(InputStream stream, Output output) throws IOException {
        DataInputStream in = new DataInputStream(stream);
        require(in.readInt() == 0x534d3031); // SM01
        output.ready();
        int rate = 0;
        // Reuse a single packet, independent of the size advertised by a peer.
        byte[] pcm = new byte[MAX_PACKET];
        try {
            while (!Thread.currentThread().isInterrupted()) {
                int kind = in.readUnsignedByte();
                int size = in.readInt();
                switch (kind) {
                    case 0:
                        require(size == 0);
                        break;
                    case 1:
                        require(size == 6);
                        rate = in.readInt();
                        require(rate == 44100 || rate == 48000);
                        require(in.readUnsignedByte() == 2 && in.readUnsignedByte() == 16);
                        output.reset();
                        break;
                    case 2:
                        require(rate != 0 && size > 0 && size <= MAX_PACKET && size % FRAME_BYTES == 0);
                        in.readFully(pcm, 0, size);
                        output.samples(rate, pcm, size);
                        break;
                    case 3: // pause: keep the negotiated format
                    case 4: // stop: require a new configuration
                        require(size == 0);
                        if (kind == 4) rate = 0;
                        output.reset();
                        break;
                    default:
                        throw new IOException("Unknown room audio frame");
                }
            }
        } finally {
            output.reset();
        }
    }
}
