package app.starmic.tv;

import android.app.Activity;
import android.app.AlertDialog;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.GradientDrawable;
import android.view.Gravity;
import android.os.Build;
import android.view.ViewGroup;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.TextView;

/** Large focus targets for a ten-foot interface. */
final class UpdatePanel extends LinearLayout {
    private final AlertDialog dialog;
    private final TextView primary;
    private final int width;
    UpdatePanel(Activity host,AlertDialog box,String version,ProgressBar progress,
                Runnable positive,Runnable dismiss) {
        super(host);
        dialog=box;
        setOrientation(VERTICAL);
        setGravity(Gravity.CENTER_HORIZONTAL);
        width=Math.min(dp(550),(int)(host.getResources().getDisplayMetrics().widthPixels*.84f));
        setPadding(dp(28),dp(26),dp(28),dp(26));
        GradientDrawable surface=new GradientDrawable(GradientDrawable.Orientation.TL_BR,
                new int[]{0xff302536,0xff19192b});
        surface.setCornerRadius(dp(26));
        surface.setStroke(dp(1),0x32ffffff);
        setBackground(surface);
        ImageView mark=new ImageView(host);
        mark.setImageResource(R.drawable.logo);
        addView(mark,dp(54),dp(54));
        TextView title=label(progress==null?"星麦有新版本":"正在下载",27);
        title.setPadding(0,dp(8),0,0);
        addView(title);
        TextView number=label(version,19);
        number.setTextColor(0xffffb29a);
        number.setPadding(0,dp(5),0,dp(20));
        addView(number);
        if(progress!=null) {
            addView(progress,LayoutParams.MATCH_PARENT,dp(14));
            progress.setPadding(dp(18),0,dp(18),0);
        }
        LinearLayout buttons=new LinearLayout(host);
        buttons.setGravity(Gravity.CENTER);
        addView(buttons,LayoutParams.MATCH_PARENT,LayoutParams.WRAP_CONTENT);
        TextView later=button(progress==null?"稍后":"取消",dismiss);
        buttons.addView(later,slot());
        if(progress==null){
            primary=button("立即更新",positive);
            buttons.addView(primary,slot());
        } else primary=later;
        box.setOnCancelListener(d->dismiss.run());
        box.setView(this);
        box.setCanceledOnTouchOutside(false);
    }
    private LayoutParams slot(){
        LayoutParams p=new LayoutParams(0,dp(58),1f);
        p.setMargins(dp(7),dp(7),dp(7),0);
        return p;
    }
    private int dp(int n) {return Math.round(n*getResources().getDisplayMetrics().density);}
    private TextView label(String text,int size){
        TextView v=new TextView(getContext());
        v.setGravity(Gravity.CENTER);
        v.setTextColor(Color.WHITE);
        v.setTextSize(size);
        v.setText(text);
        v.setTypeface(Typeface.DEFAULT_BOLD);
        return v;
    }
    private void style(TextView v,boolean selected) {
        GradientDrawable bg=new GradientDrawable();
        bg.setCornerRadius(dp(24));
        bg.setColor(selected?0xffff907a:0x20ffffff);
        v.setTextColor(selected?0xff221726:Color.WHITE);
        v.setBackground(bg);
    }
    private TextView button(String text,Runnable action) {
        TextView v=label(text,20);
        v.setFocusable(true);
        if (Build.VERSION.SDK_INT>=26) v.setDefaultFocusHighlightEnabled(false);
        v.setOnFocusChangeListener((view,focus)->style(v,focus));
        v.setOnClickListener(view->{dialog.dismiss();action.run();});
        style(v,false);
        return v;
    }
    void show() {
        dialog.getWindow().setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));
        dialog.show();
        dialog.getWindow().setLayout(width,ViewGroup.LayoutParams.WRAP_CONTENT);
        primary.requestFocusFromTouch();
        primary.post(()->{if(dialog.isShowing()) primary.requestFocusFromTouch();});
    }
}
