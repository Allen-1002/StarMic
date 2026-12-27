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
import java.net.Proxy;
import java.net.SocketTimeoutException;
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
        HttpURLConnection c=(HttpURLConnection)new URL(url).openConnection(Proxy.NO_PROXY);
        c.setUseCaches(false);
        c.setInstanceFollowRedirects(false);
        c.setRequestProperty("X-StarMic-Version", Defaults.VERSION);
        c.setRequestProperty("Accept-Encoding","identity");
        c.setConnectTimeout(3500);
        c.setReadTimeout(15000);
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

    private static final class Failure extends IOException {
        Failure(String message) {super(message);}
    }
    static String explain(Exception e) {
        if(e instanceof Failure) return e.getMessage();
        if(e instanceof java.io.EOFException) return "下载不完整，请重试";
        if(e instanceof SocketTimeoutException) return "下载超时，请重试";
        if(e instanceof SecurityException) return "系统限制了安装包访问";
        if(e instanceof IOException) return "连接 NAS 失败，请重试";
        return "无法读取更新包";
    }
    private static File tempFile(Context context) throws IOException {
        for (File dir : new File[]{context.getCacheDir(),context.getFilesDir()}) {
            if (dir==null || dir.getUsableSpace()<512*1024L) continue;
            try { return File.createTempFile("starmic-", ".apk",dir); }
            catch(IOException unavailable) { /* Try the other private app directory. */ }
        }
        throw new Failure("电视存储空间不足或不可写");
    }
    @SuppressWarnings("deprecation")
    private void verifyArchive(Context context,File temp) throws Exception {
        PackageManager pm=context.getPackageManager();
        PackageInfo apk=null;
        byte[] signing=null;
        try {
            apk=pm.getPackageArchiveInfo(temp.getAbsolutePath(),flags());
            if(apk!=null) signing=certificate(apk);
        } catch (RuntimeException | IOException unavailable) {
            // Some vendor firmware omits SigningInfo for an uninstalled archive.
        }
        if(signing==null && Build.VERSION.SDK_INT>=28) {
            try {
                apk=pm.getPackageArchiveInfo(temp.getAbsolutePath(),PackageManager.GET_SIGNATURES);
                if(apk!=null && apk.signatures!=null && apk.signatures.length==1)
                    signing=apk.signatures[0].toByteArray();
            } catch (RuntimeException unavailable) {
                throw new Failure("系统无法解析安装包");
            }
        }
        if(apk==null) throw new Failure("系统无法解析安装包");
        if(!context.getPackageName().equals(apk.packageName)) throw new Failure("安装包名称不匹配");
        if(!name.equals(apk.versionName) || version(apk)!=code) throw new Failure("安装包版本不匹配");
        if(version(pm.getPackageInfo(context.getPackageName(),0))>=code) throw new Failure("已是最新版本");
        if(signing==null) throw new Failure("系统无法读取安装包签名");
        if(!Arrays.equals(signer,signing)) throw new Failure("安装包签名不匹配");
    }
    void download(Context context,Progress progress) throws Exception {
        for(int attempt=0;attempt<2;attempt++){
            try { downloadOnce(context,progress);return; }
            catch(Failure permanent){throw permanent;}
            catch(IOException transientError){
                if(attempt!=0 || Thread.currentThread().isInterrupted()) throw transientError;
                Thread.sleep(500);
            }
        }
    }
    private void downloadOnce(Context context,Progress progress) throws Exception {
        File temp=tempFile(context);
        HttpURLConnection c=null;
        try {
            c=open(origin+"/download/StarMic-TV.apk");
            int status=c.getResponseCode();
            if(status!=200) throw new Failure("下载失败 HTTP "+status);
            int length=c.getContentLength();
            if(length>=0 && length!=size) throw new Failure("安装包大小不匹配，请重新检查更新");
            if(temp.getUsableSpace()<size+256*1024L) throw new Failure("电视存储空间不足");
            MessageDigest digest=MessageDigest.getInstance("SHA-256");
            try(InputStream in=c.getInputStream();FileOutputStream out=new FileOutputStream(temp)) {
                byte[] data=new byte[16384];
                int total=0,n,last=-1;
                while ((n=in.read(data))!=-1) {
                    total+=n;
                    if(Thread.currentThread().isInterrupted()) throw new InterruptedException();
                    if(total>size) throw new Failure("安装包大小不匹配");
                    digest.update(data,0,n);
                    try {out.write(data,0,n);}
                    catch(IOException storage){throw new Failure("无法写入电视存储");}
                    int percent=(int)(total*100L/size);
                    if (percent!=last) {last=percent;progress.show(percent);}
                }
                if (total!=size) throw new java.io.EOFException();
            }
            StringBuilder hex=new StringBuilder();
            for(byte b:digest.digest()) hex.append(Integer.toHexString((b&255)|256).substring(1));
            if(!hash.equals(hex.toString())) throw new Failure("安装包完整性校验失败");
            verifyArchive(context,temp);
            if(Thread.currentThread().isInterrupted()) throw new InterruptedException();
            if(!temp.renameTo(UpdateProvider.apk(context))) throw new Failure("无法保存已验证的安装包");
        } finally {
            if(c!=null)c.disconnect();
            if(temp.exists())temp.delete();
        }
    }
}
