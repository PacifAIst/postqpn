// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.net.VpnService;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.ParcelFileDescriptor;
import android.os.SystemClock;

import java.util.HashSet;
import java.util.Set;

import org.pacifaist.postqpn.mobile.Listener;
import org.pacifaist.postqpn.mobile.Mobile;
import org.pacifaist.postqpn.mobile.VPN;

/**
 * Runs a session with the tunnel, as a foreground service with an ongoing
 * notification, so Android keeps it running when the app is in the
 * background (a plain service is stopped there). The session's state is on
 * the Board, so a reopened screen shows the running session. The tunnel's
 * byte counters are sampled for the speed and usage (Stats, Usage): every
 * second while the screen shows them, every minute otherwise.
 *
 * A session either joins an invite (EXTRA_INVITE; with EXTRA_REMEMBER the
 * pairing is stored if the server allows it) or reconnects to the
 * remembered server without codes (EXTRA_CONNECT).
 *
 * Staying connected (2026-11-29): when a session to a remembered server ends
 * without the user asking (the server's window was closed, the network was
 * gone for a minute, the phone slept for longer than the key may age), the
 * service reconnects by itself: at once, then with pauses from 2 s up to
 * 60 s, for as long as it takes, like a commercial VPN app. Only Disconnect, or Android
 * withdrawing the VPN, stops it. With the exit node a block-all interface is
 * held while reconnecting (a kill switch), so no traffic goes out around the
 * tunnel in between. Every reconnect is a new session with fresh
 * post-quantum keys; a single session still ends when its key could not be
 * refreshed for 30 minutes.
 *
 * The network (2026-12-30): Android says when the phone's network goes, comes
 * back or changes. Without one, the session waits instead of ending, and
 * nothing is tried. The moment there is one, the session continues over it,
 * or a reconnect that was pausing starts. The same check runs when the
 * screen comes on or the app is opened. No wake lock, no alarm: while the
 * phone sleeps, the app does nothing to keep it awake.
 *
 * Without the exit node the VPN carries only the tunnel's range
 * (10.77.0.0/24 by default). With the exit node (the other device offers
 * it, this phone asked for it) the VPN takes all IPv4 traffic and DNS goes
 * through the tunnel too; IPv6 is routed into the VPN and dropped there, so
 * nothing leaks around it until IPv6 inside the tunnel exists (P1). The app
 * itself is excluded from the VPN, so its own packets to the other device
 * or the relay never loop into the tunnel.
 */
public final class TunnelService extends VpnService implements VPN {
    static final String EXTRA_INVITE = "invite";
    static final String EXTRA_ALL = "all";
    static final String EXTRA_REMEMBER = "remember";
    static final String EXTRA_CONNECT = "connect";
    static final String EXTRA_KILL = "kill";
    /** The screen's switches, also read when Android starts the VPN itself (always-on). */
    static final String PREFS = "settings";
    /** What Android reports about always-on for this app (API 29+): "", "off", "on", "lockdown". */
    static volatile String alwaysOn = "";
    private static final String CHANNEL = "postqpn";
    private static final int NOTIFY_ID = 1;

    /** Exit codes after which reconnecting cannot help (see internal/ui). */
    private static final long CODE_OK = 0, CODE_USAGE = 2, CODE_INTERRUPTED = 130;
    private static final long FIRST_PAUSE_MS = 2000, MAX_PAUSE_MS = 60000;
    /** The longest pause while the user is looking at the screen. */
    private static final long MAX_PAUSE_VISIBLE_MS = 5000;
    /** Without a network nothing is tried until Android reports one; this only guards against a report that never comes. */
    private static final long NO_NETWORK_PAUSE_MS = 300000;
    /** A connection that lasted this long was a good one: reconnect without a pause. */
    private static final long GOOD_MS = 30000;
    private static final long SAMPLE_VISIBLE_MS = 1000, SAMPLE_HIDDEN_MS = 60000;

    /** The core's words for "no network" and "the network is back" (internal/session/link.go). */
    static final String LINE_NO_NETWORK = "No network. The connection waits";
    static final String LINE_NETWORK_BACK = "The network is back";

    /** A session runs, or reconnects. */
    static volatile boolean running;
    private static volatile boolean visible; // the app's screen is in front

    /** The user pressed Disconnect, or Android withdrew the VPN. */
    private static volatile boolean stopRequested;
    private static volatile TunnelService instance;

    private final Handler ticker = new Handler(Looper.getMainLooper());
    private final Runnable tick = new Runnable() {
        @Override
        public void run() {
            ticker.removeCallbacks(this); // never two of them
            if (running && !destroyed) {
                Stats.sample(TunnelService.this);
                ticker.postDelayed(this, visible ? SAMPLE_VISIBLE_MS : SAMPLE_HIDDEN_MS);
            }
        }
    };

    private boolean all;            // this session wants the exit node
    private boolean kill;           // kill switch: block traffic while reconnecting (with the exit node)
    private boolean reconnectable;  // a reconnect, or a pairing that was to be remembered
    private volatile long upSince;  // when the tunnel of the current attempt came up (0: it did not)
    private int failures;           // attempts in a row that did not lead to a good connection
    private Runnable pending;       // the scheduled reconnect
    private ParcelFileDescriptor hold; // the block-all interface while reconnecting

    private boolean destroyed;
    private ConnectivityManager.NetworkCallback networks; // null: Android does not tell us
    private final Set<Network> available = new HashSet<Network>(); // the phone's networks with internet, VPNs not included
    private BroadcastReceiver screen;
    private String notified = "";

    /** Disconnect: end the session, and any automatic reconnect. */
    static void userStop() {
        stopRequested = true;
        Board.show(R.string.status_disconnecting, 0);
        Mobile.stop();
        final TunnelService s = instance;
        if (s != null) {
            s.ticker.post(new Runnable() {
                @Override
                public void run() {
                    s.cancelPending();
                }
            });
        }
    }

    /** The app's screen came to the front, or left it (main thread). */
    static void setVisible(boolean v) {
        visible = v;
        Mobile.setHidden(!v);
        TunnelService s = instance;
        if (s == null) {
            return;
        }
        s.ticker.post(s.tick); // at once, then at the new pace
        if (v) {
            s.awake();
        }
    }

    /** The user is there: test the connection, or stop pausing (main thread). */
    private void awake() {
        if (pending != null) {
            retryNow();
        } else if (running) {
            Mobile.check();
        }
    }

    private boolean online() {
        return networks == null || !available.isEmpty();
    }

    /** A scheduled reconnect starts now (main thread). */
    private void retryNow() {
        if (pending != null && online()) {
            Runnable r = pending;
            ticker.removeCallbacks(r);
            r.run();
        }
    }

    /**
     * Follows the phone's networks (Wi-Fi, mobile data). Not with
     * registerDefaultNetworkCallback: for a VPN's own app Android reports
     * the VPN itself as the default network, also when the app is excluded
     * from it, so the app would never hear that Wi-Fi is back. A request
     * for networks with internet that are not a VPN reports each real one.
     */
    private void watchNetwork() {
        if (networks != null) {
            return;
        }
        ConnectivityManager cm = (ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE);
        NetworkRequest real = new NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                .build();
        ConnectivityManager.NetworkCallback cb = new ConnectivityManager.NetworkCallback() {
            @Override
            public void onAvailable(Network n) {
                if (available.add(n)) {
                    changed();
                }
            }

            @Override
            public void onLost(Network n) {
                if (!available.remove(n) || !running) {
                    return;
                }
                if (!available.isEmpty()) { // for example from Wi-Fi to mobile data
                    changed();
                    return;
                }
                Mobile.networkLost();
                if (pending != null) {
                    waiting();
                }
            }

            /** The packets may take another way now: continue over it. */
            private void changed() {
                if (running) {
                    Mobile.networkChanged();
                    failures = 0; // they said nothing about this network
                    retryNow();
                }
            }

            @Override
            public void onBlockedStatusChanged(Network n, boolean blocked) {
                // Android 10+: a power-saving rule let the app out again.
                if (!blocked && running && pending != null) {
                    awake();
                }
            }
        };
        try {
            cm.registerNetworkCallback(real, cb, ticker);
            networks = cb;
        } catch (Throwable t) { // the timers alone still reconnect
            Board.note("! Android does not report the network's changes (" + t + ").");
        }
    }

    private void watchScreen() {
        if (screen != null) {
            return;
        }
        BroadcastReceiver r = new BroadcastReceiver() {
            @Override
            public void onReceive(Context c, Intent i) {
                if (running) {
                    awake();
                }
            }
        };
        registerReceiver(r, new IntentFilter(Intent.ACTION_SCREEN_ON));
        screen = r;
    }

    private void unwatch() {
        if (networks != null) {
            try {
                ((ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE)).unregisterNetworkCallback(networks);
            } catch (Exception ignored) {
                // not registered any more
            }
            networks = null;
            available.clear();
        }
        if (screen != null) {
            try {
                unregisterReceiver(screen);
            } catch (Exception ignored) {
                // not registered any more
            }
            screen = null;
        }
    }

    /** No session and no network: say so instead of "Reconnecting…". */
    private void waiting() {
        Board.show(R.string.status_waiting, R.string.waiting_detail);
        notifyStatus(getString(R.string.status_waiting));
    }

    @Override
    public void onCreate() {
        super.onCreate();
        Mobile.setStateDir(getFilesDir().getAbsolutePath());
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        final String invite = intent == null ? null : intent.getStringExtra(EXTRA_INVITE);
        boolean connect = intent != null && intent.getBooleanExtra(EXTRA_CONNECT, false);
        final boolean remember = intent != null && intent.getBooleanExtra(EXTRA_REMEMBER, false);
        // Started by Android itself, not by the screen: the user set PostQPN
        // as the Always-on VPN (or the phone restarted with it). Connect to
        // the remembered server with the screen's saved switches.
        final boolean bySystem = invite == null && !connect;
        android.content.SharedPreferences prefs = getSharedPreferences(PREFS, MODE_PRIVATE);
        if (bySystem && !running && !Mobile.rememberedServer().isEmpty()) {
            connect = true;
        }
        if ((invite == null && !connect) || running) {
            if (!running) {
                Board.idle();
                stopSelf();
                return START_NOT_STICKY;
            }
            return reconnectable ? START_STICKY : START_NOT_STICKY;
        }
        instance = this;
        running = true;
        stopRequested = false;
        if (bySystem) {
            all = prefs.getBoolean("use_vpn", true);
            kill = prefs.getBoolean("kill_switch", true);
        } else {
            all = intent.getBooleanExtra(EXTRA_ALL, false);
            kill = intent.getBooleanExtra(EXTRA_KILL, true);
        }
        if (Build.VERSION.SDK_INT >= 29) {
            alwaysOn = isAlwaysOn() ? (isLockdownEnabled() ? "lockdown" : "on") : "off";
        }
        reconnectable = connect || remember;
        failures = 0;
        notified = "";
        if (bySystem) {
            Board.clearLog();
        }
        Board.begin();
        Stats.reset();
        try {
            startForeground(NOTIFY_ID, notification(getString(R.string.status_connecting)));
        } catch (Throwable t) {
            // Without the foreground service Android may stop the session in
            // the background, but the connection itself can still start: say so.
            Board.note("! Android refused the background notification (" + t + "); keep the app open while connected.");
        }
        Mobile.networkChanged(); // forgets what an earlier session was told
        Mobile.setHidden(!visible);
        watchNetwork();
        watchScreen();
        ticker.post(tick);
        startSession(connect, invite, remember);
        // If Android ends the process (little memory), it starts the service
        // again with no intent, which connects to the remembered server.
        return reconnectable ? START_STICKY : START_NOT_STICKY;
    }

    private final Listener forward = new Listener() {
        @Override
        public void line(String s) {
            Board.line(s);
            if (s.contains("Tunnel up")) {
                upSince = SystemClock.elapsedRealtime();
                notifyStatus(getString(R.string.status_connected));
                ticker.post(tick); // the counters' starting point
            } else if (s.contains(LINE_NO_NETWORK)) {
                notifyStatus(getString(R.string.status_waiting));
            } else if (s.contains(LINE_NETWORK_BACK)) {
                notifyStatus(getString(R.string.status_connected));
            }
        }

        @Override
        public void reply(String s) {
            Board.reply(s);
        }

        @Override
        public void done(final long rc, final String text) {
            ticker.post(new Runnable() {
                @Override
                public void run() {
                    afterSession(rc, text);
                }
            });
        }
    };

    private void startSession(final boolean connect, final String invite, final boolean remember) {
        upSince = 0;
        Stats.newSession();
        final boolean wantAll = all;
        new Thread(new Runnable() {
            @Override
            public void run() {
                if (connect) {
                    Mobile.connect(forward, TunnelService.this, wantAll);
                } else {
                    Mobile.joinTunnel(invite, forward, TunnelService.this, wantAll, remember);
                }
            }
        }, "postqpn-tunnel").start();
    }

    /** A session ended (main thread): reconnect, or stop for good. */
    private void afterSession(long rc, String text) {
        if (destroyed) {
            return;
        }
        Stats.sample(this); // what came since the last sample
        boolean worth = reconnectable && !stopRequested && rc != CODE_OK && rc != CODE_USAGE
                && rc != CODE_INTERRUPTED && Mobile.rememberedServer().length() > 0;
        if (!worth) {
            finish(rc, text);
            return;
        }
        // Retry until the user disconnects, as a commercial VPN app does.
        long pause = 0;
        if (upSince > 0 && SystemClock.elapsedRealtime() - upSince >= GOOD_MS) {
            failures = 0;
        } else {
            if (upSince > 0) {
                failures = Math.min(failures, 2); // it did connect, if briefly: at most 8 s
            }
            pause = Math.min(visible ? MAX_PAUSE_VISIBLE_MS : MAX_PAUSE_MS, FIRST_PAUSE_MS << Math.min(failures, 5));
            failures++;
        }
        String why = text == null || text.length() == 0 ? "exit code " + rc : text;
        if (online()) {
            Board.note("… The connection ended (" + why + "). Reconnecting to the remembered server"
                    + (pause == 0 ? " now…" : " in " + (pause / 1000) + " s…"));
            Board.show(R.string.status_reconnecting, R.string.reconnecting_detail);
            notifyStatus(getString(R.string.status_reconnecting));
        } else {
            pause = NO_NETWORK_PAUSE_MS;
            Board.note("… The connection ended (" + why + "). No network: it reconnects as soon as there is one.");
            waiting();
        }
        if (all && kill) { // the kill switch: nothing leaves around the tunnel meanwhile
            holdTraffic();
        }
        pending = new Runnable() {
            @Override
            public void run() {
                pending = null;
                if (stopRequested) {
                    finish(CODE_INTERRUPTED, "");
                } else {
                    if (online()) {
                        Board.show(R.string.status_reconnecting, R.string.reconnecting_detail);
                        notifyStatus(getString(R.string.status_reconnecting));
                    }
                    startSession(true, null, false);
                }
            }
        };
        ticker.postDelayed(pending, pause);
    }

    /** Disconnect while a reconnect is scheduled (main thread). */
    private void cancelPending() {
        if (pending != null) {
            ticker.removeCallbacks(pending);
            pending = null;
            finish(CODE_INTERRUPTED, "");
        }
    }

    private void finish(long rc, String text) {
        closeHold();
        unwatch();
        ticker.removeCallbacks(tick);
        running = false;
        instance = null;
        Usage.flush(this);
        Board.ended(rc == CODE_OK || rc == CODE_INTERRUPTED, text);
        stopForeground(true);
        stopSelf();
    }

    /** Android ends the service: leave nothing behind. */
    @Override
    public void onDestroy() {
        destroyed = true;
        ticker.removeCallbacksAndMessages(null);
        pending = null;
        unwatch();
        closeHold();
        if (instance == this) { // it was still in use
            instance = null;
            running = false;
            Mobile.stop();
            Usage.flush(this);
            Board.ended(true, "");
        }
        super.onDestroy();
    }

    /**
     * While reconnecting with the exit node: a VPN interface that takes all
     * traffic and never forwards it, so nothing goes out around the tunnel
     * until the new session's interface replaces it. The app is excluded,
     * so its own reconnect still reaches the server.
     */
    private void holdTraffic() {
        if (hold != null) {
            return;
        }
        try {
            Builder b = new Builder();
            b.setSession(getString(R.string.app_name));
            b.setMtu(1280);
            b.addAddress("10.77.255.254", 32);
            b.addRoute("0.0.0.0", 0);
            b.addAddress("fd50:7178:7071::2", 128);
            b.addRoute("::", 0);
            b.addDisallowedApplication(getPackageName());
            hold = b.establish();
        } catch (Exception e) {
            hold = null;
        }
    }

    private void closeHold() {
        if (hold != null) {
            try {
                hold.close();
            } catch (Exception ignored) {
                // already closed
            }
            hold = null;
        }
    }

    private Notification notification(String text) {
        NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
        if (Build.VERSION.SDK_INT >= 26 && nm != null) {
            nm.createNotificationChannel(new NotificationChannel(CHANNEL, getString(R.string.app_name), NotificationManager.IMPORTANCE_LOW));
        }
        PendingIntent open = PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class), PendingIntent.FLAG_IMMUTABLE);
        return new Notification.Builder(this, CHANNEL)
                .setSmallIcon(R.drawable.ic_notify)
                .setContentTitle(getString(R.string.app_name) + ": " + text)
                .setContentText(getString(R.string.notify_running))
                .setContentIntent(open)
                .setOngoing(true)
                .build();
    }

    private synchronized void notifyStatus(String text) {
        if (text.equals(notified)) {
            return;
        }
        notified = text;
        NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
        if (nm != null) {
            nm.notify(NOTIFY_ID, notification(text));
        }
    }

    /** Called by the core: create the VPN interface, hand over its descriptor. */
    @Override
    public long establish(String prefix, String own, String peer, boolean all) {
        try {
            String[] p = prefix.split("/");
            int bits = Integer.parseInt(p[1]);
            Builder b = new Builder();
            b.setSession(getString(R.string.app_name));
            b.setMtu(1280);
            b.setBlocking(true);
            b.addAddress(own, bits);
            b.addRoute(p[0], bits);
            if (all) {
                b.addRoute("0.0.0.0", 0);
                b.addAddress("fd50:7178:7071::2", 128); // IPv6 into the VPN and dropped there: no leak
                b.addRoute("::", 0);
                b.addDnsServer("1.1.1.1");
                b.addDnsServer("9.9.9.9");
                b.addDisallowedApplication(getPackageName());
            }
            ParcelFileDescriptor fd = b.establish();
            if (fd == null) {
                return -1; // the user withdrew the VPN permission
            }
            // The new interface has replaced the block-all one, if any.
            ticker.post(new Runnable() {
                @Override
                public void run() {
                    closeHold();
                }
            });
            return fd.detachFd();
        } catch (Exception e) {
            return -1;
        }
    }

    @Override
    public void onRevoke() {
        stopRequested = true; // another VPN took over, or the user turned this one off
        Mobile.stop();
        ticker.post(new Runnable() {
            @Override
            public void run() {
                cancelPending();
                closeHold();
            }
        });
        super.onRevoke();
    }
}
