# Running a PostQPN relay

Most pairings find a direct path between the two devices. Some cannot:
both devices behind "hard" (symmetric) NATs, or networks that mishandle
early packets (docs/TESTING.md section 5, "role order"). For those, you
can run your own **relay** on a server both devices can reach, for example
a small Linux VPS. The relay is used only when no direct path answers.

## What the relay can and cannot do

- It forwards only packets that are already **end-to-end encrypted and
  authenticated** by the two devices: WireGuard and PostQPN control
  packets, including the post-quantum key exchange. It holds no key that
  could open them, and it cannot change them without the devices noticing.
- It sees both devices' **public IP addresses**, when they connect, and
  how much they send. Once a direct path is found, the devices stop talking
  to it.
- It is **not an open relay**. It forwards nothing without a ticket made
  with its key and bound to one pairing. A request without a valid ticket
  (none, a wrong one, an expired one) gets no answer at all.
- It can drop or delay traffic (denial of service), like any server on the
  path.

## 1. Start the relay on your server

Copy the Linux binary (`postqpn-phase3-linux-amd64` or `-arm64` from
`dist/phase3`, or a release build) to the server and run:

```sh
./postqpn relay --listen :3478 --key-file /var/lib/postqpn/relay.key
```

No administrator rights are needed (port 3478 is above 1024). Open **UDP
port 3478** in the server's firewall (and in the VPS provider's firewall,
if it has one).

On the first start the relay creates its key, saves it to the key file
(readable only by you), and **prints it once**:

```
✔ Relay key created and saved to /var/lib/postqpn/relay.key (keep that file private).
  Copy this key into a file on each device that offers this relay, ...
  ABCD…(52 characters)
  It is shown only this once. Anyone who has it can use this relay.
✔ Relay listening on UDP [::]:3478, for at most 64 pairings at a time.
```

Later starts load the key silently. To change the key, stop the relay,
delete the key file, start it again, and give the new key to your devices.

**Log** (optional): `--verbose` prints, with the time (UTC), when a device
binds and from which address, each refused request and why (no ticket, a
wrong one, an expired one, too many pairings), the first packet forwarded
in each direction, pairings dropped after 5 idle minutes, and every 30 s a
summary of each active pairing (BINDs and packets forwarded). The log
contains the devices' public addresses, which the relay sees anyway.

**Limits** (optional): `--max-sessions 64` (pairings at a time),
`--max-rate BYTES` (bytes per second per pairing), `--max-bytes BYTES`
(bytes per pairing in total). A pairing nobody used for 5 minutes is
dropped. Ctrl+C stops the relay and prints a short summary.

To keep it running after you log out, use a service manager. A minimal
systemd unit (packages with a ready unit come in Phase 5):

```ini
[Unit]
Description=PostQPN relay
After=network-online.target

[Service]
ExecStart=/usr/local/bin/postqpn relay --listen :3478 --key-file /var/lib/postqpn/relay.key
User=postqpn-relay
StateDirectory=postqpn
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

With a service, create the key once by hand (run the command above once as
that user) so that you see it printed.

## 2. Give the key to the devices that invite

On each device that will **invite** (the joiner learns the relay from the
invite and needs nothing), save the 52 characters in a file, for example
`relay.key`, and add two flags to `invite`:

```sh
postqpn invite --text --relay relay.example.org:3478 --relay-key-file relay.key
```

The invite then says:

```
✔ The invite offers your relay 203.0.113.5:3478, used only if no direct path works.
```

and, if the devices find no direct path:

```
✔ No direct path answered, so the connection goes through your relay (it forwards only encrypted packets).
```

The relay key file is like a password for your relay: anyone who has it
can use the relay (not read your traffic). Keep it private; if it leaks,
make a new key.

## Exit node: all of a device's traffic through your server

A relay only carries the private tunnel. To make a device send **all** its
internet traffic through your server, so that websites see the server's
address, your server joins the pairing as the other device and offers to
be the **exit node**. Step by step, for beginners: [guides/vpn.md](guides/vpn.md).

```sh
postqpn invite --foreground --text --offer-exit      # as root, on Linux
```

The other device joins with `--exit-via-peer` (Windows, Linux, macOS, as
administrator) or with the Android app's "Use as VPN" switch:

```sh
postqpn join --foreground --exit-via-peer "PQN1-…"
```

> **Legal warning.** With the exit on, the other device's internet traffic
> leaves through your server's public address and looks like yours to the
> rest of the Internet. **You are responsible for that traffic.** Offer
> the exit only to devices you trust. Your VPS provider's terms apply.

PostQPN prints that warning when you give `--offer-exit`; the other
side's `--exit-via-peer` (or the phone's "Use as VPN" switch) is its
consent. The exit is on only when both sides opted in. While it
runs, the server forwards and masquerades the tunnel's range (iptables
and IPv4 forwarding); when the session ends, it undoes both.

What the exit sees: the sites the device visits (and the content of
anything that is not encrypted, such as plain HTTP). What stays hidden
from the phone's own network: everything inside the tunnel.

Needs: Linux, root, `iptables`. Windows and macOS exits come later.

## 3. If the relay is not used

- `No direct path to the other device was found` and the failure summary
  lists `… (through your relay): N` probes but nothing came back: the
  relay is not reachable (firewall, wrong address or port), or the key
  file on the inviting device is not this relay's key.
- The relay is used only when no direct path answers within a fraction of
  a second, so a working direct path always wins.
- A ticket is valid for the invite's lifetime plus 24 hours; a session that
  runs longer than that keeps its direct path but cannot rebind to the
  relay.

## Technical details

Protocol: docs/PROTOCOL.md section 8.6 (tickets, the `0x5F` messages, what
the relay and the peers do). Threat model: docs/THREAT_MODEL.md. Tests:
docs/TESTING.md (unit tests, `FuzzRelay`, and the NAT lab's `hard:hard`
and T1 topologies through the relay, a CI gate).
