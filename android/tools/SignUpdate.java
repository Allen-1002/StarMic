import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.KeyStore;
import java.security.MessageDigest;
import java.security.Signature;
import java.security.PrivateKey;
import java.util.Base64;
import java.util.HexFormat;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Run locally after apksigner verification. The NAS receives no signing material. */
public final class SignUpdate {
    public static void main(String[] args) throws Exception {
        Path apk = Path.of(args[0]);
        String info = Files.readAllLines(Path.of(args[1])).get(0);
        Matcher m = Pattern.compile("package: name='app\\.starmic\\.tv' versionCode='([1-9][0-9]*)' versionName='([0-9][A-Za-z0-9.+-]{0,47})'.*").matcher(info);
        if (!m.matches()) throw new IllegalArgumentException("Unexpected package");
        int code = Integer.parseInt(m.group(1));
        String name = m.group(2);
        long size = Files.size(apk);
        if (size <= 0 || size > 32L*1024*1024) throw new IllegalArgumentException("Unexpected APK size");
        String sha = HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(Files.readAllBytes(apk)));
        String content = "app.starmic.tv\n"+code+"\n"+name+"\n"+size+"\n"+sha;
        char[] pass = Files.readAllLines(Path.of(args[4])).get(0).toCharArray();
        KeyStore keys = KeyStore.getInstance(Path.of(args[2]).toFile(), pass);
        Signature signing = Signature.getInstance("SHA256withRSA");
        signing.initSign((PrivateKey) keys.getKey("starmicdebug",pass));
        signing.update(content.getBytes(StandardCharsets.UTF_8));
        String sig = Base64.getEncoder().encodeToString(signing.sign());
        String json = "{\"packageName\":\"app.starmic.tv\",\"versionCode\":"+code+
                ",\"versionName\":\""+name+"\",\"size\":"+size+",\"sha256\":\""+sha+
                "\",\"signature\":\""+sig+"\"}\n";
        Files.writeString(Path.of(args[3]),json);
    }
}
