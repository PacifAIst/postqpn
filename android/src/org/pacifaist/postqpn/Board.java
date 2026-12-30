// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import java.util.ArrayDeque;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * What the screen shows about the session: the status card, the safety
 * number, the reply code and the last lines of the log. It lives as long as
 * the process, so the screen can be closed and opened at any time and only
 * draws what is here.
 *
 * Until 2026-12-30 the service kept every line of a session, one per second
 * of it, and an opened screen read them all again, one by one, on the main
 * thread: after some hours connected the app hung on its splash screen until
 * Android ended it, and the VPN with it. So: at most KEEP lines, and opening
 * the screen costs the same after a minute and after a week.
 */
final class Board {
    static final int KEEP = 200;
    private static final int MAX_LINE = 600;
    private static final Pattern SAFETY = Pattern.compile("Safety number: (\\d{3} \\d{3})");

    /** Called after every change, from any thread; must not block. */
    interface Watcher {
        void changed();
    }

    private static final ArrayDeque<String> log = new ArrayDeque<String>();
    private static int logVersion;
    private static boolean busy;       // a session runs, starts or reconnects
    private static int status = R.string.status_idle;
    private static int detail = R.string.how_to; // 0: detailText
    private static String detailText = "";
    private static String safety = "";
    private static boolean viaRelay;
    private static String reply = "";
    private static boolean replyNew;   // not yet copied to the clipboard
    private static boolean rememberedNew; // not yet told in a toast
    private static int upDetail = R.string.status_private;
    private static volatile Watcher watcher;

    private Board() {
    }

    /** A copy of the state, for the screen to draw. */
    static final class View {
        boolean busy;
        int status;
        int detail;
        String detailText;
        String safety;
        String reply;
        int logVersion;
    }

    static synchronized View view() {
        View v = new View();
        v.busy = busy;
        v.status = status;
        v.detail = detail;
        v.detailText = detailText;
        v.safety = safety;
        v.reply = reply;
        v.logVersion = logVersion;
        return v;
    }

    static void watch(Watcher w) {
        watcher = w;
    }

    /** Ends w's watch; another screen's stays (a new one may already be open). */
    static void unwatch(Watcher w) {
        if (watcher == w) {
            watcher = null;
        }
    }

    private static void changed() {
        Watcher w = watcher;
        if (w != null) {
            w.changed();
        }
    }

    private static void append(String s) {
        if (s.length() > MAX_LINE) {
            s = s.substring(0, MAX_LINE) + "…";
        }
        log.addLast(s);
        while (log.size() > KEEP) {
            log.removeFirst();
        }
        logVersion++;
    }

    static synchronized String logText() {
        StringBuilder b = new StringBuilder();
        for (String s : log) {
            b.append(s).append('\n');
        }
        return b.toString();
    }

    static void clearLog() {
        synchronized (Board.class) {
            log.clear();
            logVersion++;
        }
        changed();
    }

    /** A session is about to start. */
    static void begin() {
        synchronized (Board.class) {
            busy = true;
            status = R.string.status_connecting;
            safety = "";
            viaRelay = false;
            reply = "";
            replyNew = false;
            upDetail = R.string.status_private;
        }
        changed();
    }

    /** One step of the app itself: in the status card and in the log. */
    static void step(String s) {
        synchronized (Board.class) {
            detail = 0;
            detailText = s;
            append("· " + s);
        }
        changed();
    }

    /** A log line that the status card does not show. */
    static void note(String s) {
        synchronized (Board.class) {
            append(s);
        }
        changed();
    }

    /** The status card. */
    static void show(int newStatus, int newDetail) {
        synchronized (Board.class) {
            status = newStatus;
            if (newDetail != 0) {
                detail = newDetail;
            }
        }
        changed();
    }

    /** Nothing runs (a start that failed, or a permission that was refused). */
    static void idle() {
        synchronized (Board.class) {
            busy = false;
            status = R.string.status_idle;
        }
        changed();
    }

    /** The session has ended for good. */
    static void ended(boolean byUser, String text) {
        synchronized (Board.class) {
            busy = false;
            status = R.string.status_idle;
            safety = "";
            if (byUser || text == null || text.length() == 0) {
                detail = R.string.ended;
            } else {
                detail = 0;
                detailText = text;
                append("✖ " + text);
            }
        }
        changed();
    }

    static void reply(String code) {
        synchronized (Board.class) {
            reply = code;
            replyNew = true;
        }
        changed();
    }

    /** True once for each reply code: the screen copies it. */
    static synchronized boolean takeReply() {
        boolean n = replyNew;
        replyNew = false;
        return n;
    }

    /** True once after a server was remembered: the screen says so. */
    static synchronized boolean takeRemembered() {
        boolean n = rememberedNew;
        rememberedNew = false;
        return n;
    }

    /** One line of the core's output: kept, and read for the status card. */
    static void line(String s) {
        synchronized (Board.class) {
            append(s);
            if (s.contains("Invite decrypted")) {
                status = R.string.status_reply;
                detail = R.string.step_reply;
            } else if (s.contains("no codes needed")) {
                detail = R.string.status_known;
            } else if (s.contains("goes through your relay")) {
                viaRelay = true;
            } else if (s.contains("Direct path found")) {
                viaRelay = false;
            } else if (s.contains("Tunnel up")) {
                // The line about the exit node comes before this one.
                status = viaRelay ? R.string.status_connected_relay : R.string.status_connected;
                detail = upDetail;
            } else if (s.contains("All internet traffic of this device goes through")) {
                upDetail = R.string.status_all_traffic;
            } else if (s.contains("does not offer to be an exit node")) {
                upDetail = R.string.status_no_exit;
            } else if (s.contains("This server is remembered")) {
                rememberedNew = true;
            } else if (s.contains(TunnelService.LINE_NO_NETWORK)) {
                status = R.string.status_waiting;
                detail = R.string.waiting_detail;
            } else if (s.contains(TunnelService.LINE_NETWORK_BACK)) {
                status = viaRelay ? R.string.status_connected_relay : R.string.status_connected;
                detail = upDetail;
            }
            Matcher m = SAFETY.matcher(s);
            if (m.find()) {
                safety = m.group(1);
            }
        }
        changed();
    }
}
