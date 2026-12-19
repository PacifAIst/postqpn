// SPDX-License-Identifier: MIT
//
// Español (España). Strings are trusted HTML (written here, never user input).

export default {
  dir: "es/",
  hreflang: "es",
  htmlLang: "es",
  ogLocale: "es_ES",
  short: "ES",
  name: "Español",
  numberLocale: "es",

  meta: {
    title: "PostQPN: VPN post-cuántica propia, sin bloqueos de LaLiga",
    description:
      "VPN gratuita y de código abierto en tu propio servidor: WireGuard con claves post-cuánticas X-Wing renovadas cada dos minutos. Sin cuentas y sin webs caídas por los bloqueos de LaLiga.",
    keywords:
      "VPN propia, VPN autoalojada, VPN post-cuántica, montar VPN en VPS, WireGuard VPS, bloqueos de LaLiga, bloqueo LaLiga Cloudflare, webs caídas por LaLiga, webs bloqueadas en España, VPN gratis sin registro",
    ogImage: "img/og-es.png",
    ogAlt: "PostQPN: protección post-cuántica en el servidor que elijas",
  },

  skip: "Saltar al contenido",
  nav: { setup: "Instalar", test: "Comprobar fugas", faq: "FAQ", code: "Código" },
  langLabel: "Idioma",
  donate: "Donar",
  help: { label: "Solicitar soporte", subject: "PostQPN: ayuda para instalar mi servidor" },
  homeLabel: "Inicio de PostQPN",

  hero: {
    h1: 'Protección <span class="nb">post-cuántica</span> <span class="nb">X-Wing</span> en el VPS o servidor dedicado que elijas.',
    lead:
      "PostQPN es una VPN gratuita que alojas tú. Usa WireGuard y le da una clave de un intercambio X-Wing (ML-KEM-768 + X25519) que renueva cada dos minutos, más o menos. Sin cuentas, sin ninguna empresa en medio y sin más webs legítimas caídas por los bloqueos de IP de LaLiga.",
    cta: "Instálala en 5 minutos",
    cta2: "Ver el código",
    edge: "Sin servidores compartidos saturados, sin registro, sin email ni contraseña: el servidor entero es tuyo. Tu velocidad y cuántos dispositivos conectas solo tienen un límite: el VPS que elijas ({offer}).",
    edgeTrigger: "probamos PostQPN en VenoCloud",
    proof: ["Superado análisis de seguridad CodeQL y Semgrep", "Licencia MIT", "Windows, macOS, Linux, Android"],
  },

  pump: {
    label: "Demostración en directo",
    title: "Una clave que vive dos minutos",
    current: "Clave actual",
    next: "Se cambia en",
    erased: "Borrada",
    note:
      "PostQPN crea una clave post-cuántica nueva cada dos minutos, más o menos, y borra la anterior. Esta página hace lo mismo con una clave aleatoria para que veas el ritmo. Las claves reales nunca salen de tus dispositivos.",
  },

  paper: {
    kicker: "Artículo técnico en arXiv",
    title: "Removing the Last Trusted Server: Self-Hosted VPNs with Live Post-Quantum Rekeying Through NATs",
    meta: "arXiv:2612.18453, cs.CR, diciembre de 2026 (en inglés)",
    read: "Leer el artículo",
  },

  why: {
    h2: "Grabado hoy, descifrado mañana",
    p: [
      "Cualquiera que pueda ver tu conexión, en el wifi de una cafetería o dentro de una red nacional, puede guardar tu tráfico cifrado y esperar. Cuando exista un ordenador cuántico grande, podrá romper X25519, el intercambio de claves del que dependen WireGuard sin más y casi todo internet hoy, y leer lo guardado. Se llama <em>guardar ahora, descifrar después</em>.",
      "PostQPN cierra ese hueco. Cada dos minutos hace un intercambio X-Wing, que combina ML-KEM-768 (el estándar post-cuántico que el NIST publicó como FIPS 203) con X25519, mezcla el resultado en la clave de WireGuard y borra la anterior. El cifrado en sí, ChaCha20-Poly1305 con claves de 256 bits, ya resiste a los ordenadores cuánticos.",
    ],
    points: [
      ["Tu servidor, tus claves", "El túnel termina en un servidor que alquilas o que es tuyo. Ninguna empresa de VPN puede guardar registros sobre ti, porque no hay empresa de VPN."],
      ["WireGuard por dentro", "Tu tráfico viaja en WireGuard, un protocolo de VPN pequeño y muy estudiado. PostQPN añade la clave post-cuántica; no sustituye el cifrado de WireGuard."],
      ["Libre y abierta", "Licencia MIT. Sin registro, sin suscripción, sin telemetría. El código, el protocolo y el artículo son públicos."],
    ],
  },

  film: { "title": "Tutorial rápido", "note": "El vídeo está incrustado desde YouTube en modo de privacidad mejorada: no se guardan cookies antes de que se reproduzca; al reproducirse, YouTube puede guardar datos en tu navegador. Detalles en la <a href=\"/es/privacy/\">política de privacidad</a>.","label": "PostQPN en acción", "soundOn": "Activar sonido", "soundOff": "Silenciar", "full": "Pantalla completa"},
  apps: {
    h2: "Un toque, en tu PC y en tu móvil",
    p: "En Windows, el panel sale del reloj, como los del propio sistema. En Android, la app es una sola pantalla. Las dos se conectan a tu servidor recordado con un toque y se reconectan solas si se cae la red.",
    points: [
      ["Kill switch", "Activado por defecto: mientras la VPN está caída o reconectando, nada sale de tu dispositivo fuera del túnel."],
      ["Siempre activa", "Iniciar con Windows, o la VPN siempre activa de Android: protegido desde que inicias sesión."],
      ["Número de seguridad", "Al emparejar, las dos pantallas muestran los mismos seis dígitos, así sabes que nadie se ha colado en medio."],
    ],
    altWin: "El panel de PostQPN en Windows, conectado: todo el tráfico pasa por tu servidor, con el kill switch activado.",
    altAndroid: "La app PostQPN en Android, lista para pegar una invitación, con Usar como VPN, Recordar este servidor y Kill switch activados.",
  },

  video: {
    h2: "Míralo en 30 segundos",
    play: "Ver el vídeo",
    note: "El vídeo viene de YouTube (modo de privacidad mejorada) y solo se carga cuando llegas a él.",
    open: "Verlo en YouTube",
    title: "PostQPN en 30 segundos",
  },

  setup: {
    h2: "Instálala en tres pasos",
    intro:
      "Necesitas un servidor Linux con una dirección IPv4 pública y acceso root. Basta un VPS pequeño (1 vCPU, 512 MB de RAM, Ubuntu o Debian): desde <b>2,99 $ al mes</b> con nuestra oferta especial en el {offer}, el servidor con el que probamos PostQPN. Y un ordenador para el primer paso.",
    copy: "Copiar",
    copied: "Copiado",
    copyLabel: "Copiar esta línea",
    tabsLabel: "Tu sistema",
    s1: {
      h3: "Pon PostQPN en tu servidor",
      p: "En tu ordenador, descarga PostQPN y ejecuta el script de instalación. Te pide una vez la dirección y la contraseña de tu servidor, instala PostQPN allí como servicio y abre el puerto UDP 51900.",
      altUnix: "Vuelve a ejecutarlo para actualizar el servidor. <code>bash deploy.sh --uninstall</code> quita PostQPN de él.",
      zipBtn: "Descargar PostQPN (zip, 30 MB)",
      zipSteps: "Descomprímelo (botón derecho, <b>Extraer todo</b>) y haz doble clic en <code>deploy.bat</code> dentro de la carpeta.",
      orPowerShell: "O, en PowerShell:",
    },
    s2: {
      h3: "Conecta tus dispositivos",
      winApp: "Descargar la app de Windows",
      winAppNote: "9 MB, para Windows 10 y 11 en PC de 64 bits Intel o AMD (Windows en ARM: <code>windows-arm64</code> en el zip del paso 1).",
      win1: "Descomprímela y haz doble clic en <code>postqpn-tray.exe</code>; acepta el aviso de administrador. El panel de PostQPN se abre junto al reloj.",
      win2: "Empareja una vez con tu servidor: en la carpeta del paso 1, haz doble clic en <code>run.bat</code>. Se empareja solo, sin códigos; ciérralo cuando diga <b>Tunnel up</b>.",
      winCli: "¿Sin app? <code>run.bat</code> también conecta por sí solo. Es una ventana de línea de comandos, no una app, así que Windows no muestra el aviso de SmartScreen. Déjala abierta mientras uses la VPN (si la cierras, se desconecta); no tiene kill switch ni se inicia con Windows.",
      win3: "A partir de ahí, haz clic en el icono de PostQPN junto al reloj y luego en <b>Connect to …</b>. <b>Remember this server</b>, el <b>Kill switch</b> y <b>Start with Windows</b> están en el panel.",
      smartscreenQ: "¿Windows dice «Windows protegió su PC»?",
      smartscreen:
        "Las versiones de prueba aún no están firmadas, así que SmartScreen no las conoce. Pulsa <b>Más información</b> y luego <b>Ejecutar de todas formas</b>. Para comprobar que el archivo es nuestro, compáralo con el archivo <code>SHA256SUMS</code> de la descarga (<code>run.bat</code> lo comprueba por ti).",
      android:
        "Instala la app (Android 8 o posterior) y crea una invitación en tu servidor: entra con PuTTY o <code>ssh</code> y ejecuta la segunda línea.",
      fdroid: "Disponible en F-Droid",
      fdroidSoon: "F-Droid: muy pronto",
      apk: "Descargar la app (APK)",
      apkNote: "Para móviles antiguos de 32 bits y emuladores: <a href=\"{apkAll}\">el APK universal</a>.",
      android2:
        "Pasa el código <code>PQN1-…</code> a tu móvil (un mensaje a ti mismo sirve), abre PostQPN y pulsa <b>Paste invite and connect</b>. La app copia un código de respuesta: pégalo en la ventana del servidor. A partir de ahí, basta un toque.",
      unix: "En la carpeta <code>postqpn-desktop</code>. La primera vez se empareja con tu servidor; después, solo conecta. Pulsa Ctrl+C para desconectar.",
    },
    s3: {
      h3: "Comprueba que funciona",
      p: "Con PostQPN conectado, las webs deberían ver tu servidor, no a ti. Esta comprobación pregunta a nuestro servidor cómo se ve tu navegador desde fuera, y a tu navegador qué direcciones revela WebRTC.",
    },
  },

  offer: {
    trigger: "VPS de VenoCloud probado",
    title: "Probado con PostQPN, en Fráncfort (fuera de España: los bloqueos de LaLiga no llegan)",
    liteSpec: "1 vCPU, 1 GB de RAM, 20 GB de disco, 4,9 TB de tráfico, 10 Gbps, IPv4 + IPv6",
    litePrice: "2,99 $ al mes, o 27 $ al año",
    plusSpec: "2 vCPU, 2 GB de RAM, 40 GB de disco, 4,9 TB de tráfico, 10 Gbps, IPv4 + IPv6",
    plusPrice: "4,99 $ al mes, o 45 $ al año",
    note: "El código POSTQPN se aplica solo: un 23 % menos al mes y un 42 % menos al año.",
    disclosure: "Enlaces de afiliado: apoyan a PostQPN sin coste extra para ti.",
  },

  pcs: {
    h2: "Conecta dos ordenadores directamente",
    intro:
      "Sin servidor: dos de tus ordenadores, por ejemplo el PC de casa y el portátil, tienen una red privada entre ellos con las mismas claves post-cuánticas, estén donde estén. Escritorio remoto, compartir archivos, un servidor de juegos o SSH funcionan por ella; el resto de su tráfico de internet no cambia. Descomprime la descarga del paso 1 en los dos y abre un terminal como administrador.",
    hintWin: "PowerShell, como administrador",
    hintUnix: "Terminal",
    intelMac: "En un Mac con chip Intel: <code>macos-intel</code>.",
    a1h: "En el PC A: crea una invitación",
    a1p: "Muestra un código largo que empieza por <code>PQN1-</code> y espera. Envía el código entero al PC B en un solo mensaje (por un mensajero cifrado de extremo a extremo si B está lejos).",
    bh: "En el PC B: únete con esa invitación",
    bp: "Pega la invitación entera entre las comillas. El PC B muestra un código de respuesta que empieza por <code>PQR1-</code>: devuélveselo al PC A por el mismo camino.",
    a2h: "En el PC A: pega el código de respuesta",
    a2p: "Pégalo en la ventana de A y pulsa Intro. Las dos ventanas muestran el mismo <b>número de seguridad</b> de seis dígitos: compáralos. Cada PC tiene ya una dirección en el túnel (10.77.0.1 y 10.77.0.2). Pruébalo desde B:",
    a2note:
      "Ctrl+C en cualquiera de las dos ventanas corta la conexión y borra las claves. Una invitación sirve una vez, durante diez minutos. La primera vez en un Mac, permite el programa como explica la <a href=\"https://github.com/PacifAIst/postqpn/blob/main/docs/guides/install.md\">guía de instalación</a> (en inglés). Más en la <a href=\"https://github.com/PacifAIst/postqpn/blob/main/docs/guides/two-devices.md\">guía de dos dispositivos</a>.",
    nh: "La próxima vez: sin códigos",
    np: "Con <code>--remember</code> en los dos, los PC se recuerdan. La próxima vez, el PC A espera con <code>serve</code> y el PC B se conecta, sin invitaciones ni códigos de respuesta:",
    nnote: "El PC B debe llegar al PC A por el puerto UDP 51900: en la misma red funciona a la primera; por internet, redirige el UDP 51900 del router de A al PC A. Si no, crea una invitación nueva, como arriba.",
  },

  test: {
    run: "Comprobar mi conexión",
    again: "Comprobar otra vez",
    running: "Comprobando…",
    ip: "Dirección que ven las webs",
    network: "Red",
    place: "Lugar",
    webrtc: "WebRTC",
    dns: "DNS",
    pending: "Sin comprobar",
    webrtcOk: "Solo muestra la dirección de arriba",
    webrtcNone: "No revela ninguna dirección pública",
    webrtcLeak: "También revela {ips}: tu navegador enseña a las webs una dirección fuera del túnel",
    webrtcOff: "No disponible en este navegador",
    dnsText: "No se comprueba aquí: una prueba de DNS necesita su propio servidor DNS. PostQPN envía tus consultas DNS por el túnel; confírmalo con la comprobación externa.",
    verdict:
      "Si la red es la de tu proveedor de servidor y el lugar es donde está tu servidor, el túnel funciona. Sin PostQPN verías aquí tu propio proveedor de internet.",
    error: "La comprobación no llegó al servidor. Inténtalo de nuevo en un momento.",
    external: "Comprobación externa en ipleak.net",
    externalNote: "Abre ipleak.net en otra pestaña: pruebas de fugas de IP, DNS y WebRTC hechas por un tercero.",
  },

  faq: {
    h2: "Preguntas frecuentes",
    items: [
      [
        "¿Qué necesito?",
        "Un servidor Linux (VPS o dedicado) con Ubuntu o Debian con systemd, una dirección IPv4 pública, acceso root por SSH y UDP permitido. Bastan 1 vCPU, 512 MB de RAM y un puerto de 1 Gbps; 1 TB de tráfico al mes o menos sobra para uso personal. Para el paso de instalación, un ordenador con Windows, macOS o Linux. Móviles: Android 8 o posterior.",
      ],
      [
        "¿Qué VPS recomendáis?",
        "El que usamos para probar PostQPN: VenoCloud en Fráncfort, con el código POSTQPN aplicado automáticamente (un 23 % menos al mes y un 42 % menos al año). <a href=\"https://venocloud.com/hub/o/nvwngp4rfm/postqpnlite/POSTQPN\" rel=\"sponsored noopener\" target=\"_blank\"><b>PostQPN Lite</b></a>: 1 vCPU, 1 GB de RAM, 20 GB de disco, 4,9 TB de tráfico, 10 Gbps, por 2,99 $ al mes o 27 $ al año. <a href=\"https://venocloud.com/hub/o/94andvh9uz/postqpnplus/POSTQPN\" rel=\"sponsored noopener\" target=\"_blank\"><b>PostQPN Plus</b></a>: 2 vCPU, 2 GB de RAM, 40 GB de disco, por 4,99 $ al mes o 45 $ al año. Lite sobra para una VPN personal. Son enlaces de afiliado: apoyan a PostQPN sin coste extra para ti. Cualquier otro proveedor con IPv4 pública y Ubuntu o Debian también sirve; para ir rápido, elige una ubicación cerca de ti.",
      ],
      [
        "¿De qué protege lo «post-cuántico»?",
        "De <em>guardar ahora, descifrar después</em>: tráfico grabado hoy y descifrado años más tarde con un ordenador cuántico. Los ordenadores cuánticos amenazan el intercambio de claves, no el cifrado: PostQPN mantiene ChaCha20-Poly1305 de WireGuard (claves de 256 bits) y sustituye el punto débil del intercambio de claves por X-Wing (ML-KEM-768 + X25519), renovado cada dos minutos, más o menos.",
      ],
      [
        "¿Qué es el kill switch y qué cuesta?",
        "Mientras todo tu tráfico pasa por tu servidor, el kill switch bloquea cualquier conexión fuera del túnel, también durante una reconexión, así tu dirección real nunca se escapa. Viene activado en el panel de Windows y en la app de Android. El precio: mientras la VPN está caída, nada llega a internet; los dispositivos de tu red de casa (impresoras, un NAS) también quedan bloqueados, y la página de acceso al wifi de un hotel o aeropuerto no se abre. Para desactivarlo, usa el interruptor <b>Kill switch</b> de la app. En Windows, <b>Disconnect</b> o <b>Quit</b> también abren internet otra vez; si PostQPN se cierra de golpe, Windows quita el bloqueo solo.",
      ],
      [
        "¿Qué hacen «VPN siempre activada» y el inicio con Windows?",
        "Arrancan PostQPN sin ti. En Android, <b>VPN siempre activada</b> es un ajuste del sistema (el botón <b>Always-on VPN…</b> de la app te lleva allí): Android arranca PostQPN tras cada reinicio, y con <b>Bloquear conexiones sin VPN</b> ninguna app llega a internet sin ella. En Windows, <b>Start with Windows</b> conecta al iniciar sesión. Los inconvenientes son los del kill switch, todo el tiempo: sin internet mientras tu servidor no responde, los portales wifi cautivos fallan y otra app de VPN no puede funcionar. Para desactivarlos: en Android, Ajustes, Redes e internet, VPN, la rueda junto a PostQPN; en Windows, el interruptor <b>Start with Windows</b>.",
      ],
      [
        "¿Quién puede ver lo que hago?",
        "Las webs ven la dirección de tu servidor. Tu proveedor de internet ve tráfico cifrado hacia tu servidor, pero no su contenido ni su destino. El proveedor de tu servidor puede ver adónde se conecta tu servidor, como con cualquier VPN, así que elige uno de confianza. Nadie más tiene tus claves. PostQPN no es una herramienta de anonimato como Tor.",
      ],
      [
        "¿Se ha auditado PostQPN?",
        "No, y lo decimos claro. Es software experimental de código abierto. Cada cambio pasa por los análisis de CodeQL y Semgrep, se prueba en seis plataformas, y el protocolo está descrito entero en el artículo y en el repositorio. Se ofrece sin garantía, con la licencia MIT.",
      ],
      [
        "Con los bloqueos de LaLiga se caen otras webs. ¿Me ayuda PostQPN?",
        "Sí, con las webs legítimas. En España, el bloqueo de direcciones IP compartidas ordenado por un juez durante los partidos de LaLiga también deja sin servicio a webs legítimas que no tienen nada que ver y que comparten esas direcciones (por ejemplo, detrás de Cloudflare). Con PostQPN, tu tráfico sale desde tu propio servidor en otra red, así que los bloqueos que aplica tu operador español ya no afectan a esas webs. Para esto, alquila el servidor fuera de España. Tú sigues siendo responsable de usarlo dentro de la ley: sirve para llegar a webs legítimas, no para ver contenidos sobre los que no tienes derechos.",
      ],
      [
        "¿De verdad es gratis? ¿Cómo se financia?",
        "Sí: gratis y de código abierto, sin versión de pago. Solo pagas a tu proveedor de servidor. Las donaciones mantienen vivo el proyecto.",
      ],
      [
        "¿Cómo lo quito?",
        "Desde tu ordenador, ejecuta <code>deploy.bat -Uninstall</code> (o <code>bash deploy.sh --uninstall</code>) para quitar PostQPN del servidor. En Windows, apaga antes <b>Start with Windows</b> y luego borra la carpeta. En Android, desinstala la app.",
      ],
    ],
  },

  footer: {
    about: "PostQPN es software libre de PacifAIst, con licencia MIT.",
    wg: "Construido sobre WireGuard®. «WireGuard» es una marca registrada de Jason A. Donenfeld. PostQPN no está afiliado al proyecto WireGuard.",
    code: "Código fuente",
    paper: "Artículo técnico",
    security: "Informar de un fallo de seguridad",
    privacy: "Privacidad",
    legal: "Aviso legal",
    contact: "Contacto",
    badges: "Comprobaciones de seguridad en cada cambio",
    made: "Hecho con cariño para quien prefiere ser dueño de su privacidad.",
  },

  privacy: {
    title: "Privacidad",
    metaTitle: "Política de privacidad: PostQPN",
    metaDescription: "Qué recogen la web y las apps de PostQPN: nada sobre ti. Detalles sobre la comprobación de IP, el vídeo y el alojamiento.",
    updated: "Última actualización: 15 de diciembre de 2026",
    sections: [
      ["En resumen", "Las apps de PostQPN y esta web no recogen datos personales, no ponen cookies y no usan analítica ni publicidad."],
      [
        "Las apps",
        "Las apps de Windows, macOS, Linux y Android solo se conectan al servidor que tú instalas y, al emparejar, a servidores STUN públicos (Google y Cloudflare) que le dicen a un dispositivo cuál es su dirección pública. Los servidores recordados, los ajustes y los contadores de datos se quedan en tu dispositivo. No nos llega nada. La app de Android pide el permiso de VPN solo para crear el túnel a tu servidor.",
      ],
      [
        "Esta web",
        "La web está alojada en Cloudflare Pages. Como cualquier alojamiento, Cloudflare trata tu dirección IP para entregar las páginas y puede guardar registros técnicos; consulta la política de privacidad de Cloudflare. No añadimos cookies, rastreadores ni analítica.",
      ],
      [
        "La comprobación de conexión",
        "Cuando pulsas <b>Comprobar mi conexión</b>, nuestro servidor lee la dirección desde la que se conecta tu navegador y el lugar y la red aproximados que Cloudflare deduce de ella, y te los devuelve. No se guardan. La parte de WebRTC pregunta al servidor STUN público de Cloudflare (stun.cloudflare.com) la dirección pública de tu navegador, dentro de tu navegador. El lugar que aparece en la cabecera sale de la misma comprobación, hecha al abrir la página; tampoco se guarda.",
      ],
      [
        "El vídeo",
        "El vídeo está incrustado desde YouTube en modo de privacidad mejorada (youtube-nocookie.com) y solo se carga cuando llegas a él. Desde ese momento, al vídeo se le aplica la política de privacidad de Google.",
        "video",
      ],
      ["Contacto", "Preguntas sobre privacidad: <a href=\"mailto:{email}\">{email}</a>."],
    ],
  },

  legal: {
    title: "Aviso legal",
    metaTitle: "Aviso legal: PostQPN",
    metaDescription: "Quién gestiona postqpn.com, la licencia, las marcas y tu responsabilidad como operador de tu propio servidor.",
    sections: [
      ["Quién gestiona esta web", "postqpn.com es la web de PostQPN, un proyecto de código abierto de PacifAIst. Contacto: <a href=\"mailto:{email}\">{email}</a>."],
      ["Licencia y garantía", "PostQPN es software libre con licencia MIT. Es experimental y no se ha auditado. Se ofrece «tal cual», sin garantía de ningún tipo, como indica la licencia completa."],
      [
        "Tu responsabilidad",
        "Cuando tu servidor hace de salida para tus dispositivos, las webs ven su dirección y el tráfico es tuyo. Eres responsable de cómo lo usáis tú y quien lo comparta contigo, y de cumplir la ley y las condiciones de tu proveedor de servidor.",
      ],
      ["Marcas", "«WireGuard» es una marca registrada de Jason A. Donenfeld; Wintun es una marca de Jason A. Donenfeld. PostQPN no está afiliado al proyecto WireGuard ni cuenta con su respaldo. Los demás nombres pertenecen a sus dueños."],
      ["Tipografías", "Anybody y Atkinson Hyperlegible Next, con la licencia SIL Open Font License 1.1 (las licencias se publican junto a los archivos de las fuentes)."],
    ],
  },

  notFound: {
    title: "Esta página no existe",
    p: "Puede que la dirección esté mal escrita o que la página se haya movido.",
    back: "Ir al inicio",
  },
};
