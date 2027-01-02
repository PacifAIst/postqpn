// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.res.Configuration;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.VpnService;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.provider.Settings;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.inputmethod.EditorInfo;
import android.widget.Button;
import android.widget.EditText;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.Switch;
import android.widget.TextView;
import android.widget.Toast;

import java.util.Calendar;

import org.pacifaist.postqpn.mobile.Mobile;

/**
 * The app's one screen, kept simple for anyone: paste the invite, copy the
 * reply code back, compare the safety number, disconnect. With "Remember
 * this server" (and a server started with --remember) the next connection
 * is one tap: Connect to SERVER, no codes. Below: speed, data used today
 * and this month, a graph of both, and the details. The session runs in
 * TunnelService, in the background; this screen draws the Board's state, so
 * reopening it shows the session again.
 *
 * On a TV (Android TV, Google TV, Fire TV) the same screen has two columns,
 * a clear focus frame for the remote, and pairing from a phone (PairServer)
 * instead of the clipboard.
 * No lambdas: the build compiles against android.jar.
 */
public final class MainActivity extends Activity {
    private static final int REQ_VPN = 1;
    private static final int BLUE = Color.rgb(0x0B, 0x3D, 0x5C);
    private static final int INK = Color.rgb(0x22, 0x2B, 0x33);
    private static final int MUTED = Color.rgb(0x5B, 0x66, 0x70);
    private static final int GREEN = Color.rgb(0x1F, 0x9D, 0x55);
    private static final int SCAN_GREEN = Color.rgb(0x17, 0x80, 0x4A); // the security line, readable on the light page
    static final String DONATE_URL = "https://whydonate.com/en/fundraising/support-100-free-open-source-github-repositories/";

    private final Handler ticker = new Handler(Looper.getMainLooper());
    private final Runnable tick = new Runnable() {
        @Override
        public void run() {
            refreshStats();
            ticker.postDelayed(this, 1000);
        }
    };

    private final Runnable draw = new Runnable() {
        @Override
        public void run() {
            draw();
        }
    };
    /** Many changes, one drawing: each replaces the one that is still waiting. */
    private final Board.Watcher watcher = new Board.Watcher() {
        @Override
        public void changed() {
            ticker.removeCallbacks(draw);
            ticker.post(draw);
        }
    };

    private boolean resumed;
    private Boolean drawnBusy;    // what the buttons show now; null: nothing yet
    private int drawnLog = -1;    // the version of the log on the screen
    private TextView status;
    private TextView detail;
    private TextView safety;
    private TextView log;
    private TextView details;
    private LinearLayout detailsBox;
    private Button connectSaved;
    private Button connect;
    private Button copy;
    private Button disconnect;
    private Button forget;
    private Button vpnSettings;
    private long askedAt; // when Android was asked for the VPN permission
    private Switch allTraffic;
    private Switch rememberSwitch;
    private Switch killSwitch;
    private Button alwaysOnButton;
    private TextView alwaysOnState;
    private TextView speedText;
    private Charts.Bars speedBars;
    private TextView usageText;
    private Charts.Bars usageBar;
    private Charts.Graph graph;
    private boolean tv;
    private Button pairTv;
    private Button typeTv;
    private TextView pairText;
    private TextView replyText;
    private PairServer pairing;
    private String pending = "";
    private boolean pendingConnect;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        Mobile.setStateDir(getFilesDir().getAbsolutePath());
        if (state != null) { // Android closed this screen while it asked for the VPN permission
            pending = state.getString("pending", "");
            pendingConnect = state.getBoolean("pendingConnect", false);
        }
        tv = (getResources().getConfiguration().uiMode & Configuration.UI_MODE_TYPE_MASK) == Configuration.UI_MODE_TYPE_TELEVISION
                || getPackageManager().hasSystemFeature("android.software.leanback");
        int pad = dp(16);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setPadding(pad, pad, pad, pad);
        if (tv) {
            root.setPadding(dp(48), dp(24), dp(48), dp(24)); // TVs may cut off the edges
        }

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
        header.addView(new View(this), new LinearLayout.LayoutParams(0, 1, 1f)); // pushes Donate to the right
        header.addView(donateButton(), new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, dp(32)));
        root.addView(header);

        // A phone: one column (both are the screen itself). A TV: two.
        LinearLayout left = root;
        LinearLayout right = root;
        if (tv) {
            LinearLayout columns = new LinearLayout(this);
            columns.setOrientation(LinearLayout.HORIZONTAL);
            columns.setBaselineAligned(false);
            left = new LinearLayout(this);
            left.setOrientation(LinearLayout.VERTICAL);
            right = new LinearLayout(this);
            right.setOrientation(LinearLayout.VERTICAL);
            columns.addView(left, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            LinearLayout.LayoutParams rp = new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
            rp.leftMargin = dp(28);
            columns.addView(right, rp);
            root.addView(columns, full());
        }

        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(dp(16), dp(14), dp(16), dp(14));
        card.setBackground(rounded(Color.WHITE, 0, 14));
        status = text(17, true, INK);
        status.setText(R.string.status_idle);
        card.addView(status);
        detail = text(14, false, MUTED);
        detail.setText(tv ? R.string.how_to_tv : R.string.how_to);
        detail.setPadding(0, dp(4), 0, 0);
        card.addView(detail);
        safety = text(18, true, BLUE);
        safety.setPadding(0, dp(10), 0, 0);
        safety.setVisibility(View.GONE);
        card.addView(safety);
        pairText = text(17, true, INK);
        pairText.setPadding(0, dp(10), 0, 0);
        pairText.setVisibility(View.GONE);
        card.addView(pairText);
        replyText = text(11, false, INK);
        replyText.setTypeface(Typeface.MONOSPACE);
        replyText.setPadding(0, dp(10), 0, 0);
        replyText.setVisibility(View.GONE);
        card.addView(replyText);
        LinearLayout.LayoutParams cardParams = full();
        cardParams.topMargin = dp(16);
        left.addView(card, cardParams);

        connectSaved = button("", true, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                connectRemembered();
            }
        });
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
                TunnelService.userStop(); // also ends a pending automatic reconnect
            }
        });
        LinearLayout.LayoutParams first = full();
        first.topMargin = dp(16);
        left.addView(connectSaved, first);
        pairTv = button(R.string.pair_phone, true, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                startPairing();
            }
        });
        typeTv = button(R.string.type_invite, false, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                typeInvite();
            }
        });
        if (tv) {
            left.addView(pairTv, full());
            left.addView(typeTv, full());
            connect.setVisibility(View.GONE); // a TV's clipboard has nothing to paste
            copy.setVisibility(View.GONE);
        }
        left.addView(connect, full());
        left.addView(copy, full());
        left.addView(disconnect, full());

        // The switches are saved: Android reads them too when it starts the
        // VPN by itself (Always-on VPN, TunnelService).
        final android.content.SharedPreferences prefs = getSharedPreferences(TunnelService.PREFS, MODE_PRIVATE);
        allTraffic = toggle(R.string.all_traffic, prefs.getBoolean("use_vpn", true));
        LinearLayout.LayoutParams sw = full();
        sw.topMargin = dp(14);
        right.addView(allTraffic, sw);
        rememberSwitch = toggle(R.string.remember, prefs.getBoolean("remember", true));
        right.addView(rememberSwitch, full());
        killSwitch = toggle(R.string.kill_switch, prefs.getBoolean("kill_switch", true));
        right.addView(killSwitch, full());
        android.widget.CompoundButton.OnCheckedChangeListener save = new android.widget.CompoundButton.OnCheckedChangeListener() {
            @Override
            public void onCheckedChanged(android.widget.CompoundButton b, boolean on) {
                prefs.edit()
                        .putBoolean("use_vpn", allTraffic.isChecked())
                        .putBoolean("remember", rememberSwitch.isChecked())
                        .putBoolean("kill_switch", killSwitch.isChecked())
                        .apply();
            }
        };
        allTraffic.setOnCheckedChangeListener(save);
        rememberSwitch.setOnCheckedChangeListener(save);
        killSwitch.setOnCheckedChangeListener(save);
        alwaysOnButton = button(R.string.always_on, false, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                step(getString(forTv(R.string.always_on_how)));
                try {
                    startActivity(new Intent(Settings.ACTION_VPN_SETTINGS));
                } catch (Throwable t) {
                    if (tv) {
                        step(getString(R.string.no_vpn_settings));
                    } else {
                        failed(t);
                    }
                }
            }
        });
        right.addView(alwaysOnButton, full());
        alwaysOnState = text(12, false, MUTED);
        right.addView(alwaysOnState);
        forget = new Button(this, null, android.R.attr.borderlessButtonStyle);
        forget.setAllCaps(false);
        forget.setTextSize(13);
        forget.setTextColor(MUTED);
        forget.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                Mobile.forget();
                Toast.makeText(MainActivity.this, R.string.forgotten, Toast.LENGTH_LONG).show();
                refreshRemembered();
            }
        });
        right.addView(forget);
        vpnSettings = button(R.string.open_vpn_settings, false, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                try {
                    startActivity(new Intent(Settings.ACTION_VPN_SETTINGS));
                } catch (Throwable t) {
                    failed(t);
                }
            }
        });
        vpnSettings.setVisibility(View.GONE);
        right.addView(vpnSettings, full());

        // (1) speed, (2) data used, (3) the graph of both, (4) details.
        speedText = text(14, true, INK);
        LinearLayout.LayoutParams sp = full();
        sp.topMargin = dp(18);
        right.addView(speedText, sp);
        speedBars = new Charts.Bars(this);
        right.addView(speedBars, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(22)));
        usageText = text(14, true, INK);
        LinearLayout.LayoutParams up = full();
        up.topMargin = dp(14);
        right.addView(usageText, up);
        usageBar = new Charts.Bars(this);
        right.addView(usageBar, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(10)));
        graph = new Charts.Graph(this);
        LinearLayout.LayoutParams gp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(tv ? 140 : 220));
        gp.topMargin = dp(14);
        right.addView(graph, gp);

        Button toggleDetails = new Button(this, null, android.R.attr.borderlessButtonStyle);
        toggleDetails.setText(R.string.details);
        toggleDetails.setAllCaps(false);
        toggleDetails.setTextSize(13);
        toggleDetails.setTextColor(MUTED);
        toggleDetails.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                detailsBox.setVisibility(detailsBox.getVisibility() == View.VISIBLE ? View.GONE : View.VISIBLE);
                draw();
                refreshStats();
            }
        });
        right.addView(toggleDetails);
        detailsBox = new LinearLayout(this);
        detailsBox.setOrientation(LinearLayout.VERTICAL);
        detailsBox.setVisibility(View.GONE);
        details = text(12, false, INK);
        details.setTypeface(Typeface.MONOSPACE);
        details.setTextIsSelectable(true);
        detailsBox.addView(details);
        log = text(11, false, INK);
        log.setTypeface(Typeface.MONOSPACE);
        log.setTextIsSelectable(true);
        log.setPadding(0, dp(8), 0, 0);
        detailsBox.addView(log);
        right.addView(detailsBox, full());

        TextView scans = text(11, false, SCAN_GREEN);
        scans.setText(R.string.security_scans);
        LinearLayout.LayoutParams scansParams = full();
        scansParams.topMargin = dp(14);
        root.addView(scans, scansParams);
        TextView version = text(11, false, MUTED);
        version.setText(Mobile.version());
        root.addView(version);

        ScrollView scroll = new ScrollView(this);
        scroll.setBackgroundColor(Color.rgb(0xF4, 0xF6, 0xF8));
        if (tv) {
            focusFrames(root);
        }
        // Android 15 and later draw apps that target API 35+ edge to edge:
        // keep the content clear of the status and navigation bars.
        scroll.setFitsSystemWindows(true);
        scroll.addView(root);
        setContentView(scroll);
        Board.watch(watcher);
        draw(); // also a session that ran on while the screen was away
        refreshStats();
        if (!tv && Build.VERSION.SDK_INT >= 33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS") != android.content.pm.PackageManager.PERMISSION_GRANTED) {
            // Asked here, once, and not together with the VPN permission: two
            // system dialogs at the same moment confuse Android 13 and later.
            requestPermissions(new String[] {"android.permission.POST_NOTIFICATIONS"}, 2);
        }
        handleShare(getIntent());
    }

    @Override
    protected void onSaveInstanceState(Bundle out) {
        super.onSaveInstanceState(out);
        out.putString("pending", pending);
        out.putBoolean("pendingConnect", pendingConnect);
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        handleShare(intent);
    }

    /** An invite shared from the messenger (Share > PostQPN): no clipboard needed. */
    private void handleShare(Intent intent) {
        if (intent == null || !Intent.ACTION_SEND.equals(intent.getAction())) {
            return;
        }
        String text = intent.getStringExtra(Intent.EXTRA_TEXT);
        intent.setAction(Intent.ACTION_MAIN); // handled once, not again after a rotation
        try {
            useInvite(text == null ? "" : text.trim(), getString(R.string.step_shared));
        } catch (Throwable t) {
            failed(t);
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        resumed = true;
        ticker.removeCallbacks(tick);
        ticker.post(tick);
        drawnBusy = null; // Android's always-on setting may have changed
        draw();
        TunnelService.setVisible(true);
    }

    @Override
    protected void onPause() {
        resumed = false;
        TunnelService.setVisible(false);
        ticker.removeCallbacks(tick);
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        Board.unwatch(watcher); // the session keeps running in TunnelService
        if (pairing != null) {
            pairing.stop();
        }
        ticker.removeCallbacksAndMessages(null);
        super.onDestroy();
    }

    /** The small green Donate button (top right). */
    private Button donateButton() {
        Button donate = new Button(this);
        donate.setText(R.string.donate);
        donate.setAllCaps(false);
        donate.setTextSize(13);
        donate.setTextColor(Color.WHITE);
        donate.setMinHeight(0);
        donate.setMinimumHeight(0);
        donate.setMinWidth(0);
        donate.setMinimumWidth(0);
        donate.setPadding(dp(14), 0, dp(14), 0);
        donate.setBackground(rounded(GREEN, 0, 16));
        donate.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                openDonate();
            }
        });
        return donate;
    }

    /** The donation page, in the browser. */
    private void openDonate() {
        if (tv) { // most TVs have no browser: the address, to open elsewhere
            new AlertDialog.Builder(this).setTitle(R.string.donate)
                    .setMessage(getString(R.string.donate_tv, DONATE_URL))
                    .setPositiveButton(android.R.string.ok, null).show();
            return;
        }
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, android.net.Uri.parse(DONATE_URL)));
        } catch (Exception e) {
            Toast.makeText(this, DONATE_URL, Toast.LENGTH_LONG).show(); // no browser installed
        }
    }

    /** The wording for a TV, where the phone's would not make sense. */
    private int forTv(int id) {
        if (!tv) {
            return id;
        }
        if (id == R.string.how_to) {
            return R.string.how_to_tv;
        } else if (id == R.string.waiting_detail) {
            return R.string.waiting_detail_tv;
        } else if (id == R.string.step_reply) {
            return R.string.step_reply_tv;
        } else if (id == R.string.copy_invite_first) {
            return R.string.copy_invite_first_tv;
        } else if (id == R.string.vpn_blocked) {
            return R.string.vpn_blocked_tv;
        } else if (id == R.string.vpn_refused) {
            return R.string.vpn_refused_tv;
        } else if (id == R.string.step_again) {
            return R.string.step_again_tv;
        }
        return id;
    }

    /** A frame around what the remote is on: the buttons' own backgrounds hide Android's. */
    private void focusFrames(View v) {
        if (v instanceof Button) { // switches too
            v.setOnFocusChangeListener(new View.OnFocusChangeListener() {
                @Override
                public void onFocusChange(View b, boolean on) {
                    b.setForeground(on ? rounded(Color.TRANSPARENT, Color.rgb(0xF2, 0x8C, 0x00), 12) : null);
                    b.setScaleX(on ? 1.03f : 1f);
                    b.setScaleY(on ? 1.03f : 1f);
                }
            });
        } else if (v instanceof ViewGroup) {
            ViewGroup g = (ViewGroup) v;
            g.setClipChildren(false);
            g.setClipToPadding(false);
            for (int i = 0; i < g.getChildCount(); i++) {
                focusFrames(g.getChildAt(i));
            }
        }
    }

    /** The remote always has somewhere to be: on the button that matters now. */
    private void keepFocus(boolean busy) {
        View f = getCurrentFocus();
        if (f != null && f.isEnabled() && f.isShown()) {
            return;
        }
        if (busy) {
            disconnect.requestFocus();
        } else if (connectSaved.getVisibility() == View.VISIBLE) {
            connectSaved.requestFocus();
        } else {
            pairTv.requestFocus();
        }
    }

    /** Shows the address and code with which a phone sends the invite (TV). */
    private void startPairing() {
        if (pairing != null) {
            pairing.stop();
        }
        try {
            pairing = PairServer.start(new PairServer.Host() {
                @Override
                public void invite(final String invite) {
                    ticker.post(new Runnable() {
                        @Override
                        public void run() {
                            try {
                                useInvite(invite, getString(R.string.step_from_phone));
                            } catch (Throwable t) {
                                failed(t);
                            }
                        }
                    });
                }

                @Override
                public String[] state() {
                    Board.View v = Board.view();
                    return new String[] {getString(v.status),
                            v.detail == R.string.how_to ? "" : v.detail != 0 ? getString(forTv(v.detail)) : v.detailText,
                            v.busy ? v.reply : "", v.safety};
                }

                @Override
                public void closed(final PairServer s) {
                    ticker.post(new Runnable() {
                        @Override
                        public void run() {
                            if (pairing == s) {
                                pairing = null;
                                pairText.setVisibility(View.GONE);
                                pairText.setKeepScreenOn(false);
                            }
                        }
                    });
                }
            });
            pairText.setText(pairing == null ? getString(R.string.pair_no_network)
                    : getString(R.string.pair_how, pairing.url, pairing.pin));
            pairText.setVisibility(View.VISIBLE);
            pairText.setKeepScreenOn(pairing != null);
        } catch (Throwable t) {
            failed(t);
        }
    }

    /** The invite by keyboard: a remote app on a phone can paste into it. */
    private void typeInvite() {
        final EditText e = new EditText(this);
        e.setSingleLine();
        e.setHint("PQN1-…");
        e.setImeOptions(EditorInfo.IME_ACTION_DONE);
        final AlertDialog d = new AlertDialog.Builder(this).setTitle(R.string.type_invite).setView(e)
                .setPositiveButton(android.R.string.ok, new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface dialog, int which) {
                        try {
                            String invite = e.getText().toString().trim();
                            useInvite(invite, getString(R.string.step_typed, invite.length()));
                        } catch (Throwable t) {
                            failed(t);
                        }
                    }
                })
                .setNegativeButton(android.R.string.cancel, null).create();
        e.setOnEditorActionListener(new TextView.OnEditorActionListener() {
            @Override
            public boolean onEditorAction(TextView v, int action, KeyEvent event) {
                if (action == EditorInfo.IME_ACTION_DONE) {
                    d.getButton(DialogInterface.BUTTON_POSITIVE).requestFocus();
                }
                return false;
            }
        });
        d.show();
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

    private Switch toggle(int label, boolean on) {
        Switch s = new Switch(this);
        s.setText(label);
        s.setTextSize(14);
        s.setTextColor(INK);
        s.setChecked(on);
        return s;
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
        Button b = button("", primary, l);
        b.setText(text);
        return b;
    }

    private Button button(String text, boolean primary, View.OnClickListener l) {
        Button b = new Button(this);
        b.setText(text);
        b.setTextSize(15);
        b.setAllCaps(false);
        b.setMinHeight(dp(48));
        style(b, primary);
        b.setOnClickListener(l);
        return b;
    }

    private void style(Button b, boolean primary) {
        b.setTextColor(primary ? Color.WHITE : BLUE);
        b.setBackground(rounded(primary ? BLUE : Color.WHITE, primary ? 0 : Color.rgb(0xC8, 0xD2, 0xDA), 12));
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

    /** Shows "Connect to SERVER" and "Forget" when a server is remembered. */
    private void refreshRemembered() {
        String server = Mobile.rememberedServer();
        boolean has = !server.isEmpty();
        connectSaved.setVisibility(has ? View.VISIBLE : View.GONE);
        connectSaved.setText(getString(R.string.connect_saved, server));
        forget.setVisibility(has && !TunnelService.running ? View.VISIBLE : View.GONE);
        forget.setText(getString(R.string.forget, server));
        style(connect, !has); // the remembered server is the main button then
        style(pairTv, !has);
    }

    /** Puts the Board's state on the screen. */
    private void draw() {
        Board.View v = Board.view();
        setText(status, getString(v.status));
        setText(detail, v.detail != 0 ? getString(forTv(v.detail)) : v.detailText);
        safety.setVisibility(v.safety.isEmpty() ? View.GONE : View.VISIBLE);
        if (!v.safety.isEmpty()) {
            setText(safety, getString(R.string.safety, v.safety));
        }
        if (drawnBusy == null || drawnBusy.booleanValue() != v.busy) {
            drawnBusy = v.busy;
            if (v.busy) {
                busy();
            } else {
                idle();
            }
        }
        enable(copy, v.busy && !v.reply.isEmpty());
        if (tv) {
            boolean show = v.busy && !v.reply.isEmpty() && v.status == R.string.status_reply;
            replyText.setVisibility(show ? View.VISIBLE : View.GONE);
            setText(replyText, show ? v.reply : "");
            if (v.status == R.string.status_connected || v.status == R.string.status_connected_relay) {
                pairText.setVisibility(View.GONE);
            }
            keepFocus(v.busy);
        }
        if (detailsBox.getVisibility() == View.VISIBLE && drawnLog != v.logVersion) {
            drawnLog = v.logVersion;
            log.setText(Board.logText());
        }
        if (resumed) {
            if (Board.takeReply() && !tv) {
                copyReply(); // copied at once; the button copies it again
            }
            if (Board.takeRemembered()) {
                Toast.makeText(this, R.string.remembered, Toast.LENGTH_LONG).show();
            }
        }
    }

    /** Sets a text only when it changed: setting it lays out the screen again. */
    private static void setText(TextView v, String s) {
        if (!s.contentEquals(v.getText())) {
            v.setText(s);
        }
    }

    private void idle() {
        enable(connectSaved, true);
        enable(connect, true);
        enable(pairTv, true);
        enable(typeTv, true);
        enable(disconnect, false);
        allTraffic.setEnabled(true);
        rememberSwitch.setEnabled(true);
        killSwitch.setEnabled(true);
        refreshRemembered();
        refreshAlwaysOn();
    }

    /** What Android last reported about Always-on VPN for this app. */
    private void refreshAlwaysOn() {
        String s = TunnelService.alwaysOn;
        if ("lockdown".equals(s)) {
            alwaysOnState.setText(R.string.always_on_lockdown);
        } else if ("on".equals(s)) {
            alwaysOnState.setText(R.string.always_on_on);
        } else if ("off".equals(s)) {
            alwaysOnState.setText(R.string.always_on_off);
        } else {
            alwaysOnState.setText(R.string.always_on_unknown);
        }
    }

    private void busy() {
        enable(connectSaved, false);
        enable(connect, false);
        enable(pairTv, false);
        enable(typeTv, false);
        enable(disconnect, true);
        allTraffic.setEnabled(false);
        rememberSwitch.setEnabled(false);
        killSwitch.setEnabled(false);
        forget.setVisibility(View.GONE);
        refreshAlwaysOn();
    }

    /** Speed, usage, graph and details, once a second while the screen is shown. */
    private void refreshStats() {
        long[][] h = Stats.history();
        long max = 1;
        for (long[] s : h) {
            for (long v : s) {
                max = Math.max(max, v);
            }
        }
        long d = TunnelService.running ? Stats.rateDown : 0;
        long u = TunnelService.running ? Stats.rateUp : 0;
        speedText.setText(getString(R.string.speed, Stats.speed(d), Stats.speed(u)));
        speedBars.set(new float[] {(float) d / max, (float) u / max}, new int[] {Charts.DOWN, Charts.UP});
        long today = Usage.today(this);
        long month = Usage.thisMonth(this);
        usageText.setText(getString(R.string.usage, Stats.gb(today), Stats.gb(month)));
        usageBar.set(new float[] {month > 0 ? (float) today / month : 0f}, new int[] {Charts.UP});
        graph.set(h, Usage.days(this), Calendar.getInstance().get(Calendar.DAY_OF_MONTH));
        if (detailsBox.getVisibility() == View.VISIBLE) {
            String s = Mobile.details();
            setText(details, s.isEmpty() ? getString(R.string.no_session) : s);
        }
    }

    /** Shows a step in the status card and in the log under Details. */
    private void step(String s) {
        Board.step(s);
    }

    /** Anything unexpected is shown, never swallowed. */
    private void failed(Throwable t) {
        if (!TunnelService.running) {
            Board.idle();
        }
        step(getString(R.string.step_error, t.toString()));
        for (StackTraceElement e : t.getStackTrace()) {
            Board.note("    at " + e);
        }
    }

    /** Takes the invite from the clipboard (copied from the messenger) and connects. */
    private void pasteAndConnect() {
        try {
            String invite = "";
            ClipboardManager cm = clipboard();
            ClipData clip = cm == null ? null : cm.getPrimaryClip();
            if (clip != null && clip.getItemCount() > 0) {
                CharSequence t = clip.getItemAt(0).coerceToText(this);
                if (t != null) {
                    invite = t.toString().trim();
                }
            }
            useInvite(invite, getString(R.string.step_clipboard, invite.length()));
        } catch (Throwable t) {
            failed(t);
        }
    }

    /** Starts joining invite (from the clipboard or shared), or says why not. */
    private void useInvite(String invite, String how) {
        if (TunnelService.running) { // the status card keeps showing the running session
            Board.note("· " + getString(R.string.step_running));
            Toast.makeText(this, R.string.step_running, Toast.LENGTH_LONG).show();
            return;
        }
        Board.clearLog();
        step(how);
        if (!invite.contains("PQN1-") && !invite.startsWith("http")) {
            step(getString(forTv(R.string.copy_invite_first)));
            Toast.makeText(this, forTv(R.string.copy_invite_first), Toast.LENGTH_LONG).show();
            return;
        }
        pending = invite;
        pendingConnect = false;
        askVpnThenStart();
    }

    private void connectRemembered() {
        try {
            if (TunnelService.running) {
                return;
            }
            Board.clearLog();
            if (Mobile.rememberedServer().isEmpty()) {
                step(getString(R.string.forgotten));
                refreshRemembered();
                return;
            }
            pending = "";
            pendingConnect = true;
            askVpnThenStart();
        } catch (Throwable t) {
            failed(t);
        }
    }

    private void askVpnThenStart() {
        vpnSettings.setVisibility(View.GONE);
        Intent consent = VpnService.prepare(this);
        if (consent != null) {
            step(getString(R.string.step_vpn_permission));
            askedAt = SystemClock.elapsedRealtime();
            startActivityForResult(consent, REQ_VPN); // Android asks once
        } else {
            begin();
        }
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == REQ_VPN) {
            try {
                if (result == RESULT_OK && (pendingConnect || !pending.isEmpty())) {
                    begin();
                } else if (result == RESULT_OK) {
                    step(getString(forTv(R.string.step_again))); // the invite was lost while Android asked
                } else if (SystemClock.elapsedRealtime() - askedAt < 1500) {
                    // Refused before anyone could tap: Android closes its VPN
                    // dialog at once when another app is the Always-on VPN.
                    Board.idle();
                    step(getString(forTv(R.string.vpn_blocked)));
                    vpnSettings.setVisibility(View.VISIBLE);
                } else {
                    Board.idle();
                    step(getString(forTv(R.string.vpn_refused)));
                }
            } catch (Throwable t) {
                failed(t);
            }
        }
    }

    private void begin() {
        Board.clearLog();
        Board.begin();
        step(getString(R.string.step_starting));
        Intent i = new Intent(this, TunnelService.class);
        if (pendingConnect) {
            i.putExtra(TunnelService.EXTRA_CONNECT, true);
        } else {
            i.putExtra(TunnelService.EXTRA_INVITE, pending);
            i.putExtra(TunnelService.EXTRA_REMEMBER, rememberSwitch.isChecked());
        }
        i.putExtra(TunnelService.EXTRA_ALL, allTraffic.isChecked());
        i.putExtra(TunnelService.EXTRA_KILL, killSwitch.isChecked());
        if (Build.VERSION.SDK_INT >= 26) {
            startForegroundService(i);
        } else {
            startService(i);
        }
        pending = "";
    }

    private void copyReply() {
        ClipboardManager cm = clipboard();
        String reply = Board.view().reply;
        if (cm != null && !reply.isEmpty()) {
            cm.setPrimaryClip(ClipData.newPlainText("PostQPN reply code", reply));
            Toast.makeText(this, R.string.reply_copied, Toast.LENGTH_LONG).show();
        }
    }
}
