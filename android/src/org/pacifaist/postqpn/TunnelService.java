// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Intent;
import android.net.VpnService;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.ParcelFileDescriptor;

import java.util.ArrayList;
import java.util.List;

import org.pacifaist.postqpn.mobile.Listener;
import org.pacifaist.postqpn.mobile.Mobile;
import org.pacifaist.postqpn.mobile.VPN;

/**
 * Runs a session with the tunnel, as a foreground service with an ongoing
 * notification, so Android keeps it running when the app is in the
 * background (a plain service is stopped there). It keeps the session's
 * lines, so a reopened screen shows the running session, and samples the
 * tunnel's byte counters once a second for the speed and usage (Stats,
 * Usage), also while the screen is off.
 *
 * A session either joins an invite (EXTRA_INVITE; with EXTRA_REMEMBER the
 * pairing is stored if the server allows it) or reconnects to the
 * remembered server without codes (EXTRA_CONNECT).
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
    private static final String CHANNEL = "postqpn";
    private static final int NOTIFY_ID = 1;

    /** The running session, for a screen that is (re)opened while it runs. */
    static volatile boolean running;
    private static final List<String> lines = new ArrayList<String>();
    static volatile String reply = "";

    private final Handler ticker = new Handler(Looper.getMainLooper());
    private final Runnable tick = new Runnable() {
        @Override
        public void run() {
            Stats.sample(TunnelService.this);
            if (running) {
                ticker.postDelayed(this, 1000);
            }
        }
    };

    static List<String> lines() {
        synchronized (lines) {
            return new ArrayList<String>(lines);
        }
    }

    @Override
    public void onCreate() {
        super.onCreate();
        Mobile.setStateDir(getFilesDir().getAbsolutePath());
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        final String invite = intent == null ? null : intent.getStringExtra(EXTRA_INVITE);
        final boolean connect = intent != null && intent.getBooleanExtra(EXTRA_CONNECT, false);
        final boolean all = intent != null && intent.getBooleanExtra(EXTRA_ALL, false);
        final boolean remember = intent != null && intent.getBooleanExtra(EXTRA_REMEMBER, false);
        if ((invite == null && !connect) || running) {
            if (!running) {
                stopSelf();
            }
            return START_NOT_STICKY;
        }
        running = true;
        reply = "";
        synchronized (lines) {
            lines.clear();
        }
        Stats.reset();
        try {
            startForeground(NOTIFY_ID, notification(getString(R.string.status_connecting)));
        } catch (Throwable t) {
            // Without the foreground service Android may stop the session in
            // the background, but the connection itself can still start: say so.
            Listener l = MainActivity.sink;
            if (l != null) {
                l.line("! Android refused the background notification (" + t + "); keep the app open while connected.");
            }
        }
        ticker.post(tick);
        final Listener forward = new Listener() {
            @Override
            public void line(String s) {
                synchronized (lines) {
                    lines.add(s);
                }
                if (s.contains("Tunnel up")) {
                    notifyStatus(getString(R.string.status_connected));
                }
                Listener l = MainActivity.sink;
                if (l != null) {
                    l.line(s);
                }
            }

            @Override
            public void reply(String s) {
                reply = s;
                Listener l = MainActivity.sink;
                if (l != null) {
                    l.reply(s);
                }
            }

            @Override
            public void done(long rc, String text) {
                running = false;
                Usage.flush(TunnelService.this);
                Listener l = MainActivity.sink;
                if (l != null) {
                    l.done(rc, text);
                }
                stopForeground(true);
                stopSelf();
            }
        };
        new Thread(new Runnable() {
            @Override
            public void run() {
                if (connect) {
                    Mobile.connect(forward, TunnelService.this, all);
                } else {
                    Mobile.joinTunnel(invite, forward, TunnelService.this, all, remember);
                }
            }
        }, "postqpn-tunnel").start();
        return START_NOT_STICKY;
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

    private void notifyStatus(String text) {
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
            return fd.detachFd();
        } catch (Exception e) {
            return -1;
        }
    }

    @Override
    public void onRevoke() {
        Mobile.stop(); // another VPN took over, or the user turned this one off
        super.onRevoke();
    }
}
