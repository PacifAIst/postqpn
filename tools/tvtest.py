# SPDX-License-Identifier: MIT
# Drives the Android app on a TV emulator with the remote's keys only and
# pairs it with a real `postqpn invite` on the same machine (.github/workflows/tv.yml).
import base64, io, os, re, subprocess, sys, threading, time, urllib.request, urllib.parse, urllib.error
import xml.etree.ElementTree as ET
from PIL import Image

PKG = "org.pacifaist.postqpn"
failures = []


def adb(*a, binary=False):
    r = subprocess.run(["adb", *a], capture_output=True, timeout=120)
    return r.stdout if binary else r.stdout.decode(errors="replace")


def check(ok, what):
    print(("PASS " if ok else "FAIL ") + what, flush=True)
    if not ok:
        failures.append(what)


def nodes():
    for _ in range(5):
        adb("shell", "uiautomator", "dump", "/sdcard/ui.xml")
        x = adb("shell", "cat", "/sdcard/ui.xml")
        try:
            return list(ET.fromstring(x).iter("node"))
        except ET.ParseError:
            time.sleep(1)
    return []


def label(n):
    t = n.get("text") or ""
    return " ".join(t.split())[:50] or n.get("class", "").split(".")[-1]


def focused():
    f = [n for n in nodes() if n.get("focused") == "true"]
    return label(f[-1]) if f else ""


def key(k, wait=0.7):
    adb("shell", "input", "keyevent", "KEYCODE_" + k)
    time.sleep(wait)


def shot(name):
    im = Image.open(io.BytesIO(adb("exec-out", "screencap", "-p", binary=True))).convert("RGB")
    os.makedirs("shots", exist_ok=True)
    im.save(f"shots/{name}.png")
    b = io.BytesIO()
    im.resize((960, 540)).save(b, "JPEG", quality=60)
    print(f"SHOT {name} {base64.b64encode(b.getvalue()).decode()}", flush=True)


def text_of(pattern):
    for n in nodes():
        m = re.search(pattern, n.get("text") or "", re.S)
        if m:
            return m
    return None


def goto(wanted):
    """Moves the focus to the item whose text contains wanted, with the arrows only."""
    for k in ["UP"] * 10 + ["LEFT"] + ["UP"] * 6 + ["DOWN"] * 8 + ["RIGHT"] + ["UP"] * 10 + ["DOWN"] * 10:
        if wanted in focused():
            return True
        key("DPAD_" + k, 0.2)
    return wanted in focused()


adb("logcat", "-c")
print(adb("install", "-r", sys.argv[1]))
q = adb("shell", "cmd", "package", "query-activities", "--brief", "-a", "android.intent.action.MAIN",
        "-c", "android.intent.category.LEANBACK_LAUNCHER")
check(PKG in q, "listed in the TV launcher")
adb("shell", "am", "start", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LEANBACK_LAUNCHER",
    "-n", PKG + "/.MainActivity")
time.sleep(8)
shot("1-start")
check("Connect with your phone" in focused(), "focus starts on Connect with your phone: " + focused())

# Every enabled control can be reached with the arrows.
want = {label(n) for n in nodes() if n.get("package") == PKG and n.get("enabled") == "true"
        and n.get("clickable") == "true" and n.get("focusable") == "true"}
seen = set()
for k in ["DOWN"] * 7 + ["RIGHT"] + ["UP"] * 8 + ["DOWN"] * 10 + ["LEFT"] + ["UP"] * 10 + ["RIGHT"] * 2:
    seen.add(focused())
    key("DPAD_" + k, 0.2)
seen.add(focused())
print("controls:", sorted(want))
print("reached:", sorted(seen))
check(want <= seen, "all controls reachable by remote; missed: %s" % sorted(want - seen))
goto("Details")
key("DPAD_CENTER", 2)
shot("2-details")
key("DPAD_CENTER", 1)

check(goto("Donate"), "reach Donate")
key("DPAD_CENTER", 2)
shot("3-donate")
check(bool(text_of("whydonate")), "Donate shows the address")
key("DPAD_CENTER", 1)

check(goto("Type or paste"), "reach Type or paste an invite")
key("DPAD_CENTER", 2)
adb("shell", "input", "text", "hello")
time.sleep(1)
shot("4-type")
key("ENTER", 1)
key("DPAD_CENTER", 2)
check(bool(text_of("That is not an invite")), "a typed wrong invite is explained")

check(goto("Connect with your phone"), "reach Connect with your phone")
key("DPAD_CENTER", 2)
shot("5-pair")
m = text_of(r"http://([\d.]+):(\d+).*code\s+(\d{6})")
check(bool(m), "address and code shown")
if not m:
    sys.exit(1)
port, pin = m.group(2), m.group(3)
adb("forward", "tcp:18765", "tcp:" + port)
base = "http://127.0.0.1:18765"


def post(path, **data):
    try:
        with urllib.request.urlopen(base + path, urllib.parse.urlencode(data).encode(), timeout=10) as r:
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, ""


page = urllib.request.urlopen(base + "/", timeout=10).read().decode()
check("Connect your TV" in page, "the phone page loads")
check(post("/state", pin="000000")[0] == 403, "a wrong code is refused")

server = subprocess.Popen(["sudo", "./postqpn", "invite", "--text", "--foreground", "--offer-exit", "--remember"],
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, bufsize=1)
out = []
threading.Thread(target=lambda: out.extend(iter(server.stdout.readline, "")), daemon=True).start()
invite = None
for _ in range(60):
    found = re.search(r"PQN1-[A-Za-z0-9_-]+\.[A-Za-z2-7]+", "".join(out))
    if found:
        invite = found.group(0)
        break
    time.sleep(1)
check(bool(invite), "the server made an invite")
check(post("/send", pin=pin, invite=invite or "")[0] == 200, "the phone page sends the invite")
time.sleep(4)
shot("6-permission")
if not any(n.get("package") == PKG for n in nodes()):
    for _ in range(6):
        if focused().upper() in ("OK", "ALLOW"):
            break
        key("DPAD_RIGHT", 0.5)
        if focused().upper() not in ("OK", "ALLOW"):
            key("DPAD_DOWN", 0.5)
    check(focused().upper() in ("OK", "ALLOW"), "the remote reaches OK on Android's VPN question: " + focused())
    key("DPAD_CENTER", 3)

import json
reply = ""
for _ in range(60):
    st, body = post("/state", pin=pin)
    if st == 200:
        reply = json.loads(body)["reply"]
    if reply:
        break
    time.sleep(1)
check(bool(reply), "the reply code reaches the phone page")
time.sleep(2)
shot("7-reply")
server.stdin.write(reply + "\n")
server.stdin.flush()
status = {}
for _ in range(90):
    st, body = post("/state", pin=pin)
    if st == 200:
        status = json.loads(body)
        if status["status"].startswith("Connected"):
            break
    time.sleep(1)
print("TV:", status.get("status"), status.get("detail"), status.get("safety"))
check(status.get("status", "").startswith("Connected"), "connected")
time.sleep(5)
shot("8-connected")
check(bool(status.get("safety")) and status["safety"] in "".join(out), "same safety number on both sides")
check("Disconnect" in focused(), "focus on Disconnect once connected: " + focused())
key("DPAD_CENTER", 4)
shot("9-disconnected")
check(bool(text_of("Not connected")), "Disconnect works with the remote")
server.kill()
crash = [l for l in adb("logcat", "-d").splitlines() if "FATAL EXCEPTION" in l or ("AndroidRuntime" in l and PKG in l)]
print("\n".join(crash))
check(not crash, "no crash")
print("\n".join("server| " + re.sub(r"PQ[NR]1-\S+", "[code]", l.rstrip()) for l in out[-30:]))
print("FAILURES:", failures)
sys.exit(1 if failures else 0)
