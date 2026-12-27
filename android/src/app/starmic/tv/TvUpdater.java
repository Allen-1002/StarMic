package app.starmic.tv;

import android.app.AlertDialog;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.provider.Settings;
import android.widget.ProgressBar;

/** Activity-owned UI. A new connection invalidates work for the previous origin. */
final class TvUpdater {
    private final MainActivity host;
    private String server;
    private Thread job;
    private AlertDialog prompt;
    private TvRelease offered, permissionPending;
    private boolean resumed, online, checkingManually, skipOnce, autoPrompt;
    private int declined;

    TvUpdater(MainActivity host) { this.host=host; }

    void begin(String origin) {
        stop();
        if (!origin.equals(server)) {
            permissionPending=null;
            skipOnce=false;
            declined=0;
        }
        server=origin;
    }

    void stop() {
        online=false;
        offered=null;
        if (job!=null) job.interrupt();
        job=null;
        hide();
    }

    void connection(boolean connected) {
        if (online==connected) return;
        online=connected;
        if (!connected) {
            if (autoPrompt) hide();
            offered=null;
            return;
        }
        if (skipOnce) { skipOnce=false;return; }
        if (permissionPending!=null) continueAfterPermission();
        else check(false);
    }

    void check(boolean manual) {
        if (!online || permissionPending!=null) return;
        if (job!=null) {
            if (manual) checkingManually=true;
            return;
        }
        checkingManually=manual;
        offered=null;
        String origin=server;
        job=new Thread(() -> {
            Thread task=Thread.currentThread();
            try {
                TvRelease result=TvRelease.check(host,origin);
                host.runOnUiThread(() -> {
                    if (task!=job) return;
                    job=null;
                    if (!online) return;
                    if (checkingManually) {
                        if (result==null) host.commandError("已是最新版本");
                        else offer(result,false);
                    } else if (result!=null && declined!=result.code) {
                        offered=result;
                        idle();
                    }
                });
            } catch (Exception ignored) {
                host.runOnUiThread(() -> {
                    if (task!=job) return;
                    job=null;
                    if (checkingManually && online) host.commandError("暂时无法检查更新");
                });
            }
        },"tv-version");
        job.start();
    }

    void idle() {
        if (!host.canOfferUpdate()) {
            if (autoPrompt) hide();
            return;
        }
        if (offered!=null && online && prompt==null && job==null && permissionPending==null)
            offer(offered,true);
    }
    private void hide() {
        if (prompt!=null) prompt.dismiss();
        prompt=null;
        autoPrompt=false;
    }
    private void decline(TvRelease release) {
        offered=null;
        declined=release.code;
    }
    private void offer(TvRelease release,boolean automatic) {
        if (prompt!=null || !host.canShowUpdate()) return;
        autoPrompt=automatic;
        AlertDialog dialog=new AlertDialog.Builder(host).create();
        dialog.setOnDismissListener(d->{ if (prompt==dialog) {prompt=null;autoPrompt=false;} });
        prompt=dialog;
        new UpdatePanel(host,dialog,release.name,null,()->{
            decline(release);
            hide();
            if (allowed()) download(release);
            else settings(release);
        },()->decline(release)).show();
    }
    private boolean allowed() {
        return Build.VERSION.SDK_INT<26 || host.getPackageManager().canRequestPackageInstalls();
    }
    private void settings(TvRelease release) {
        resumed=false;
        permissionPending=release;
        try {
            host.startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                    Uri.parse("package:"+host.getPackageName())));
        } catch (RuntimeException unavailable) {
            permissionPending=null;
            host.commandError("请在电视设置中允许星麦安装应用");
        }
    }
    void resumed() {
        resumed=true;
        continueAfterPermission();
    }
    private void continueAfterPermission() {
        if (!resumed || !online || permissionPending==null || job!=null) return;
        TvRelease release=permissionPending;
        permissionPending=null;
        if (allowed()) download(release);
        else host.commandError("未允许安装应用");
    }
    private void download(TvRelease release) {
        autoPrompt=false;
        ProgressBar bar=new ProgressBar(host,null,android.R.attr.progressBarStyleHorizontal);
        bar.setMax(100);
        AlertDialog dialog=new AlertDialog.Builder(host).create();
        prompt=dialog;
        new UpdatePanel(host,dialog,release.name,bar,null,this::cancel).show();
        job=new Thread(()->{
            Thread task=Thread.currentThread();
            try {
                release.download(host,progress->host.runOnUiThread(()->{
                    if (job==task) bar.setProgress(progress);
                }));
                host.runOnUiThread(()->{
                    if (task!=job) return;
                    job=null;
                    hide();
                    try {
                        Intent intent=new Intent(Intent.ACTION_VIEW)
                                .setDataAndType(UpdateProvider.URI,UpdateProvider.MIME)
                                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                        skipOnce=true;
                        host.startActivity(intent);
                    } catch (RuntimeException unavailable) {
                        skipOnce=false;
                        host.commandError("无法打开系统安装器");
                    }
                });
            } catch (Exception failure) {
                final String reason=TvRelease.explain(failure);
                android.util.Log.w("StarMicUpdate",reason+" ("+failure.getClass().getSimpleName()+")");
                host.runOnUiThread(()->{
                    if (task!=job) return;
                    job=null;
                    hide();
                    host.commandError(reason);
                });
            }
        },"tv-download");
        job.start();
    }
    private void cancel() {
        if (job!=null) job.interrupt();
        job=null;
        hide();
    }
    void newVisit() {
        resumed=false;
        if (!skipOnce && permissionPending==null) declined=0;
    }
}
