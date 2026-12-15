# Google Play store listing

Limits: app name 30 characters, short description 80, full description
4,000 (`python docs/play/check_lengths.py` checks them). The app itself is in
English; the Spanish and Chinese listings say so.

Graphics in `graphics/`: `icon-512.png` (512×512, full square: Play rounds
it), `feature-graphic.png` (1024×500), and two phone screenshots per language
(`phone-en-1.png`, `phone-en-2.png`, …; 1080×1920). Add a screenshot of the
connected screen from your phone when you can (crop the status bar; blur the
server address on *Connect to …* if it shows).

Category: **Tools**. Contact e-mail: hello@pacifaist.com. Website:
https://postqpn.com. Privacy policy: https://postqpn.com/privacy/

## English (en-US, the default)

**App name**

PostQPN: self-hosted VPN

**Short description**

Your own post-quantum VPN on a server you pick. Free, open source, no account.

**Full description**

PostQPN connects your phone to your own server (a VPS you rent) and sends your internet traffic through it, protected with post-quantum cryptography.

Why post-quantum? Encrypted traffic recorded today could be decrypted years from now by a quantum computer ("harvest now, decrypt later"). PostQPN runs WireGuard and gives it a key from an X-Wing key exchange (ML-KEM-768 + X25519) that it renews about every two minutes, so a recording stays unreadable.

• Your server, your keys: no VPN company, no account, nothing sent to us
• Pair once with an invite from your server, then connect with one tap
• Kill switch: while the VPN reconnects, nothing leaves your phone outside the tunnel
• Always-on VPN: Android can start PostQPN by itself after every restart
• Safety number: both screens show the same six digits when you pair
• Speed, and data used today and this month
• Free and open source (MIT licence). No ads, no tracking, no data collection

What you need: a Linux server (VPS) with a public IPv4 address. The free PostQPN download for Windows, macOS or Linux sets it up with one double-click. Step by step: https://postqpn.com

How PostQPN uses the VPN permission: it uses Android's VpnService only to create an encrypted tunnel from this device to the server you set up, and to send your traffic through that tunnel while you are connected. It does not inspect, change, redirect or sell your traffic, and it sends nothing to its developers.

PostQPN is experimental and has not had an independent security audit. Every change is scanned with CodeQL and Semgrep. Source code: https://github.com/PacifAIst/postqpn. Whitepaper: https://arxiv.org/abs/2612.18453

PostQPN is built on WireGuard®. "WireGuard" is a registered trademark of Jason A. Donenfeld; PostQPN is not affiliated with the WireGuard project.

## Español (es-ES)

**Nombre de la app**

PostQPN: VPN autoalojada

**Descripción breve**

Tu VPN post-cuántica propia, en el servidor que elijas. Gratis y sin cuenta.

**Descripción completa**

PostQPN conecta tu móvil a tu propio servidor (un VPS que alquilas) y envía tu tráfico de internet a través de él, protegido con criptografía post-cuántica.

¿Por qué post-cuántica? El tráfico cifrado que se graba hoy podría descifrarse dentro de unos años con un ordenador cuántico («guardar ahora, descifrar después»). PostQPN usa WireGuard y le da una clave de un intercambio X-Wing (ML-KEM-768 + X25519) que renueva cada dos minutos, más o menos, para que lo grabado siga siendo ilegible.

• Tu servidor, tus claves: sin empresa de VPN, sin cuenta, nada se nos envía
• Empareja una vez con una invitación de tu servidor y conecta con un toque
• Kill switch: mientras la VPN se reconecta, nada sale de tu móvil fuera del túnel
• VPN siempre activada: Android puede arrancar PostQPN solo tras cada reinicio
• Número de seguridad: las dos pantallas muestran los mismos seis dígitos al emparejar
• Velocidad y datos usados hoy y este mes
• Gratis y de código abierto (licencia MIT). Sin anuncios, sin rastreo, sin recogida de datos

Qué necesitas: un servidor Linux (VPS) con una dirección IPv4 pública. La descarga gratuita de PostQPN para Windows, macOS o Linux lo instala con un doble clic. Paso a paso: https://postqpn.com/es/

Cómo usa PostQPN el permiso de VPN: usa VpnService de Android solo para crear un túnel cifrado desde este dispositivo hasta el servidor que instalas, y para enviar tu tráfico por ese túnel mientras estás conectado. No inspecciona, cambia, redirige ni vende tu tráfico, y no envía nada a sus desarrolladores.

La app está en inglés. PostQPN es experimental y no ha pasado una auditoría de seguridad independiente. Cada cambio se analiza con CodeQL y Semgrep. Código fuente: https://github.com/PacifAIst/postqpn. Artículo técnico: https://arxiv.org/abs/2612.18453

PostQPN está construido sobre WireGuard®. «WireGuard» es una marca registrada de Jason A. Donenfeld; PostQPN no está afiliado al proyecto WireGuard.

## 简体中文 (zh-CN)

**应用名称**

PostQPN：自托管 VPN

**简短说明**

在你选择的服务器上运行的后量子 VPN。免费、开源、无需账号。

**完整说明**

PostQPN 把你的手机连接到你自己的服务器（你租用的 VPS），并通过它发送你的网络流量，由后量子密码学保护。

为什么需要后量子？今天被录下的加密流量，几年后可能被量子计算机解密（“先收集，后解密”）。PostQPN 运行 WireGuard，并用 X-Wing（ML-KEM-768 + X25519）密钥交换为其提供密钥，大约每两分钟更新一次，让录下的内容始终无法读取。

• 你的服务器，你的密钥：没有 VPN 公司，无需账号，不向我们发送任何数据
• 用服务器生成的邀请码配对一次，之后一键连接
• 断网保护（Kill switch）：VPN 重连期间，任何流量都不会绕过隧道离开手机
• 始终开启的 VPN：每次重启后 Android 可自动启动 PostQPN
• 安全码：配对时两个屏幕显示相同的六位数字
• 实时速度，以及今天和本月的流量
• 免费开源（MIT 许可证）。无广告、无跟踪、不收集数据

你需要：一台有公网 IPv4 地址的 Linux 服务器（VPS）。免费的 PostQPN Windows、macOS 或 Linux 版本只需双击即可完成部署。详细步骤：https://postqpn.com/zh/

PostQPN 如何使用 VPN 权限：它仅使用 Android 的 VpnService 创建从本设备到你所部署服务器的加密隧道，并在你连接时通过该隧道发送流量。它不会检查、修改、重定向或出售你的流量，也不会向开发者发送任何数据。

应用界面为英文。PostQPN 处于实验阶段，未经独立安全审计。每次改动都会经过 CodeQL 和 Semgrep 扫描。源代码：https://github.com/PacifAIst/postqpn 。白皮书：https://arxiv.org/abs/2612.18453

PostQPN 基于 WireGuard® 构建。“WireGuard”是 Jason A. Donenfeld 的注册商标；PostQPN 与 WireGuard 项目没有关联。
