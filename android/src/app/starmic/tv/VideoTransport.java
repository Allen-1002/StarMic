package app.starmic.tv;

import java.io.IOException;
import java.net.CookieHandler;
import java.net.HttpURLConnection;
import java.net.Proxy;
import java.net.URL;
import javax.net.ssl.HttpsURLConnection;

/** The player does not share the room request builder or any account state. */
final class VideoTransport {
    private VideoTransport() {}

    static HttpURLConnection open(URL source) throws IOException {
        // This app never installs a cookie manager. Fail closed if an embedding
        // application adds one, rather than forwarding or saving provider cookies.
        if (CookieHandler.getDefault()!=null) throw new IOException("Unexpected cookie handler");
        HttpsURLConnection http = (HttpsURLConnection)source.openConnection(Proxy.NO_PROXY);
        // Platform certificate and hostname verification stay enabled.
        http.setInstanceFollowRedirects(false);
        http.setUseCaches(false);
        http.setConnectTimeout(3500);
        http.setReadTimeout(4500);
        return http;
    }
}
