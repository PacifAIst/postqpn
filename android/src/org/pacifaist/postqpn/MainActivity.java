// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.VpnService;
import android.os.Build;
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
 * exit node, such as your VPS). The session runs in TunnelService, in the
 * background; reopening the screen shows it again. The technical log is
 * under "Details". No lambdas: the build compiles against android.jar.
 */
public final class MainActivity extends Activity {
    private static final int REQ_VPN = 1;
    private static final Pattern SAFETY = Pattern.compile("Safety number: (\\d{3} \\d{3})");
    private static final int BLUE = Color.rgb(0x0B, 0x3D, 0x5C);
    private static final int INK = Color.rgb(0x22, 0x2B, 0x33);
    private static final int MUTED = Color.rgb(0x5B, 0x66, 0x70);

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
    private boolean viaRelay;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        int pad = dp(16);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setPadding(pad, pad, pad, pad);
        root.setBackgroundColor(Color.rgb(0xF4, 0xF6, 0xF8));

        LinearLayout header = new LinearLayout(this);
        header.setOrientation(LinearLayout.HORIZONTAL);
        header.setGravity(Gravity.CENTER_VERTICAL);
        ImageView logo = new ImageView(this);
        logo.setImageResource(R.drawable.logo);
        header.addView(logo, new LinearLayout.LayoutParams(dp(40), dp(40)));
        TextView name = text(20, true, BLUE);
        name.setText(R.string.app_name);
        name.setPadding(dp(10), 0, 0, 0);
        header.addView(name);
        root.addView(header);

        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(dp(16), dp(14), dp(16), dp(14));
        card.setBackground(rounded(Color.WHITE, 0, 14));
        status = text(17, true, INK);
        status.setText(R.string.status_idle);
        card.addView(status);
        detail = text(14, false, MUTED);
        detail.setText(R.string.how_to);
        detail.setPadding(0, dp(4), 0, 0);
        card.addView(detail);
        safety = text(18, true, BLUE);
        safety.setPadding(0, dp(10), 0, 0);
        safety.setVisibility(View.GONE);
        card.addView(safety);
        LinearLayout.LayoutParams cardParams = full();
        cardParams.topMargin = dp(16);
        root.addView(card, cardParams);

        connect = button(R.string.paste_connect, true, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                pasteAndConnect();
            }
        });
        copy = button(R.string.copy_reply, false, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                copyReply();
            }
        });
        disconnect = button(R.string.disconnect, false, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                Mobile.stop();
            }
        });
        LinearLayout.LayoutParams first = full();
        first.topMargin = dp(16);
        root.addView(connect, first);
        root.addView(copy, full());
        root.addView(disconnect, full());

        allTraffic = new Switch(this);
        allTraffic.setText(R.string.all_traffic);
        allTraffic.setTextSize(14);
        allTraffic.setTextColor(INK);
        allTraffic.setChecked(true);
        LinearLayout.LayoutParams sw = full();
        sw.topMargin = dp(14);
        root.addView(allTraffic, sw);

        Button details = new Button(this, null, android.R.attr.borderlessButtonStyle);
        details.setText(R.string.details);
        details.setAllCaps(false);
        details.setTextSize(13);
        details.setTextColor(MUTED);
        details.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                logScroll.setVisibility(logScroll.getVisibility() == View.VISIBLE ? View.GONE : View.VISIBLE);
            }
        });
        root.addView(details);

        log = text(11, false, INK);
        log.setTypeface(Typeface.MONOSPACE);
        log.setTextIsSelectable(true);
        logScroll = new ScrollView(this);
        logScroll.addView(log);
        logScroll.setVisibility(View.GONE);
        root.addView(logScroll, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));

        TextView version = text(11, false, MUTED);
        version.setText(getString(R.string.experimental) + "  ·  " + Mobile.version());
        root.addView(version);

        setContentView(root);
        idle();
        if (TunnelService.running) { // the session ran on while the screen was away
            sink = new UiListener();
            busy();
            for (String s : TunnelService.lines()) {
                onLine(s);
            }
            reply = TunnelService.reply;
            enable(copy, !reply.isEmpty());
        }
    }

    @Override
    protected void onDestroy() {
        sink = null; // the session keeps running in TunnelService
        super.onDestroy();
    }

    private TextView text(int sp, boolean bold, int color) {
        TextView t = new TextView(this);
        t.setTextSize(sp);
        t.setTextColor(color);
        if (bold) {
            t.setTypeface(Typeface.DEFAULT_BOLD);
        }
        return t;
    }

    private GradientDrawable rounded(int fill, int stroke, int radiusDp) {
        GradientDrawable g = new GradientDrawable();
        g.setColor(fill);
        g.setCornerRadius(dp(radiusDp));
        if (stroke != 0) {
            g.setStroke(dp(1), stroke);
        }
        return g;
    }

    private Button button(int text, boolean primary, View.OnClickListener l) {
        Button b = new Button(this);
        b.setText(text);
        b.setTextSize(15);
        b.setAllCaps(false);
        b.setMinHeight(dp(48));
        b.setTextColor(primary ? Color.WHITE : BLUE);
        b.setBackground(rounded(primary ? BLUE : Color.WHITE, primary ? 0 : Color.rgb(0xC8, 0xD2, 0xDA), 12));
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

    private static void enable(View v, boolean on) {
        v.setEnabled(on);
        v.setAlpha(on ? 1f : 0.45f);
    }

    private void idle() {
        enable(connect, true);
        enable(copy, false);
        enable(disconnect, false);
        allTraffic.setEnabled(true);
    }

    private void busy() {
        enable(connect, false);
        enable(disconnect, true);
        allTraffic.setEnabled(false);
    }

    /** Takes the invite from the clipboard (copied from the messenger) and connects. */
    private void pasteAndConnect() {
        if (TunnelService.running) {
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
        if (Build.VERSION.SDK_INT >= 33) {
            requestPermissions(new String[] {"android.permission.POST_NOTIFICATIONS"}, 2); // the "connected" notification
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
        viaRelay = false;
        reply = "";
        log.setText("");
        safety.setVisibility(View.GONE);
        status.setText(R.string.status_connecting);
        detail.setText("");
        busy();
        enable(copy, false);
        sink = new UiListener();
        Intent i = new Intent(this, TunnelService.class);
        i.putExtra(TunnelService.EXTRA_INVITE, invite);
        i.putExtra(TunnelService.EXTRA_ALL, allTraffic.isChecked());
        if (Build.VERSION.SDK_INT >= 26) {
            startForegroundService(i);
        } else {
            startService(i);
        }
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
                    enable(copy, true);
                    copyReply(); // copied at once; the button copies it again
                }
            });
        }

        @Override
        public void done(final long rc, final String text) {
            runOnUiThread(new Runnable() {
                @Override
                public void run() {
                    status.setText(R.string.status_idle);
                    detail.setText(rc == 0 ? getString(R.string.ended) : text);
                    log.append(rc == 0 ? "✔ " + getString(R.string.ended) + "\n" : "✖ " + text + " (exit code " + rc + ")\n");
                    safety.setVisibility(View.GONE);
                    idle();
                }
            });
        }
    }
}
