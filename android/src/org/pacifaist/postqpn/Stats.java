// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.content.Context;
import android.os.SystemClock;

import org.pacifaist.postqpn.mobile.Mobile;

/**
 * The tunnel's speed, from the core's byte counters, with the last two
 * minutes kept for the graph. TunnelService samples it once a second while
 * the screen shows it, and once a minute otherwise: the counters keep
 * counting by themselves, so nothing is lost, and the graph shows the
 * average of the time in between.
 */
final class Stats {
    static final int HISTORY = 120;
    private static final long[] down = new long[HISTORY];
    private static final long[] up = new long[HISTORY];
    private static int pos;
    private static long lastRx = -1;
    private static long lastTx = -1;
    private static long lastAt;
    static volatile long rateDown; // bytes per second
    static volatile long rateUp;

    private Stats() {
    }

    static synchronized void reset() {
        for (int i = 0; i < HISTORY; i++) {
            down[i] = 0;
            up[i] = 0;
        }
        pos = 0;
        lastRx = -1;
        lastTx = -1;
        rateDown = 0;
        rateUp = 0;
    }

    /** A new session counts from zero: the next sample is the starting point. */
    static synchronized void newSession() {
        lastRx = -1;
        lastTx = -1;
        rateDown = 0;
        rateUp = 0;
    }

    static synchronized void sample(Context c) {
        long rx = Mobile.rxBytes();
        long tx = Mobile.txBytes();
        long now = SystemClock.elapsedRealtime();
        if (lastRx >= 0 && now - lastAt < 500) {
            return; // two samples in a row (the screen was just opened)
        }
        if (lastRx >= 0 && rx >= lastRx && tx >= lastTx) {
            long d = rx - lastRx;
            long u = tx - lastTx;
            long seconds = Math.max(1, Math.round((now - lastAt) / 1000.0));
            rateDown = d / seconds;
            rateUp = u / seconds;
            for (long i = Math.min(seconds, HISTORY); i > 0; i--) {
                down[pos] = rateDown;
                up[pos] = rateUp;
                pos = (pos + 1) % HISTORY;
            }
            Usage.add(c, d + u);
        }
        lastRx = rx;
        lastTx = tx;
        lastAt = now;
    }

    /** The last two minutes, oldest first: {down, up} in bytes per second. */
    static synchronized long[][] history() {
        long[] d = new long[HISTORY];
        long[] u = new long[HISTORY];
        for (int i = 0; i < HISTORY; i++) {
            d[i] = down[(pos + i) % HISTORY];
            u[i] = up[(pos + i) % HISTORY];
        }
        return new long[][] {d, u};
    }

    /** A speed for people: "2.4 Mbit/s". */
    static String speed(long bytesPerSecond) {
        double bits = bytesPerSecond * 8.0;
        if (bits >= 1e6) {
            return String.format(java.util.Locale.ROOT, "%.1f Mbit/s", bits / 1e6);
        }
        return String.format(java.util.Locale.ROOT, "%.0f kbit/s", bits / 1e3);
    }

    /** An amount for people: "0.42 GB". */
    static String gb(long bytes) {
        return String.format(java.util.Locale.ROOT, "%.2f GB", bytes / 1e9);
    }
}
