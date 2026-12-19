// SPDX-License-Identifier: MIT
//
// 简体中文. Strings are trusted HTML (written here, never user input).

export default {
  dir: "zh/",
  hreflang: "zh-Hans",
  htmlLang: "zh-Hans",
  ogLocale: "zh_CN",
  short: "中文",
  name: "简体中文",
  numberLocale: "zh-Hans",

  meta: {
    title: "PostQPN：自托管的后量子 VPN，运行在你选择的服务器上",
    description:
      "免费开源、运行在你自己服务器上的 VPN：WireGuard 加 X-Wing 后量子密钥，大约每两分钟更换一次。无需账号，合法网站也不再受西甲（LaLiga）IP 封锁殃及。",
    keywords:
      "自建 VPN, 后量子 VPN, 抗量子加密, VPS 搭建 VPN, WireGuard 服务器, X-Wing, ML-KEM, 先收集后解密, 西甲 IP 封锁, LaLiga 封锁, 西班牙 网站 封锁",
    ogImage: "img/og-zh.png",
    ogAlt: "PostQPN：在你选择的服务器上获得后量子保护",
  },

  skip: "跳到正文",
  nav: { setup: "部署", test: "检测泄漏", faq: "常见问题", code: "源代码" },
  langLabel: "语言",
  donate: "捐赠",
  help: { label: "请求支持", subject: "PostQPN：部署服务器需要帮助" },
  homeLabel: "PostQPN 首页",

  hero: {
    h1: "在你选择的 VPS 或独立服务器上，获得后量子 X-Wing 保护。",
    lead:
      "PostQPN 是一款由你自己托管的免费 VPN。它运行 WireGuard，并用 X-Wing（ML-KEM-768 + X25519）密钥交换为其提供密钥，大约每两分钟更换一次。无需账号，中间没有任何公司，合法网站也不再因西甲（LaLiga）的 IP 封锁而无法访问。",
    cta: "五分钟完成部署",
    cta2: "查看源代码",
    edge: "没有拥挤的共享服务器，无需注册、邮箱或密码：整台服务器都归你。速度和可连接的设备数量只有一个限制——你选择的 VPS（{offer}）。",
    edgeTrigger: "我们在 VenoCloud 上测试了 PostQPN",
    proof: ["已通过 CodeQL 和 Semgrep 安全扫描", "MIT 许可证", "Windows、macOS、Linux、Android"],
  },

  pump: {
    label: "实时演示",
    title: "只存活两分钟的密钥",
    current: "当前密钥",
    next: "距离更换",
    erased: "已销毁",
    note:
      "PostQPN 大约每两分钟生成一个新的后量子密钥，并销毁旧密钥。本页面用一个随机密钥做同样的事，让你看到这个节奏。真正的密钥永远不会离开你的设备。",
  },

  paper: {
    kicker: "arXiv 技术白皮书",
    title: "Removing the Last Trusted Server: Self-Hosted VPNs with Live Post-Quantum Rekeying Through NATs",
    meta: "arXiv:2612.18453，cs.CR，2026 年 12 月（英文）",
    read: "阅读论文",
  },

  why: {
    h2: "今天被录下，明天被解密",
    p: [
      "任何能看到你连接的人，无论是在咖啡馆的 Wi-Fi 上，还是在国家级网络内部，都可以先把你的加密流量存起来，然后等待。一旦大型量子计算机出现，它就能破解 X25519——普通 WireGuard 以及今天大部分互联网所依赖的密钥交换——并读取存下的内容。这被称为<em>“先收集，后解密”</em>。",
      "PostQPN 补上了这个缺口。它每两分钟进行一次 X-Wing 交换，把 ML-KEM-768（NIST 以 FIPS 203 发布的后量子标准）与 X25519 结合起来，将结果混入 WireGuard 的密钥，并销毁旧密钥。加密本身使用 256 位密钥的 ChaCha20-Poly1305，已经能够抵御量子计算机。",
    ],
    points: [
      ["你的服务器，你的密钥", "隧道终点是你租用或拥有的服务器。没有任何 VPN 公司能记录你的日志，因为根本没有 VPN 公司。"],
      ["内核是 WireGuard", "你的流量在 WireGuard 中传输，这是一个小巧且经过充分研究的 VPN 协议。PostQPN 增加后量子密钥，并不取代 WireGuard 的加密。"],
      ["免费且开放", "MIT 许可证。无需注册、无需订阅、没有遥测。代码、协议和论文全部公开。"],
    ],
  },

  film: { "title": "快速教程", "note": "视频以增强隐私模式从 YouTube 嵌入：播放前不会设置 Cookie；播放后，YouTube 可能会在你的浏览器中存储数据。详见<a href=\"/zh/privacy/\">隐私政策</a>。","label": "PostQPN 实际演示", "soundOn": "开启声音", "soundOff": "静音", "full": "全屏"},
  apps: {
    h2: "电脑和手机，一键连接",
    p: "在 Windows 上，面板从时钟旁滑出，和系统自带的面板一样。Android 应用只有一个界面。两者都能一键连接到已记住的服务器，网络中断后会自动重连。",
    points: [
      ["断网保护（Kill switch）", "默认开启：VPN 断开或重连期间，任何流量都不会绕过隧道离开你的设备。"],
      ["始终开启", "随 Windows 启动，或使用 Android 的“始终开启的 VPN”：从登录那一刻起就受到保护。"],
      ["安全码", "配对时，两个屏幕显示相同的六位数字，让你确认中间没有人插手。"],
    ],
    altWin: "Windows 上已连接的 PostQPN 面板：所有流量都经过你的服务器，断网保护已开启。",
    altAndroid: "Android 上的 PostQPN 应用，等待粘贴邀请码，“Use as VPN”、“Remember this server”和“Kill switch”均已开启。",
  },

  video: {
    h2: "30 秒了解 PostQPN",
    play: "播放视频",
    note: "视频来自 YouTube（增强隐私模式），只有在你滚动到这里时才会加载。",
    open: "在 YouTube 上观看",
    title: "30 秒了解 PostQPN",
  },

  setup: {
    h2: "三步完成部署",
    intro:
      "你需要一台有公网 IPv4 地址和 root 权限的 Linux 服务器。小型 VPS 就够用（1 个 vCPU、512 MB 内存、Ubuntu 或 Debian）：通过我们在{offer}上的特别优惠，<b>每月仅需 2.99 美元起</b>——这正是我们测试 PostQPN 所用的服务器。第一步还需要一台电脑。",
    copy: "复制",
    copied: "已复制",
    copyLabel: "复制这一行",
    tabsLabel: "你的系统",
    s1: {
      h3: "把 PostQPN 装到你的服务器上",
      p: "在你的电脑上下载 PostQPN 并运行部署脚本。它只会询问一次服务器的地址和密码，然后把 PostQPN 作为服务安装到服务器上，并打开 UDP 端口 51900。",
      altUnix: "以后再次运行即可更新服务器。<code>bash deploy.sh --uninstall</code> 会把 PostQPN 从服务器上移除。",
      zipBtn: "下载 PostQPN（zip，30 MB）",
      zipSteps: "解压（右键，<b>全部解压缩</b>），然后双击文件夹中的 <code>deploy.bat</code>。",
      orPowerShell: "或者，在 PowerShell 中：",
    },
    s2: {
      h3: "连接你的设备",
      winApp: "下载 Windows 应用",
      winAppNote: "9 MB，适用于 64 位 Intel 或 AMD 电脑上的 Windows 10 和 11（ARM 版 Windows：使用第 1 步 zip 中的 <code>windows-arm64</code>）。",
      win1: "解压后双击 <code>postqpn-tray.exe</code>，并允许管理员权限提示。PostQPN 面板会在时钟旁打开。",
      win2: "与服务器配对一次：在第 1 步的文件夹中双击 <code>run.bat</code>。它会自动配对，无需任何代码；显示 <b>Tunnel up</b> 后即可关闭。",
      winCli: "不想用应用？单独使用 <code>run.bat</code> 也能连接。它是命令行窗口而不是应用，因此 Windows 不会显示 SmartScreen 警告。使用 VPN 期间请保持窗口打开（关闭即断开）；它没有断网保护，也不会随 Windows 启动。",
      win3: "之后，点击时钟旁的 PostQPN 图标，再点 <b>Connect to …</b>。<b>Remember this server</b>、<b>Kill switch</b> 和 <b>Start with Windows</b> 都在面板中。",
      smartscreenQ: "Windows 提示“Windows 已保护你的电脑”？",
      smartscreen:
        "测试版尚未进行代码签名，所以 SmartScreen 不认识它。点击<b>更多信息</b>，然后点击<b>仍要运行</b>。如需确认文件来自我们，请与下载包中的 <code>SHA256SUMS</code> 文件核对（<code>run.bat</code> 会自动核对）。",
      android:
        "安装应用（Android 8 或更高版本），然后在服务器上生成邀请码：用 PuTTY 或 <code>ssh</code> 登录，运行第二行命令。",
      fdroid: "在 F-Droid 获取",
      fdroidSoon: "F-Droid：即将上架",
      apk: "下载应用（APK）",
      apkNote: "旧的 32 位手机和模拟器请使用<a href=\"{apkAll}\">通用 APK</a>。",
      android2:
        "把 <code>PQN1-…</code> 代码发到你的手机上（发给自己的消息就行），打开 PostQPN，点击 <b>Paste invite and connect</b>。应用会复制一个回复码：把它粘贴到服务器窗口中。之后只需轻点一下即可连接。",
      unix: "在 <code>postqpn-desktop</code> 文件夹中运行。第一次会与服务器配对；之后就只需连接。按 Ctrl+C 断开。",
    },
    s3: {
      h3: "检查是否生效",
      p: "连接 PostQPN 后，网站看到的应该是你的服务器，而不是你。本检测会询问我们的服务器你的浏览器从外部看起来是什么样子，并询问你的浏览器 WebRTC 会暴露哪些地址。",
    },
  },

  offer: {
    trigger: "经过测试的 VenoCloud VPS",
    title: "已用 PostQPN 测试，位于法兰克福（在西班牙境外，西甲封锁影响不到）",
    liteSpec: "1 个 vCPU、1 GB 内存、20 GB 硬盘、4.9 TB 流量、10 Gbps、IPv4 + IPv6",
    litePrice: "每月 2.99 美元，或每年 27 美元",
    plusSpec: "2 个 vCPU、2 GB 内存、40 GB 硬盘、4.9 TB 流量、10 Gbps、IPv4 + IPv6",
    plusPrice: "每月 4.99 美元，或每年 45 美元",
    note: "优惠码 POSTQPN 会自动生效：月付减 23%，年付减 42%。",
    disclosure: "推广链接：你无需多付任何费用，就能支持 PostQPN。",
  },

  pcs: {
    h2: "直接连接两台电脑",
    intro:
      "无需服务器：你的两台电脑（例如家里的台式机和笔记本）无论身在何处，都能用同样的后量子密钥在彼此之间建立私有网络。远程桌面、文件共享、游戏服务器或 SSH 都可以在上面运行；其他网络流量不受影响。在两台电脑上解压第 1 步的下载包，并以管理员身份打开终端。",
    hintWin: "PowerShell（以管理员身份）",
    hintUnix: "终端",
    intelMac: "使用 Intel 芯片的 Mac：<code>macos-intel</code>。",
    a1h: "在电脑 A 上：生成邀请码",
    a1p: "它会输出一段以 <code>PQN1-</code> 开头的长代码并等待。把整段代码作为一条消息发给电脑 B（如果 B 在远处，请用端到端加密的聊天工具）。",
    bh: "在电脑 B 上：用邀请码加入",
    bp: "把完整的邀请码粘贴到引号之间。电脑 B 会输出一个以 <code>PQR1-</code> 开头的回复码：用同样的方式发回给电脑 A。",
    a2h: "在电脑 A 上：粘贴回复码",
    a2p: "把它粘贴到 A 的窗口中并按回车。两个窗口会显示相同的六位<b>安全码</b>：请核对。现在每台电脑在隧道中都有一个地址（10.77.0.1 和 10.77.0.2）。在 B 上测试：",
    a2note:
      "在任一窗口按 Ctrl+C 即可结束连接并销毁密钥。邀请码只能使用一次，有效期十分钟。第一次在 Mac 上使用时，请按<a href=\"https://github.com/PacifAIst/postqpn/blob/main/docs/guides/install.md\">安装指南</a>（英文）允许运行该程序。更多内容见<a href=\"https://github.com/PacifAIst/postqpn/blob/main/docs/guides/two-devices.md\">双设备指南</a>。",
    nh: "下次：无需代码",
    np: "两台电脑都加上 <code>--remember</code> 后会互相记住。下次只需在电脑 A 上用 <code>serve</code> 等待，在电脑 B 上连接，无需邀请码或回复码：",
    nnote: "电脑 B 必须能通过 UDP 端口 51900 访问电脑 A：在同一网络中可直接使用；跨互联网时，请在 A 的路由器上把 UDP 51900 转发到电脑 A。否则请像上面那样重新生成邀请码。",
  },

  test: {
    run: "检测我的连接",
    again: "重新检测",
    running: "检测中…",
    ip: "网站看到的地址",
    network: "网络",
    place: "位置",
    webrtc: "WebRTC",
    dns: "DNS",
    pending: "尚未检测",
    webrtcOk: "只显示上面的地址",
    webrtcNone: "没有暴露任何公网地址",
    webrtcLeak: "还暴露了 {ips}：你的浏览器向网站显示了隧道之外的地址",
    webrtcOff: "此浏览器不支持",
    dnsText: "此处不检测：DNS 检测需要自己的 DNS 服务器。PostQPN 会把你的 DNS 查询发送到隧道中；请用外部检测确认。",
    verdict: "如果网络是你的服务器提供商，位置是你的服务器所在地，说明隧道工作正常。没有 PostQPN 时，这里显示的是你自己的网络运营商。",
    error: "检测无法连接到服务器。请稍后再试。",
    external: "在 ipleak.net 进行外部检测",
    externalNote: "在新标签页中打开 ipleak.net：由第三方进行的 IP、DNS 和 WebRTC 泄漏检测。",
  },

  faq: {
    h2: "常见问题",
    items: [
      [
        "我需要准备什么？",
        "一台 Linux 服务器（VPS 或独立服务器），运行带 systemd 的 Ubuntu 或 Debian，有公网 IPv4 地址，可以通过 SSH 以 root 登录，并允许 UDP。1 个 vCPU、512 MB 内存和 1 Gbps 端口就够了；个人使用每月 1 TB 或更少的流量绰绰有余。部署那一步需要一台 Windows、macOS 或 Linux 电脑。手机：Android 8 或更高版本。",
      ],
      [
        "你们推荐哪家 VPS？",
        "我们测试 PostQPN 所用的：位于法兰克福的 VenoCloud，优惠码 POSTQPN 自动生效（月付减 23%，年付减 42%）。<a href=\"https://venocloud.com/hub/o/nvwngp4rfm/postqpnlite/POSTQPN\" rel=\"sponsored noopener\" target=\"_blank\"><b>PostQPN Lite</b></a>：1 个 vCPU、1 GB 内存、20 GB 硬盘、4.9 TB 流量、10 Gbps，每月 2.99 美元或每年 27 美元。<a href=\"https://venocloud.com/hub/o/94andvh9uz/postqpnplus/POSTQPN\" rel=\"sponsored noopener\" target=\"_blank\"><b>PostQPN Plus</b></a>：2 个 vCPU、2 GB 内存、40 GB 硬盘，每月 4.99 美元或每年 45 美元。个人 VPN 用 Lite 就绰绰有余。这些是推广链接：你无需多付任何费用，就能支持 PostQPN。其他任何提供公网 IPv4 和 Ubuntu 或 Debian 的服务商也可以；为了速度，请选离你近的机房。",
      ],
      [
        "“后量子”到底防的是什么？",
        "防的是<em>“先收集，后解密”</em>：今天被录下的流量，几年后被量子计算机解密。量子计算机威胁的是密钥交换，而不是加密本身：PostQPN 保留 WireGuard 的 ChaCha20-Poly1305（256 位密钥），并用 X-Wing（ML-KEM-768 + X25519）替换密钥交换中的薄弱环节，大约每两分钟更新一次。",
      ],
      [
        "什么是断网保护（Kill switch）？代价是什么？",
        "当你的所有流量都经过你的服务器时，断网保护会阻止隧道之外的任何连接，重连期间也一样，这样你的真实地址永远不会泄露。Windows 面板和 Android 应用中默认开启。代价是：VPN 断开时，什么都无法访问互联网；你家里网络中的设备（打印机、NAS）也会被阻止；酒店或机场 Wi-Fi 的登录页面无法打开。要关闭它，请使用应用中的 <b>Kill switch</b> 开关。在 Windows 上，<b>Disconnect</b> 或 <b>Quit</b> 也会重新放行互联网；如果 PostQPN 崩溃，Windows 会自动解除阻止。",
      ],
      [
        "“始终开启的 VPN”和“随 Windows 启动”有什么作用？",
        "它们会在你不操作的情况下启动 PostQPN。在 Android 上，<b>始终开启的 VPN</b> 是系统设置（应用中的 <b>Always-on VPN…</b> 按钮会带你过去）：每次重启后 Android 都会启动 PostQPN；再开启<b>屏蔽未使用 VPN 的所有连接</b>，任何应用都无法绕过它访问互联网。在 Windows 上，<b>Start with Windows</b> 会在登录时自动连接。代价与断网保护相同，而且是一直生效：服务器无法访问时没有网络，需要网页登录的 Wi-Fi 无法使用，其他 VPN 应用也无法运行。关闭方法：Android 上依次进入“设置”、“网络和互联网”、“VPN”，点 PostQPN 旁边的齿轮；Windows 上使用 <b>Start with Windows</b> 开关。",
      ],
      [
        "谁能看到我在做什么？",
        "网站看到的是你服务器的地址。你的网络运营商只能看到发往你服务器的加密流量，看不到内容和目的地。你的服务器提供商可以看到服务器连接到了哪里，这和任何 VPN 一样，所以请选择你信任的提供商。除此之外没有人持有你的密钥。PostQPN 不是 Tor 那样的匿名工具。",
      ],
      [
        "PostQPN 经过安全审计了吗？",
        "没有，我们坦白说明。它是实验性的开源软件。每次改动都会经过 CodeQL 和 Semgrep 扫描，在六个平台上测试，协议在白皮书和代码仓库中有完整描述。它按 MIT 许可证提供，不附带任何担保。",
      ],
      [
        "西甲（LaLiga）IP 封锁期间其他网站也打不开，PostQPN 能帮上忙吗？",
        "对合法网站可以。在西班牙，法院命令在西甲比赛期间封锁共享 IP 地址，结果连带封掉了恰好共享这些地址的无关合法网站（例如位于 Cloudflare 之后的网站）。使用 PostQPN 后，你的流量从你自己位于另一个网络中的服务器出去，西班牙运营商实施的封锁就不再影响这些网站。为此请把服务器租在西班牙以外。你仍需自行负责合法使用：它用于访问合法网站，而不是观看你无权观看的内容。",
      ],
      [
        "真的免费吗？项目靠什么维持？",
        "是的：免费开源，没有付费版本。你只需支付服务器的费用。项目靠捐赠维持。",
      ],
      [
        "怎么卸载？",
        "在你的电脑上运行 <code>deploy.bat -Uninstall</code>（或 <code>bash deploy.sh --uninstall</code>），即可把 PostQPN 从服务器上移除。在 Windows 上，先关闭 <b>Start with Windows</b>，再删除文件夹。在 Android 上，卸载应用即可。",
      ],
    ],
  },

  footer: {
    about: "PostQPN 是 PacifAIst 推出的自由软件，采用 MIT 许可证。",
    wg: "基于 WireGuard® 构建。“WireGuard”是 Jason A. Donenfeld 的注册商标。PostQPN 与 WireGuard 项目没有关联。",
    code: "源代码",
    paper: "白皮书",
    security: "报告安全问题",
    privacy: "隐私",
    legal: "法律声明",
    contact: "联系",
    badges: "每次改动都会进行安全检查",
    made: "献给每一个想要掌握自己隐私的人。",
  },

  privacy: {
    title: "隐私",
    metaTitle: "隐私政策：PostQPN",
    metaDescription: "PostQPN 网站和应用收集什么：不收集任何关于你的信息。关于 IP 检测、视频和托管的说明。",
    updated: "最后更新：2026 年 12 月 15 日",
    sections: [
      ["简而言之", "PostQPN 应用和本网站不收集个人数据，不设置 Cookie，不使用任何分析或广告。"],
      [
        "应用",
        "Windows、macOS、Linux 和 Android 应用只连接你自己部署的服务器，以及在配对时连接公共 STUN 服务器（Google 和 Cloudflare），用来告诉设备它的公网地址。已记住的服务器、设置和流量统计都保存在你的设备上，不会发送给我们。Android 应用申请 VPN 权限只是为了创建到你服务器的隧道。",
      ],
      [
        "本网站",
        "本网站托管在 Cloudflare Pages 上。与任何托管服务一样，Cloudflare 会处理你的 IP 地址以提供页面，并可能保留技术日志；详见 Cloudflare 的隐私政策。我们不添加 Cookie、跟踪器或分析工具。",
      ],
      [
        "连接检测",
        "当你点击<b>检测我的连接</b>时，我们的服务器读取你的浏览器连接所用的地址，以及 Cloudflare 据此推断的大致位置和网络，并把它们返回给你，不做保存。WebRTC 部分会在你的浏览器中向 Cloudflare 的公共 STUN 服务器（stun.cloudflare.com）查询浏览器的公网地址。 页面顶部显示的位置来自同一项检测，在打开页面时进行；同样不做保存。",
      ],
      [
        "视频",
        "视频以增强隐私模式（youtube-nocookie.com）从 YouTube 嵌入，只有在你滚动到它时才会加载。从那时起，视频适用 Google 的隐私政策。",
        "video",
      ],
      ["联系", "隐私相关问题：<a href=\"mailto:{email}\">{email}</a>。"],
    ],
  },

  legal: {
    title: "法律声明",
    metaTitle: "法律声明：PostQPN",
    metaDescription: "谁在运营 postqpn.com，许可证、商标，以及你作为自有服务器运营者的责任。",
    sections: [
      ["本网站的运营者", "postqpn.com 是 PacifAIst 开源项目 PostQPN 的网站。联系方式：<a href=\"mailto:{email}\">{email}</a>。"],
      ["许可证与担保", "PostQPN 是采用 MIT 许可证的自由软件。它处于实验阶段，未经审计。按“原样”提供，不附带任何形式的担保，详见许可证全文。"],
      ["你的责任", "当你的服务器作为你设备的出口时，网站看到的是它的地址，流量由你负责。你需要对你自己以及你与之共享的人如何使用负责，并遵守法律和服务器提供商的条款。"],
      ["商标", "“WireGuard”是 Jason A. Donenfeld 的注册商标；Wintun 是 Jason A. Donenfeld 的商标。PostQPN 与 WireGuard 项目没有关联，也未获其认可。其他名称归其各自所有者所有。"],
      ["字体", "Anybody 和 Atkinson Hyperlegible Next，采用 SIL 开放字体许可证 1.1（许可证与字体文件一同发布）。"],
    ],
  },

  notFound: {
    title: "页面不存在",
    p: "地址可能有误，或者页面已经移动。",
    back: "返回首页",
  },
};
