// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.graphics.Color;
import android.graphics.Typeface;
import android.net.VpnService;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.Switch;
import android.widget.TextView;
import android.widget.Toast;

import java.util.regex.Matcher;
import java.util.regex.Pattern;

import org.pacifaist.postqpn.mobile.Listener;
import org.pacifaist.postqpn.mobile.Mobile;

/**
 * The app's one screen, kept simple for anyone: paste the invite, copy the
 * reply code back, compare the safety number, disconnect. The switch sends
 * all internet traffic through the other device when it offers that (an
 * exit node, such as your VPS). The technical log is under "Details".
 * The work is done by the Go core (package mobile), the same code as the
 * command line's. No lambdas: the build compiles against android.jar.
 */
public final class MainActivity extends Activity {
    private static final int REQ_VPN = 1;
    private static final Pattern SAFETY = Pattern.compile("Safety number: (\\d{3} \\d{3})");

    /** Where the running session's output goes (TunnelService forwards to it). */
    static volatile Listener sink;

    private TextView status;
    private TextView detail;
    private TextView safety;
    private TextView log;
    private ScrollView logScroll;
    private Button connect;
    private Button copy;
    private Button disconnect;
    private Switch allTraffic;
    private String reply = "";
    private String pending = "";
    private boolean running;
    private boolean viaRelay;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        int pad = dp(20);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setPadding(pad, pad, pad, pad);
        root.setBackgroundColor(Color.WHITE);

        LinearLayout header = new LinearLayout(this);
        header.setOrientation(LinearLayout.HORIZONTAL);
        header.setGravity(Gravity.CENTER_VERTICAL);
        ImageView logo = new ImageView(this);
        logo.setImageResource(R.mipmap.ic_launcher);
        header.addView(logo, new LinearLayout.LayoutParams(dp(56), dp(56)));
        TextView name = new TextView(this);
        name.setText(R.string.app_name);
        name.setTextSize(26);
        name.setTypeface(Typeface.DEFAULT_BOLD);
        name.setTextColor(getColor(R.color.logo_background));
        name.setPadding(dp(12), 0, 0, 0);
        header.addView(name);
        root.addView(header);

        status = text(22, true);
        status.setText(R.string.status_idle);
        status.setPadding(0, dp(24), 0, dp(4));
        root.addView(status);
        detail = text(15, false);
        detail.setText(R.string.how_to);
        root.addView(detail);
        safety = text(28, true);
        safety.setTextColor(getColor(R.color.logo_background));
        safety.setPadding(0, dp(12), 0, 0);
        safety.setVisibility(View.GONE);
        root.addView(safety);

        connect = big(R.string.paste_connect, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                pasteAndConnect();
            }
        });
        copy = big(R.string.copy_reply, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                copyReply();
            }
        });
        disconnect = big(R.string.disconnect, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                Mobile.stop();
            }
        });
        copy.setEnabled(false);
        disconnect.setEnabled(false);
        root.addView(connect, full());
        root.addView(copy, full());
        root.addView(disconnect, full());

        allTraffic = new Switch(this);
        allTraffic.setText(R.string.all_traffic);
        allTraffic.setChecked(true);
        allTraffic.setTextSize(15);
        allTraffic.setPadding(0, dp(16), 0, dp(8));
        root.addView(allTraffic, full());

        Button details = new Button(this, null, android.R.attr.borderlessButtonStyle);
        details.setText(R.string.details);
        details.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                logScroll.setVisibility(logScroll.getVisibility() == View.VISIBLE ? View.GONE : View.VISIBLE);
            }
        });
        root.addView(details);

        log = new TextView(this);
        log.setTypeface(Typeface.MONOSPACE);
        log.setTextSize(11);
        log.setTextIsSelectable(true);
        logScroll = new ScrollView(this);
        logScroll.addView(log);
        logScroll.setVisibility(View.GONE);
        root.addView(logScroll, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        TextView version = text(10, false);
        version.setText(getString(R.string.experimental) + "  ·  core " + Mobile.version());
        root.addView(version);

        setContentView(root);
    }

    private TextView text(int sp, boolean bold) {
        TextView t = new TextView(this);
        t.setTextSize(sp);
        t.setTextColor(Color.rgb(0x20, 0x20, 0x20));
        if (bold) {
            t.setTypeface(Typeface.DEFAULT_BOLD);
        }
        return t;
    }

    private Button big(int text, View.OnClickListener l) {
        Button b = new Button(this);
        b.setText(text);
        b.setTextSize(18);
        b.setAllCaps(false);
        b.setMinHeight(dp(56));
        b.setOnClickListener(l);
        return b;
    }

    private LinearLayout.LayoutParams full() {
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        p.topMargin = dp(8);
        return p;
    }

    private int dp(int v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }

    private ClipboardManager clipboard() {
        return (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
    }

    /** Takes the invite from the clipboard (copied from the messenger) and connects. */
    private void pasteAndConnect() {
        if (running) {
            return;
        }
        String invite = "";
        ClipboardManager cm = clipboard();
        if (cm != null && cm.hasPrimaryClip() && cm.getPrimaryClip().getItemCount() > 0) {
            CharSequence t = cm.getPrimaryClip().getItemAt(0).coerceToText(this);
            if (t != null) {
                invite = t.toString().trim();
            }
        }
        if (!invite.contains("PQN1-") && !invite.startsWith("http")) {
            Toast.makeText(this, R.string.copy_invite_first, Toast.LENGTH_LONG).show();
            return;
        }
        pending = invite;
        Intent consent = VpnService.prepare(this);
        if (consent != null) {
            startActivityForResult(consent, REQ_VPN); // Android asks once
        } else {
            begin(invite);
        }
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == REQ_VPN) {
            if (result == RESULT_OK && !pending.isEmpty()) {
                begin(pending);
            } else {
                status.setText(R.string.status_idle);
                detail.setText(R.string.vpn_refused);
            }
        }
    }

    private void begin(String invite) {
        running = true;
        viaRelay = false;
        reply = "";
        log.setText("");
        safety.setVisibility(View.GONE);
        status.setText(R.string.status_connecting);
        detail.setText("");
        connect.setEnabled(false);
        copy.setEnabled(false);
        disconnect.setEnabled(true);
        allTraffic.setEnabled(false);
        sink = new UiListener();
        Intent i = new Intent(this, TunnelService.class);
        i.putExtra(TunnelService.EXTRA_INVITE, invite);
        i.putExtra(TunnelService.EXTRA_ALL, allTraffic.isChecked());
        startService(i);
    }

    private void copyReply() {
        ClipboardManager cm = clipboard();
        if (cm != null && !reply.isEmpty()) {
            cm.setPrimaryClip(ClipData.newPlainText("PostQPN reply code", reply));
            Toast.makeText(this, R.string.reply_copied, Toast.LENGTH_LONG).show();
        }
    }

    /** Reads the session's lines for the status card, and keeps them under Details. */
    private void onLine(String s) {
        log.append(s);
        log.append("\n");
        if (s.contains("Invite decrypted")) {
            status.setText(R.string.status_reply);
            detail.setText(R.string.step_reply);
        } else if (s.contains("goes through your relay")) {
            viaRelay = true;
        } else if (s.contains("Tunnel up")) {
            status.setText(viaRelay ? R.string.status_connected_relay : R.string.status_connected);
            detail.setText(R.string.status_private);
        } else if (s.contains("All internet traffic of this device goes through")) {
            detail.setText(R.string.status_all_traffic);
        } else if (s.contains("does not offer to be an exit node")) {
            detail.setText(R.string.status_no_exit);
        }
        Matcher m = SAFETY.matcher(s);
        if (m.find()) {
            safety.setText(getString(R.string.safety, m.group(1)));
            safety.setVisibility(View.VISIBLE);
        }
    }

    /** Puts the session's output on the screen (from a background thread). */
    private final class UiListener implements Listener {
        @Override
        public void line(final String s) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    onLine(s);
                }
            });
        }

        @Override
        public void reply(final String s) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    reply = s;
                    copy.setEnabled(true);
                    copyReply(); // already on the clipboard; the button copies it again
                }
            });
        }

        @Override
        public void done(final long rc, final String text) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    running = false;
                    status.setText(R.string.status_idle);
                    detail.setText(rc == 0 ? getString(R.string.ended) : text);
                    log.append(rc == 0 ? "✔ " + getString(R.string.ended) + "\n" : "✖ " + text + " (exit code " + rc + ")\n");
                    connect.setEnabled(true);
                    copy.setEnabled(false);
                    disconnect.setEnabled(false);
                    allTraffic.setEnabled(true);
                }
            });
        }
    }
}
