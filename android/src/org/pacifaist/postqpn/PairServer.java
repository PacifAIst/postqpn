// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.NetworkInterface;
import java.net.ServerSocket;
import java.net.Socket;
import java.net.URLDecoder;
import java.security.SecureRandom;
import java.util.Collections;

/**
 * Pairing a TV from a phone or computer: a TV has no messenger and no handy
 * clipboard, and an invite is far too long to type with a remote. While the
 * TV shows its address and a 6-digit code, this small web page on the local
 * network takes the invite and shows the reply code to copy.
 *
 * It runs only while the TV's screen offers it (10 minutes at most), answers
 * only addresses of the local network, and does nothing without the code on
 * the TV (5 wrong codes close it). It is plain HTTP: anyone who can read the
 * local network's traffic can read both codes, so the safety number on the
 * two screens is still the check that matters.
 */
final class PairServer implements Runnable {
    interface Host {
        /** An invite arrived (called on the server's thread). */
        void invite(String invite);

        /** {status, detail, reply, safety} as the TV shows them now. */
        String[] state();

        /** The page closed (time, too many wrong codes, or stop()). */
        void closed(PairServer s);
    }

    private static final int PORT = 8765;
    private static final long LIFETIME_MS = 10 * 60 * 1000;
    private static final int MAX_BODY = 8192;

    final String pin;
    final String url;
    private final ServerSocket socket;
    private final Host host;
    private int wrong;

    private PairServer(ServerSocket socket, String address, Host host) {
        this.socket = socket;
        this.host = host;
        pin = String.valueOf(100000 + new SecureRandom().nextInt(900000));
        url = "http://" + address + ":" + socket.getLocalPort();
    }

    /** Starts the page, or returns null when there is no local network. */
    static PairServer start(Host host) throws IOException {
        String address = lanAddress();
        if (address == null) {
            return null;
        }
        ServerSocket s = new ServerSocket();
        s.setReuseAddress(true);
        try {
            s.bind(new InetSocketAddress(PORT));
        } catch (IOException e) {
            s.bind(new InetSocketAddress(0));
        }
        s.setSoTimeout(1000);
        PairServer p = new PairServer(s, address, host);
        Thread t = new Thread(p, "pair");
        t.setDaemon(true);
        t.start();
        return p;
    }

    private static String lanAddress() throws IOException {
        String found = null;
        for (NetworkInterface n : Collections.list(NetworkInterface.getNetworkInterfaces())) {
            String name = n.getName();
            if (!n.isUp() || n.isLoopback() || name.startsWith("tun") || name.startsWith("ppp")) {
                continue;
            }
            for (InetAddress a : Collections.list(n.getInetAddresses())) {
                if (a instanceof Inet4Address && a.isSiteLocalAddress()) {
                    if (name.startsWith("wlan") || name.startsWith("eth")) {
                        return a.getHostAddress();
                    }
                    found = a.getHostAddress();
                }
            }
        }
        return found;
    }

    void stop() {
        try {
            socket.close();
        } catch (IOException ignored) {
            // closing anyway
        }
    }

    @Override
    public void run() {
        long end = System.currentTimeMillis() + LIFETIME_MS;
        while (!socket.isClosed() && wrong < 5 && System.currentTimeMillis() < end) {
            try {
                Socket c = socket.accept();
                try {
                    serve(c);
                } finally {
                    c.close();
                }
            } catch (IOException ignored) {
                // a timeout of accept(), or a client that went away
            } catch (RuntimeException ignored) {
                // a malformed request must not take the app down
            }
        }
        stop();
        host.closed(this);
    }

    private void serve(Socket c) throws IOException {
        InetAddress from = c.getInetAddress();
        if (!(from.isSiteLocalAddress() || from.isLoopbackAddress() || from.isLinkLocalAddress())) {
            return;
        }
        c.setSoTimeout(3000);
        InputStream in = c.getInputStream();
        String request = line(in);
        int length = 0;
        for (int i = 0; i < 50; i++) {
            String h = line(in);
            if (h.isEmpty()) {
                break;
            }
            if (h.regionMatches(true, 0, "Content-Length:", 0, 15)) {
                length = Integer.parseInt(h.substring(15).trim());
            }
        }
        if (request.startsWith("GET / ")) {
            answer(c, "200 OK", "text/html", PAGE);
            return;
        }
        boolean send = request.startsWith("POST /send ");
        if (!send && !request.startsWith("POST /state ")) {
            answer(c, "404 Not Found", "text/plain", "Not found");
            return;
        }
        if (length < 0 || length > MAX_BODY) {
            answer(c, "413 Payload Too Large", "text/plain", "Too long");
            return;
        }
        byte[] body = new byte[length];
        for (int n = 0; n < length;) {
            int r = in.read(body, n, length - n);
            if (r < 0) {
                return;
            }
            n += r;
        }
        String code = "";
        String invite = "";
        for (String pair : new String(body, "UTF-8").split("&")) {
            int eq = pair.indexOf('=');
            if (eq < 0) {
                continue;
            }
            String value = URLDecoder.decode(pair.substring(eq + 1), "UTF-8").trim();
            if (pair.startsWith("pin=")) {
                code = value;
            } else if (pair.startsWith("invite=")) {
                invite = value;
            }
        }
        if (!pin.equals(code)) {
            wrong++;
            answer(c, "403 Forbidden", "text/plain", "Wrong code");
            return;
        }
        if (send) {
            host.invite(invite);
            answer(c, "200 OK", "text/plain", "Sent");
            return;
        }
        String[] s = host.state();
        answer(c, "200 OK", "application/json", "{\"status\":" + quote(s[0]) + ",\"detail\":" + quote(s[1])
                + ",\"reply\":" + quote(s[2]) + ",\"safety\":" + quote(s[3]) + "}");
    }

    private static String line(InputStream in) throws IOException {
        ByteArrayOutputStream b = new ByteArrayOutputStream();
        int c;
        while ((c = in.read()) >= 0 && c != '\n') {
            if (b.size() > MAX_BODY) {
                throw new IOException("line too long");
            }
            if (c != '\r') {
                b.write(c);
            }
        }
        return b.toString("UTF-8");
    }

    private static void answer(Socket c, String status, String type, String body) throws IOException {
        byte[] b = body.getBytes("UTF-8");
        OutputStream out = c.getOutputStream();
        out.write(("HTTP/1.1 " + status + "\r\nContent-Type: " + type + "; charset=utf-8\r\nContent-Length: " + b.length
                + "\r\nCache-Control: no-store\r\nReferrer-Policy: no-referrer\r\nX-Frame-Options: DENY\r\nConnection: close\r\n\r\n")
                .getBytes("UTF-8"));
        out.write(b);
        out.flush();
    }

    private static String quote(String s) {
        StringBuilder b = new StringBuilder("\"");
        for (char ch : s.toCharArray()) {
            if (ch == '"' || ch == '\\') {
                b.append('\\').append(ch);
            } else if (ch < 0x20) {
                b.append(String.format("\\u%04x", (int) ch));
            } else {
                b.append(ch);
            }
        }
        return b.append('"').toString();
    }

    private static final String PAGE = "<!doctype html><html lang=en><meta charset=utf-8>"
            + "<meta name=viewport content='width=device-width,initial-scale=1'><title>PostQPN TV</title>"
            + "<style>body{font:17px system-ui,sans-serif;max-width:30em;margin:1em auto;padding:0 1em;color:#222b33}"
            + "h1{color:#0b3d5c;font-size:1.3em}input,textarea,button{font:inherit;width:100%;box-sizing:border-box;"
            + "margin:.3em 0 .8em;padding:.6em;border:1px solid #c8d2da;border-radius:10px}"
            + "button{background:#0b3d5c;color:#fff;border:0}textarea{font-family:monospace;font-size:13px}</style>"
            + "<h1>Connect your TV</h1>"
            + "<label>Code shown on the TV<input id=pin inputmode=numeric maxlength=6 autocomplete=off></label>"
            + "<label>Invite (the PQN1-… code)<textarea id=inv rows=5></textarea></label>"
            + "<button id=send>Send to the TV</button><p id=msg role=status></p>"
            + "<div id=out hidden><p>Reply code: paste it into the other device's PostQPN window and press Enter.</p>"
            + "<textarea id=rep rows=5 readonly></textarea><button id=copy>Copy reply code</button></div><p id=safe></p>"
            + "<script>var $=function(i){return document.getElementById(i)},t;"
            + "function post(p,b){return fetch(p,{method:'POST',body:new URLSearchParams(b)})}"
            + "function poll(){post('/state',{pin:$('pin').value}).then(function(r){if(!r.ok)throw 0;return r.json()})"
            + ".then(function(s){$('msg').textContent=s.status+'. '+s.detail;$('out').hidden=!s.reply;"
            + "if(s.reply&&$('rep').value!=s.reply)$('rep').value=s.reply;"
            + "$('safe').textContent=s.safety?'Safety number: '+s.safety+' (must match the other screen)':'';"
            + "t=setTimeout(poll,1500)}).catch(function(){$('msg').textContent='The TV page closed: look at the TV.'})}"
            + "$('send').onclick=function(){clearTimeout(t);post('/send',{pin:$('pin').value,invite:$('inv').value})"
            + ".then(function(r){if(!r.ok){$('msg').textContent='Wrong code: check the TV.';return}"
            + "$('msg').textContent='Sent. On the TV, press OK if Android asks to allow the VPN.';t=setTimeout(poll,1500)})"
            + ".catch(function(){$('msg').textContent='Cannot reach the TV.'})};"
            + "$('copy').onclick=function(){$('rep').select();document.execCommand('copy');$('copy').textContent='Copied'};"
            + "</script></html>";
}
