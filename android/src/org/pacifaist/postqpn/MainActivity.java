// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.graphics.Typeface;
import android.net.VpnService;
import android.os.Bundle;
import android.text.InputType;
import android.view.View;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import org.pacifaist.postqpn.mobile.Listener;
import org.pacifaist.postqpn.mobile.Mobile;

/**
 * The app's screen: paste an invite, join it, send the reply code back,
 * and watch the session. With "Tunnel (VPN)" the session runs in
 * TunnelService and the phone gets a VPN interface into the tunnel;
 * without it, the session only proves the connection (encrypted pings).
 * The work is done by the Go core (package mobile), the same code as the
 * command line's. No lambdas: the build compiles against android.jar.
 */
public final class MainActivity extends Activity {
    private static final int REQ_VPN = 1;

    /** Where the running session's output goes (TunnelService forwards to it). */
    static volatile Listener sink;

    private EditText code;
    private TextView log;
    private ScrollView scroll;
    private Button join;
    private Button share;
    private Button stop;
    private CheckBox tunnel;
    private String reply = "";
    private String pending = "";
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

        tunnel = new CheckBox(this);
        tunnel.setText(R.string.tunnel);
        tunnel.setChecked(true);
        root.addView(tunnel);

        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        Button paste = button(R.string.paste, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                pasteCode();
            }
        });
        join = button(R.string.join, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                start();
            }
        });
        stop = button(R.string.stop, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                Mobile.stop();
            }
        });
        stop.setEnabled(false);
        row.addView(paste);
        row.addView(join);
        row.addView(stop);
        root.addView(row);

        share = button(R.string.share_reply, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                shareReply();
            }
        });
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
        String invite = code.getText().toString().trim();
        if (invite.isEmpty() || running) {
            return;
        }
        if (tunnel.isChecked()) {
            pending = invite;
            Intent consent = VpnService.prepare(this);
            if (consent != null) {
                startActivityForResult(consent, REQ_VPN); // Android asks the user once
            } else {
                begin(invite, true);
            }
            return;
        }
        begin(invite, false);
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == REQ_VPN) {
            if (result == RESULT_OK && !pending.isEmpty()) {
                begin(pending, true);
            } else {
                append("✖ " + getString(R.string.vpn_refused));
            }
        }
    }

    private void begin(final String invite, boolean withTunnel) {
        running = true;
        reply = "";
        log.setText("");
        share.setEnabled(false);
        join.setEnabled(false);
        stop.setEnabled(true);
        sink = new UiListener();
        if (withTunnel) {
            Intent i = new Intent(this, TunnelService.class);
            i.putExtra(TunnelService.EXTRA_INVITE, invite);
            startService(i);
        } else {
            new Thread(new Runnable() {
                @Override
                public void run() {
                    Mobile.join(invite, sink);
                }
            }, "postqpn-session").start();
        }
    }

    /** Puts the session's output on the screen. */
    private final class UiListener implements Listener {
        @Override
        public void line(final String s) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    append(s);
                }
            });
        }

        @Override
        public void reply(final String s) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    reply = s;
                    share.setEnabled(true);
                    ClipboardManager cm = clipboard();
                    if (cm != null) {
                        cm.setPrimaryClip(ClipData.newPlainText("PostQPN reply code", s));
                        Toast.makeText(MainActivity.this, R.string.reply_copied, Toast.LENGTH_SHORT).show();
                    }
                }
            });
        }

        @Override
        public void done(final long rc, final String text) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    if (rc == 0) {
                        append("✔ " + getString(R.string.ended));
                    } else {
                        append("✖ " + text + " (exit code " + rc + ")");
                    }
                    running = false;
                    join.setEnabled(true);
                    stop.setEnabled(false);
                }
            });
        }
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
        scroll.post(new Runnable() {
            @Override
            public void run() {
                scroll.fullScroll(View.FOCUS_DOWN);
            }
        });
    }
}
