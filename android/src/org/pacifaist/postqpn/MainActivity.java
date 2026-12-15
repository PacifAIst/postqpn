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
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.provider.Settings;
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

import java.util.Calendar;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import org.pacifaist.postqpn.mobile.Listener;
import org.pacifaist.postqpn.mobile.Mobile;

/**
 * The app's one screen, kept simple for anyone: paste the invite, copy the
 * reply code back, compare the safety number, disconnect. With "Remember
 * this server" (and a server started with --remember) the next connection
 * is one tap: Connect to SERVER, no codes. Below: speed, data used today
 * and this month, a graph of both, and the details. The session runs in
 * TunnelService, in the background; reopening the screen shows it again.
 * No lambdas: the build compiles against android.jar.
 */
public final class MainActivity extends Activity {
    private static final int REQ_VPN = 1;
    private static final Pattern SAFETY = Pattern.compile("Safety number: (\\d{3} \\d{3})");
    private static final int BLUE = Color.rgb(0x0B, 0x3D, 0x5C);
    private static final int INK = Color.rgb(0x22, 0x2B, 0x33);
    private static final int MUTED = Color.rgb(0x5B, 0x66, 0x70);
    private static final int GREEN = Color.rgb(0x1F, 0x9D, 0x55);
    private static final int SCAN_GREEN = Color.rgb(0x17, 0x80, 0x4A); // the security line, readable on the light page
    private static final int REQ_SCAN = 3;
    static final String DONATE_URL = "https://whydonate.com/en/fundraising/support-100-free-open-source-github-repositories/";

    /** Where the running session's output goes (TunnelService forwards to it). */
    static volatile Listener sink;

    private final Handler ticker = new Handler(Looper.getMainLooper());
    private final Runnable tick = new Runnable() {
        @Override
        public void run() {
            refreshStats();
            ticker.postDelayed(this, 1000);
        }
    };

    private TextView status;
    private TextView detail;
    private TextView safety;
    private TextView log;
    private TextView details;
    private LinearLayout detailsBox;
    private Button connectSaved;
    private Button connect;
    private Button scan;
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
    private String reply = "";
    private String pending = "";
    private boolean pendingConnect;
    private boolean viaRelay;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        Mobile.setStateDir(getFilesDir().getAbsolutePath());
        if (state != null) { // Android closed this screen while it asked for the VPN permission
            pending = state.getString("pending", "");
            pendingConnect = state.getBoolean("pendingConnect", false);
        }
        int pad = dp(16);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setPadding(pad, pad, pad, pad);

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
        root.addView(connectSaved, first);
        // Two ways to get the invite: paste it (copied from the messenger),
        // or photograph its QR code on the server's screen.
        scan = button(R.string.scan_qr, false, new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                scanQr();
            }
        });
        scan.setPadding(dp(16), 0, dp(16), 0);
        LinearLayout getInvite = new LinearLayout(this);
        getInvite.setOrientation(LinearLayout.HORIZONTAL);
        getInvite.addView(connect, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        LinearLayout.LayoutParams scanParams = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        scanParams.leftMargin = dp(8);
        getInvite.addView(scan, scanParams);
        root.addView(getInvite, full());
        root.addView(copy, full());
        root.addView(disconnect, full());

        // The switches are saved: Android reads them too when it starts the
        // VPN by itself (Always-on VPN, TunnelService).
        final android.content.SharedPreferences prefs = getSharedPreferences(TunnelService.PREFS, MODE_PRIVATE);
        allTraffic = toggle(R.string.all_traffic, prefs.getBoolean("use_vpn", true));
        LinearLayout.LayoutParams sw = full();
        sw.topMargin = dp(14);
        root.addView(allTraffic, sw);
        rememberSwitch = toggle(R.string.remember, prefs.getBoolean("remember", true));
        root.addView(rememberSwitch, full());
        killSwitch = toggle(R.string.kill_switch, prefs.getBoolean("kill_switch", true));
        root.addView(killSwitch, full());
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
                step(getString(R.string.always_on_how));
                try {
                    startActivity(new Intent(Settings.ACTION_VPN_SETTINGS));
                } catch (Throwable t) {
                    failed(t);
                }
            }
        });
        root.addView(alwaysOnButton, full());
        alwaysOnState = text(12, false, MUTED);
        root.addView(alwaysOnState);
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
        root.addView(forget);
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
        root.addView(vpnSettings, full());

        // (1) speed, (2) data used, (3) the graph of both, (4) details.
        speedText = text(14, true, INK);
        LinearLayout.LayoutParams sp = full();
        sp.topMargin = dp(18);
        root.addView(speedText, sp);
        speedBars = new Charts.Bars(this);
        root.addView(speedBars, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(22)));
        usageText = text(14, true, INK);
        LinearLayout.LayoutParams up = full();
        up.topMargin = dp(14);
        root.addView(usageText, up);
        usageBar = new Charts.Bars(this);
        root.addView(usageBar, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(10)));
        graph = new Charts.Graph(this);
        LinearLayout.LayoutParams gp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(220));
        gp.topMargin = dp(14);
        root.addView(graph, gp);

        Button toggleDetails = new Button(this, null, android.R.attr.borderlessButtonStyle);
        toggleDetails.setText(R.string.details);
        toggleDetails.setAllCaps(false);
        toggleDetails.setTextSize(13);
        toggleDetails.setTextColor(MUTED);
        toggleDetails.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                detailsBox.setVisibility(detailsBox.getVisibility() == View.VISIBLE ? View.GONE : View.VISIBLE);
                refreshStats();
            }
        });
        root.addView(toggleDetails);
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
        root.addView(detailsBox, full());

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
        // Android 15 and later draw apps that target API 35+ edge to edge:
        // keep the content clear of the status and navigation bars.
        scroll.setFitsSystemWindows(true);
        scroll.addView(root);
        setContentView(scroll);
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
        refreshStats();
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission("android.permission.POST_NOTIFICATIONS") != android.content.pm.PackageManager.PERMISSION_GRANTED) {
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
        ticker.post(tick);
    }

    @Override
    protected void onPause() {
        ticker.removeCallbacks(tick);
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        sink = null; // the session keeps running in TunnelService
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
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, android.net.Uri.parse(DONATE_URL)));
        } catch (Exception e) {
            Toast.makeText(this, DONATE_URL, Toast.LENGTH_LONG).show(); // no browser installed
        }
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
    }

    private void idle() {
        enable(connectSaved, true);
        enable(connect, true);
        enable(scan, true);
        enable(copy, false);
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
        enable(scan, false);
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
            details.setText(s.isEmpty() ? getString(R.string.no_session) : s);
        }
    }

    /** Shows a step in the status card and in the log under Details. */
    private void step(String s) {
        detail.setText(s);
        log.append("· " + s + "\n");
    }

    /** Anything unexpected is shown, never swallowed. */
    private void failed(Throwable t) {
        status.setText(R.string.status_idle);
        step(getString(R.string.step_error, t.toString()));
        for (StackTraceElement e : t.getStackTrace()) {
            log.append("    at " + e + "\n");
        }
        idle();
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
        log.setText("");
        step(how);
        if (TunnelService.running) {
            step(getString(R.string.step_running));
            Toast.makeText(this, R.string.step_running, Toast.LENGTH_LONG).show();
            return;
        }
        if (!invite.contains("PQN1-") && !invite.startsWith("http")) {
            step(getString(R.string.copy_invite_first));
            Toast.makeText(this, R.string.copy_invite_first, Toast.LENGTH_LONG).show();
            return;
        }
        pending = invite;
        pendingConnect = false;
        askVpnThenStart();
    }

    private void connectRemembered() {
        try {
            log.setText("");
            if (TunnelService.running) {
                step(getString(R.string.step_running));
                return;
            }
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

    /**
     * Scan QR: the phone's camera app takes a photo of the QR code that
     * postqpn invite draws on the server's screen; onActivityResult reads
     * it. No camera permission: the camera app does the capture and writes
     * the photo through QrPhotoProvider.
     */
    private void scanQr() {
        try {
            log.setText("");
            if (TunnelService.running) {
                step(getString(R.string.step_running));
                return;
            }
            QrPhotoProvider.file(this).delete();
            android.net.Uri uri = QrPhotoProvider.uri(this);
            Intent i = new Intent(android.provider.MediaStore.ACTION_IMAGE_CAPTURE);
            i.putExtra(android.provider.MediaStore.EXTRA_OUTPUT, uri);
            i.setClipData(ClipData.newRawUri("", uri)); // carries the write grant on newer Android
            i.addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION | Intent.FLAG_GRANT_READ_URI_PERMISSION);
            step(getString(R.string.step_scan));
            startActivityForResult(i, REQ_SCAN);
        } catch (android.content.ActivityNotFoundException e) {
            step(getString(R.string.scan_no_camera));
        } catch (Throwable t) {
            failed(t);
        }
    }

    /** Reads the QR code in the photo (in the background), then joins it. */
    private void readQrPhoto() {
        step(getString(R.string.step_reading_qr));
        final java.io.File photo = QrPhotoProvider.file(this);
        new Thread(new Runnable() {
            @Override
            public void run() {
                String found;
                try {
                    found = decodeQr(photo);
                } catch (Throwable t) {
                    found = "";
                }
                photo.delete();
                final String text = found.trim();
                runOnUiThread(new Runnable() {
                    @Override
                    public void run() {
                        if (text.isEmpty()) {
                            step(getString(R.string.scan_nothing));
                            Toast.makeText(MainActivity.this, R.string.scan_nothing, Toast.LENGTH_LONG).show();
                            return;
                        }
                        try {
                            useInvite(text, getString(R.string.step_scanned, text.length()));
                        } catch (Throwable t) {
                            failed(t);
                        }
                    }
                });
            }
        }, "postqpn-qr").start();
    }

    /**
     * Decodes the photo at about 2000 and then 1000 pixels on its long side
     * (a dense code needs pixels; a full-size photo needs too much memory),
     * as luminance bytes for the core's QR reader (Mobile.decodeQR).
     */
    static String decodeQr(java.io.File photo) {
        android.graphics.BitmapFactory.Options bounds = new android.graphics.BitmapFactory.Options();
        bounds.inJustDecodeBounds = true;
        android.graphics.BitmapFactory.decodeFile(photo.getPath(), bounds);
        int longest = Math.max(bounds.outWidth, bounds.outHeight);
        if (longest <= 0) {
            return "";
        }
        int sample = 1;
        while (longest / sample > 2048) {
            sample *= 2;
        }
        for (int s : new int[] {sample, sample * 2}) {
            android.graphics.BitmapFactory.Options o = new android.graphics.BitmapFactory.Options();
            o.inSampleSize = s;
            android.graphics.Bitmap b = android.graphics.BitmapFactory.decodeFile(photo.getPath(), o);
            if (b == null) {
                continue;
            }
            int w = b.getWidth();
            int h = b.getHeight();
            int[] px = new int[w * h];
            b.getPixels(px, 0, w, 0, 0, w, h);
            b.recycle();
            byte[] lum = new byte[w * h];
            for (int i = 0; i < px.length; i++) {
                int c = px[i];
                lum[i] = (byte) ((((c >> 16) & 0xFF) * 299 + ((c >> 8) & 0xFF) * 587 + (c & 0xFF) * 114) / 1000);
            }
            String text = Mobile.decodeQR(w, h, lum);
            if (text != null && !text.isEmpty()) {
                return text;
            }
        }
        return "";
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == REQ_SCAN) {
            if (result == RESULT_OK) {
                readQrPhoto();
            } else {
                step(getString(R.string.scan_cancelled));
            }
            return;
        }
        if (request == REQ_VPN) {
            try {
                if (result == RESULT_OK && (pendingConnect || !pending.isEmpty())) {
                    begin();
                } else if (result == RESULT_OK) {
                    step(getString(R.string.step_again)); // the invite was lost while Android asked
                } else if (SystemClock.elapsedRealtime() - askedAt < 1500) {
                    // Refused before anyone could tap: Android closes its VPN
                    // dialog at once when another app is the Always-on VPN.
                    status.setText(R.string.status_idle);
                    step(getString(R.string.vpn_blocked));
                    vpnSettings.setVisibility(View.VISIBLE);
                } else {
                    status.setText(R.string.status_idle);
                    step(getString(R.string.vpn_refused));
                }
            } catch (Throwable t) {
                failed(t);
            }
        }
    }

    private void begin() {
        viaRelay = false;
        reply = "";
        log.setText("");
        safety.setVisibility(View.GONE);
        status.setText(R.string.status_connecting);
        step(getString(R.string.step_starting));
        busy();
        enable(copy, false);
        sink = new UiListener();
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
        } else if (s.contains("no codes needed")) {
            detail.setText(R.string.status_known);
        } else if (s.contains("goes through your relay")) {
            viaRelay = true;
        } else if (s.contains("Tunnel up")) {
            status.setText(viaRelay ? R.string.status_connected_relay : R.string.status_connected);
            detail.setText(R.string.status_private);
        } else if (s.contains("All internet traffic of this device goes through")) {
            detail.setText(R.string.status_all_traffic);
        } else if (s.contains("does not offer to be an exit node")) {
            detail.setText(R.string.status_no_exit);
        } else if (s.contains("This server is remembered")) {
            Toast.makeText(this, R.string.remembered, Toast.LENGTH_LONG).show();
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
                    refreshStats();
                }
            });
        }
    }
}
