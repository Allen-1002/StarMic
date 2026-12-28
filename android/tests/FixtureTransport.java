package app.starmic.tv;

import java.io.IOException;
import java.net.HttpURLConnection;
import java.net.Proxy;
import java.net.URL;

/** Test-only fake: the decoded placeholder is inspected, never resolved or contacted. */
final class VideoTransport {
    static HttpURLConnection open(URL source) throws IOException {
        if (java.net.CookieHandler.getDefault()!=null)
            throw new IOException("Unexpected Android cookie handler in test");
        if ("test=fixture-tls".equals(source.getQuery())) throw new javax.net.ssl.SSLHandshakeException("test");
        if ("test=fixture-timeout".equals(source.getQuery())) throw new java.net.SocketTimeoutException();
        if (!source.toString().equals("https://synthetic.fixture.qq.com/clip.mp4?test=fixture-only"))
            throw new IOException("Unexpected fixture");
        HttpURLConnection c=(HttpURLConnection)new URL("http://127.0.0.1:19323/clock").openConnection(Proxy.NO_PROXY);
        c.setInstanceFollowRedirects(false);
        c.setUseCaches(false);
        c.setConnectTimeout(2500);
        c.setReadTimeout(4500);
        return c;
    }
}
