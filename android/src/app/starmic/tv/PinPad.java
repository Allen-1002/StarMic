package app.starmic.tv;

import android.app.AlertDialog;
import android.content.Context;
import android.graphics.Typeface;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;

import java.util.Arrays;

/** A TV-native masked keypad. No digit is put into an IME, layout state or autofill buffer. */
final class PinPad extends LinearLayout {
    interface Submit { void submit(char[] digits); }

    private final char[] digits = new char[8];
    private final TextView mask;
    private final Submit submit;
    private final AlertDialog dialog;
    private Button first, confirm;
    private int count;

    PinPad(Context context, AlertDialog dialog, Submit submit, boolean retry) {
        super(context);
        this.dialog = dialog;
        this.submit = submit;
        setOrientation(VERTICAL);
        setGravity(Gravity.CENTER);
        setSaveEnabled(false);
        mask = new TextView(context);
        mask.setGravity(Gravity.CENTER);
        mask.setTextSize(24);
        mask.setTypeface(Typeface.MONOSPACE);
        mask.setTextColor(0xffffb199);
        addView(mask, new LayoutParams(-1,dp(54)));
        refresh();
        if (retry) mask.setText("设备码无效");
        String[][] layout = {{"1","2","3"},{"4","5","6"},{"7","8","9"},{"取消","0","删除"}};
        for (String[] row : layout) {
            LinearLayout line = new LinearLayout(context);
            line.setGravity(Gravity.CENTER);
            addView(line, new LayoutParams(-1,dp(55)));
            for (String label : row) {
                Button key = new Button(context);
                key.setText(label);
                key.setTextSize(20);
                key.setPadding(0,0,0,0);
                key.setOnClickListener(v -> {
                    if (label.equals("删除")) remove();
                    else if (label.equals("取消")) dialog.cancel();
                    else addDigit(label.charAt(0));
                });
                line.addView(key, new LayoutParams(dp(114),dp(53)));
                if (first == null) first = key;
            }
        }
        confirm = new Button(context);
        confirm.setText("确认");
        confirm.setTextColor(0xffffb199);
        confirm.setTextSize(20);
        confirm.setOnClickListener(v -> confirm());
        addView(confirm,new LayoutParams(dp(342),dp(52)));
        dialog.setOnKeyListener((d,key,event) -> {
            int value = -1;
            if (key >= KeyEvent.KEYCODE_0 && key <= KeyEvent.KEYCODE_9) value = key-KeyEvent.KEYCODE_0;
            if (key >= KeyEvent.KEYCODE_NUMPAD_0 && key <= KeyEvent.KEYCODE_NUMPAD_9)
                value = key-KeyEvent.KEYCODE_NUMPAD_0;
            if (value < 0 && key != KeyEvent.KEYCODE_DEL && key != KeyEvent.KEYCODE_ENTER &&
                    key != KeyEvent.KEYCODE_NUMPAD_ENTER) return false;
            if (event.getAction() == KeyEvent.ACTION_DOWN && event.getRepeatCount() == 0) {
                if (value >= 0) addDigit((char)('0'+value));
                else if (key == KeyEvent.KEYCODE_DEL) remove();
                else confirm();
            }
            return true;
        });
    }

    private int dp(int value) { return Math.round(getResources().getDisplayMetrics().density * value); }

    void focusFirst() { first.requestFocus(); }

    private void refresh() {
        StringBuilder text = new StringBuilder();
        for (int i=0; i<digits.length; i++) text.append(i<count ? "● " : "○ ");
        mask.setText(text.toString().trim());
    }

    private void addDigit(char digit) {
        if (count >= digits.length) return;
        digits[count++] = digit;
        refresh();
        if (count == digits.length) confirm.requestFocus();
    }

    private void remove() {
        if (count > 0) digits[--count] = 0;
        refresh();
    }

    private void confirm() {
        if (!dialog.isShowing()) return;
        if (count != digits.length) {
            mask.setText("请输入 8 位数字");
            return;
        }
        char[] input = digits.clone();
        clear();
        dialog.dismiss();
        submit.submit(input);
    }

    void clear() {
        Arrays.fill(digits, (char)0);
        count = 0;
        refresh();
    }
}
