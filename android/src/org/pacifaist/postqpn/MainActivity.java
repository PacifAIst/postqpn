// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.graphics.Typeface;
import android.os.Bundle;
import android.text.InputType;
import android.view.View;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import org.pacifaist.postqpn.mobile.Listener;
import org.pacifaist.postqpn.mobile.Mobile;

/**
 * The whole app (stage 1): paste an invite, join it, send the reply code
 * back, and watch the session. The work is done by the Go core
 * (package mobile), the same code as the command line's.
 */
public final class MainActivity extends Activity {
    private EditText code;
    private TextView log;
    private ScrollView scroll;
    private Button join;
    private Button share;
    private Button stop;
    private String reply = "";
    private boolean running;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        int pad = dp(16);
        root.setPadding(pad, pad, pad, pad);

        TextView tagline = new TextView(this);
        tagline.setText(R.string.tagline);
        root.addView(tagline);

        code = new EditText(this);
        code.setHint(R.string.code_hint);
        code.setMinLines(3);
        code.setMaxLines(6);
        code.setTypeface(Typeface.MONOSPACE);
        code.setTextSize(12);
        code.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        root.addView(code, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        Button paste = button(R.string.paste, v -> pasteCode());
        join = button(R.string.join, v -> start());
        stop = button(R.string.stop, v -> Mobile.stop());
        stop.setEnabled(false);
        row.addView(paste);
        row.addView(join);
        row.addView(stop);
        root.addView(row);

        share = button(R.string.share_reply, v -> shareReply());
        share.setEnabled(false);
        root.addView(share, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));

        log = new TextView(this);
        log.setTypeface(Typeface.MONOSPACE);
        log.setTextSize(12);
        log.setTextIsSelectable(true);
        scroll = new ScrollView(this);
        scroll.addView(log);
        root.addView(scroll, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        TextView version = new TextView(this);
        version.setText("Core " + Mobile.version());
        version.setTextSize(10);
        root.addView(version);

        setContentView(root);
    }

    private Button button(int text, View.OnClickListener l) {
        Button b = new Button(this);
        b.setText(text);
        b.setOnClickListener(l);
        return b;
    }

    private int dp(int v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }

    private ClipboardManager clipboard() {
        return (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
    }

    private void pasteCode() {
        ClipboardManager cm = clipboard();
        if (cm != null && cm.hasPrimaryClip() && cm.getPrimaryClip().getItemCount() > 0) {
            CharSequence t = cm.getPrimaryClip().getItemAt(0).coerceToText(this);
            if (t != null) {
                code.setText(t.toString().trim());
            }
        }
    }

    private void start() {
        final String invite = code.getText().toString().trim();
        if (invite.isEmpty() || running) {
            return;
        }
        running = true;
        reply = "";
        log.setText("");
        share.setEnabled(false);
        join.setEnabled(false);
        stop.setEnabled(true);
        final Listener listener = new Listener() {
            @Override
            public void line(String s) {
                runOnUiThread(() -> append(s));
            }

            @Override
            public void reply(String s) {
                runOnUiThread(() -> {
                    reply = s;
                    share.setEnabled(true);
                    ClipboardManager cm = clipboard();
                    if (cm != null) {
                        cm.setPrimaryClip(ClipData.newPlainText("PostQPN reply code", s));
                        Toast.makeText(MainActivity.this, R.string.reply_copied, Toast.LENGTH_SHORT).show();
                    }
                });
            }

            @Override
            public void done(long rc, String text) {
                runOnUiThread(() -> {
                    if (rc == 0) {
                        append("✔ " + getString(R.string.ended));
                    } else {
                        append("✖ " + text + " (exit code " + rc + ")");
                    }
                    running = false;
                    join.setEnabled(true);
                    stop.setEnabled(false);
                });
            }
        };
        new Thread(() -> Mobile.join(invite, listener), "postqpn-session").start();
    }

    private void shareReply() {
        if (reply.isEmpty()) {
            return;
        }
        Intent send = new Intent(Intent.ACTION_SEND);
        send.setType("text/plain");
        send.putExtra(Intent.EXTRA_TEXT, reply);
        startActivity(Intent.createChooser(send, getString(R.string.step_reply)));
    }

    private void append(String s) {
        log.append(s);
        log.append("\n");
        scroll.post(() -> scroll.fullScroll(View.FOCUS_DOWN));
    }

    @Override
    protected void onDestroy() {
        if (running) {
            Mobile.stop();
        }
        super.onDestroy();
    }
}
