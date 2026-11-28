// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.content.Intent;
import android.net.VpnService;
import android.os.ParcelFileDescriptor;

import org.pacifaist.postqpn.mobile.Listener;
import org.pacifaist.postqpn.mobile.Mobile;
import org.pacifaist.postqpn.mobile.VPN;

/**
 * Runs a session with the tunnel (stage 2). The Go core calls establish()
 * once the post-quantum key exists and the address range is agreed; the
 * VPN interface then carries only that range (10.77.0.0/24 by default), so
 * the session's own UDP traffic never enters it.
 */
public final class TunnelService extends VpnService implements VPN {
    static final String EXTRA_INVITE = "invite";

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        final String invite = intent == null ? null : intent.getStringExtra(EXTRA_INVITE);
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
                Mobile.joinTunnel(invite, forward, TunnelService.this);
            }
        }, "postqpn-tunnel").start();
        return START_NOT_STICKY;
    }

    /** Called by the core: create the VPN interface, hand over its descriptor. */
    @Override
    public long establish(String prefix, String own, String peer) {
        try {
            String[] p = prefix.split("/");
            int bits = Integer.parseInt(p[1]);
            Builder b = new Builder();
            b.setSession(getString(R.string.app_name));
            b.setMtu(1280);
            b.setBlocking(true);
            b.addAddress(own, bits);
            b.addRoute(p[0], bits);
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
