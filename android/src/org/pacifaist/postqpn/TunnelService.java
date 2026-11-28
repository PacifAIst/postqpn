// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.content.Intent;
import android.net.VpnService;
import android.os.ParcelFileDescriptor;

import org.pacifaist.postqpn.mobile.Listener;
import org.pacifaist.postqpn.mobile.Mobile;
import org.pacifaist.postqpn.mobile.VPN;

/**
 * Runs a session with the tunnel. The Go core calls establish() once the
 * post-quantum key exists and the address range is agreed.
 *
 * Without the exit node the VPN carries only the tunnel's range
 * (10.77.0.0/24 by default): the phone reaches the other device privately
 * and everything else goes out as before. With the exit node (the other
 * device offers it, this phone asked for it) the VPN takes all IPv4
 * traffic and DNS goes through the tunnel too; IPv6 is routed into the VPN
 * and dropped there, so nothing leaks around it until IPv6 inside the
 * tunnel exists (P1). The app itself is excluded from the VPN, so its own
 * packets to the other device or the relay never loop into the tunnel.
 */
public final class TunnelService extends VpnService implements VPN {
    static final String EXTRA_INVITE = "invite";
    static final String EXTRA_ALL = "all";

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        final String invite = intent == null ? null : intent.getStringExtra(EXTRA_INVITE);
        final boolean all = intent != null && intent.getBooleanExtra(EXTRA_ALL, false);
        if (invite == null) {
            stopSelf();
            return START_NOT_STICKY;
        }
        final Listener forward = new Listener() {
            @Override
            public void line(String s) {
                Listener l = MainActivity.sink;
                if (l != null) {
                    l.line(s);
                }
            }

            @Override
            public void reply(String s) {
                Listener l = MainActivity.sink;
                if (l != null) {
                    l.reply(s);
                }
            }

            @Override
            public void done(long rc, String text) {
                Listener l = MainActivity.sink;
                if (l != null) {
                    l.done(rc, text);
                }
                stopSelf();
            }
        };
        new Thread(new Runnable() {
            @Override
            public void run() {
                Mobile.joinTunnel(invite, forward, TunnelService.this, all);
            }
        }, "postqpn-tunnel").start();
        return START_NOT_STICKY;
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
