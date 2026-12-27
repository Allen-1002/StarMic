package app.starmic.tv;

import android.content.Context;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.os.Build;
import android.util.Base64;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.Signature;
import java.security.cert.CertificateFactory;
import java.util.Arrays;

/** Signed metadata and downloads always use the selected room's origin, without a bearer. */
final class TvRelease {
    private static final int LIMIT=32*1024*1024;
    private final String origin, hash;
    final String name;
    final int code, size;
    private final byte[] signer;

    @SuppressWarnings("deprecation")
    private static int flags() {
        return Build.VERSION.SDK_INT>=28 ? PackageManager.GET_SIGNING_CERTIFICATES : PackageManager.GET_SIGNATURES;
    }
    @SuppressWarnings("deprecation")
    private static long version(PackageInfo info) {
        return Build.VERSION.SDK_INT>=28 ? info.getLongVersionCode() : info.versionCode;
    }
    @SuppressWarnings("deprecation")
    private static byte[] certificate(PackageInfo info) throws IOException {
        android.content.pm.Signature[] signers=Build.VERSION.SDK_INT>=28 ?
                info.signingInfo.getApkContentsSigners() : info.signatures;
        if (signers==null || signers.length!=1) throw new IOException();
        return signers[0].toByteArray();
    }
    private TvRelease(Context context,String origin,JSONObject info,PackageInfo installed) throws Exception {
        this.origin=origin;
        if (!context.getPackageName().equals(info.getString("packageName"))) throw new IOException();
        name=info.getString("versionName");
        hash=info.getString("sha256");
        size=info.getInt("size");
        code=info.getInt("versionCode");
        if (code<=0 || size<=0 || size>LIMIT || !name.matches("[0-9][A-Za-z0-9.+-]{0,47}")
                || !hash.matches("[0-9a-f]{64}")) throw new IOException();
        signer=certificate(installed);
        Signature verify=Signature.getInstance("SHA256withRSA");
        verify.initVerify(CertificateFactory.getInstance("X.509").generateCertificate(new ByteArrayInputStream(signer)));
        String signed=context.getPackageName()+"\n"+code+"\n"+name+"\n"+size+"\n"+hash;
        verify.update(signed.getBytes(StandardCharsets.UTF_8));
        if (!verify.verify(Base64.decode(info.getString("signature"),Base64.NO_WRAP))) throw new IOException();
    }
    private static HttpURLConnection open(String url) throws IOException {
        HttpURLConnection c=(HttpURLConnection)new URL(url).openConnection();
        c.setUseCaches(false);
        c.setInstanceFollowRedirects(false);
        c.setRequestProperty("X-StarMic-Version", Defaults.VERSION);
        c.setRequestProperty("Accept-Encoding","identity");
        c.setConnectTimeout(3500);
        c.setReadTimeout(6000);
        return c;
    }
    static TvRelease check(Context context,String source) throws Exception {
        String origin=Timeline.origin(source);
        HttpURLConnection c=open(origin+"/api/tv/update");
        try {
            if (c.getResponseCode()!=200) throw new IOException();
            ByteArrayOutputStream buffer=new ByteArrayOutputStream();
            try(InputStream in=c.getInputStream()) {
                byte[] data=new byte[1024];
                int n;
                while ((n=in.read(data))!=-1) {
                    if (buffer.size()+n>4096 || Thread.currentThread().isInterrupted()) throw new IOException();
                    buffer.write(data,0,n);
                }
            }
            PackageInfo local=context.getPackageManager().getPackageInfo(context.getPackageName(),flags());
            TvRelease next=new TvRelease(context,origin,new JSONObject(buffer.toString("UTF-8")),local);
            return next.code>version(local) ? next : null;
        } finally { c.disconnect(); }
    }
    interface Progress { void show(int percent); }

    void download(Context context,Progress progress) throws Exception {
        File temp=File.createTempFile("starmic-",".apk",context.getCacheDir());
        HttpURLConnection c=open(origin+"/download/StarMic-TV.apk");
        try {
            if (c.getResponseCode()!=200 || (c.getContentLengthLong()>=0 && c.getContentLengthLong()!=size))
                throw new IOException();
            MessageDigest digest=MessageDigest.getInstance("SHA-256");
            try(InputStream in=c.getInputStream();FileOutputStream out=new FileOutputStream(temp)) {
                byte[] data=new byte[16384];
                int total=0,n,last=-1;
                while ((n=in.read(data))!=-1) {
                    total+=n;
                    if (total>size || Thread.currentThread().isInterrupted()) throw new IOException();
                    digest.update(data,0,n);
                    out.write(data,0,n);
                    int percent=(int)(total*100L/size);
                    if (percent!=last) { last=percent;progress.show(percent); }
                }
                if (total!=size) throw new IOException();
            }
            StringBuilder hex=new StringBuilder();
            for(byte b:digest.digest()) hex.append(Integer.toHexString((b&255)|256).substring(1));
            if (!hash.equals(hex.toString())) throw new IOException();
            PackageManager pm=context.getPackageManager();
            PackageInfo apk=pm.getPackageArchiveInfo(temp.getAbsolutePath(),flags());
            if (apk==null || !context.getPackageName().equals(apk.packageName) || !name.equals(apk.versionName)
                    || version(apk)!=code || version(pm.getPackageInfo(context.getPackageName(),0))>=code
                    || !Arrays.equals(signer,certificate(apk)) || Thread.currentThread().isInterrupted()
                    || !temp.renameTo(UpdateProvider.apk(context))) throw new IOException();
        } finally {
            c.disconnect();
            if (temp.exists()) temp.delete();
        }
    }
}
