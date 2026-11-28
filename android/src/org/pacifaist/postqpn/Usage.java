// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.SystemClock;

import java.util.ArrayList;
import java.util.Calendar;
import java.util.List;
import java.util.Locale;

/**
 * Data used through the tunnel, per day and per month, kept on the phone
 * (only what went through PostQPN). A new month starts at zero; the days of
 * earlier months are deleted. Saved every 10 seconds and when a session
 * ends, so a crash loses at most 10 seconds of counting.
 */
final class Usage {
    private static final String PREFS = "usage";
    private static long pending;
    private static long lastSave;

    private Usage() {
    }

    private static SharedPreferences prefs(Context c) {
        return c.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    private static String month(Calendar t) {
        return String.format(Locale.ROOT, "%04d-%02d", t.get(Calendar.YEAR), t.get(Calendar.MONTH) + 1);
    }

    private static String dayKey(Calendar t, int day) {
        return String.format(Locale.ROOT, "d-%s-%02d", month(t), day);
    }

    static synchronized void add(Context c, long bytes) {
        pending += bytes;
        if (SystemClock.elapsedRealtime() - lastSave > 10000) {
            flush(c);
        }
    }

    static synchronized void flush(Context c) {
        lastSave = SystemClock.elapsedRealtime();
        if (pending == 0) {
            return;
        }
        Calendar t = Calendar.getInstance();
        SharedPreferences p = prefs(c);
        String d = dayKey(t, t.get(Calendar.DAY_OF_MONTH));
        String m = "m-" + month(t);
        SharedPreferences.Editor e = p.edit();
        e.putLong(d, p.getLong(d, 0) + pending);
        e.putLong(m, p.getLong(m, 0) + pending);
        List<String> old = new ArrayList<String>();
        for (String k : p.getAll().keySet()) {
            if (!k.equals(m) && !k.startsWith("d-" + month(t))) {
                old.add(k); // an earlier month
            }
        }
        for (String k : old) {
            e.remove(k);
        }
        e.apply();
        pending = 0;
    }

    static synchronized long today(Context c) {
        Calendar t = Calendar.getInstance();
        return prefs(c).getLong(dayKey(t, t.get(Calendar.DAY_OF_MONTH)), 0) + pending;
    }

    static synchronized long thisMonth(Context c) {
        return prefs(c).getLong("m-" + month(Calendar.getInstance()), 0) + pending;
    }

    /** This month's usage per day, from day 1 to the last day of the month. */
    static synchronized long[] days(Context c) {
        Calendar t = Calendar.getInstance();
        int n = t.getActualMaximum(Calendar.DAY_OF_MONTH);
        long[] out = new long[n];
        SharedPreferences p = prefs(c);
        for (int d = 1; d <= n; d++) {
            out[d - 1] = p.getLong(dayKey(t, d), 0);
        }
        out[t.get(Calendar.DAY_OF_MONTH) - 1] += pending;
        return out;
    }
}
