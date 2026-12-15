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
    title: "PostQPN: tu propia VPN post-cuántica, en el servidor que elijas",
    description:
      "VPN gratuita y de código abierto que alojas tú: WireGuard con un intercambio de claves X-Wing (ML-KEM-768 + X25519) que renueva la clave cada dos minutos. Instálala en cualquier VPS en cinco minutos.",
    ogImage: "img/og-es.png",
    ogAlt: "PostQPN: protección post-cuántica en el servidor que elijas",
  },

  skip: "Saltar al contenido",
  nav: { setup: "Instalar", test: "Comprobar", faq: "Preguntas", code: "Código" },
  langLabel: "Idioma",
  donate: "Donar",
  homeLabel: "Inicio de PostQPN",

  hero: {
    h1: 'Protección <span class="nb">post-cuántica</span> <span class="nb">X-Wing</span> en el VPS o servidor dedicado que elijas.',
    lead:
      "PostQPN es una VPN gratuita que alojas tú. Usa WireGuard y le da una clave de un intercambio X-Wing (ML-KEM-768 + X25519) que renueva cada dos minutos, más o menos. Sin cuentas y sin ninguna empresa en medio.",
    cta: "Instálala en 5 minutos",
    cta2: "Ver el código",
    proof: ["Ha superado los análisis de seguridad de CodeQL y Semgrep", "Licencia MIT", "Windows, macOS, Linux, Android"],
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
      "Necesitas un servidor Linux con una dirección IPv4 pública y acceso root. Basta un VPS pequeño (1 vCPU, 512 MB de RAM, Ubuntu o Debian), desde unos 4 € al mes. Y un ordenador para el primer paso.",
    copy: "Copiar",
    copied: "Copiado",
    copyLabel: "Copiar esta línea",
    tabsLabel: "Tu sistema",
    s1: {
      h3: "Pon PostQPN en tu servidor",
      p: "En tu ordenador, descarga PostQPN y ejecuta el script de instalación. Te pide una vez la dirección y la contraseña de tu servidor, instala PostQPN allí como servicio y abre el puerto UDP 51900.",
      alt: "¿Prefieres hacer clic? Descarga <a href=\"{desktop}\">postqpn-desktop.zip</a>, descomprímelo y haz doble clic en <code>deploy.bat</code>.",
      altUnix: "Vuelve a ejecutarlo para actualizar el servidor. <code>bash deploy.sh --uninstall</code> quita PostQPN de él.",
    },
    s2: {
      h3: "Conecta tus dispositivos",
      win:
        "En la misma carpeta, haz doble clic en <code>run.bat</code> y acepta el aviso de administrador. La primera vez empareja tu PC con tu servidor por sí solo; después, solo conecta. Cierra la ventana para desconectar.",
      winTray:
        "¿Prefieres una ventana junto al reloj? Abre <code>windows-amd64\\postqpn-tray.exe</code>: usa el mismo emparejamiento, conecta con un clic y tiene kill switch e inicio con Windows.",
      smartscreenQ: "¿Windows dice «Windows protegió su PC»?",
      smartscreen:
        "Las versiones de prueba aún no están firmadas, así que SmartScreen no las conoce. Pulsa <b>Más información</b> y luego <b>Ejecutar de todas formas</b>. Para comprobar que el archivo es nuestro, compáralo con el archivo <code>SHA256SUMS</code> de la descarga (<code>run.bat</code> lo comprueba por ti).",
      android:
        "Instala la app (Android 8 o posterior) y crea una invitación en tu servidor: entra con PuTTY o <code>ssh</code> y ejecuta la segunda línea.",
      apk: "Descargar la app (APK)",
      apkNote: "Google Play: muy pronto. Para móviles antiguos de 32 bits y emuladores: <a href=\"{apkAll}\">el APK universal</a>.",
      android2:
        "Pasa el código <code>PQN1-…</code> a tu móvil (un mensaje a ti mismo sirve), abre PostQPN y pulsa <b>Paste invite and connect</b>. La app copia un código de respuesta: pégalo en la ventana del servidor. A partir de ahí, basta un toque.",
      unix: "En la carpeta <code>postqpn-desktop</code>. La primera vez se empareja con tu servidor; después, solo conecta. Pulsa Ctrl+C para desconectar.",
    },
    s3: {
      h3: "Comprueba que funciona",
      p: "Con PostQPN conectado, las webs deberían ver tu servidor, no a ti. Esta comprobación pregunta a nuestro servidor cómo se ve tu navegador desde fuera, y a tu navegador qué direcciones revela WebRTC.",
    },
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
    h2: "Preguntas",
    items: [
      [
        "¿Qué necesito?",
        "Un servidor Linux (VPS o dedicado) con una dirección IPv4 pública, Ubuntu o Debian con systemd, acceso root por SSH y UDP permitido. Bastan 1 vCPU y 512 MB de RAM. Para el paso de instalación, un ordenador con Windows, macOS o Linux. Móviles: Android 8 o posterior.",
      ],
      [
        "¿Qué VPS alquilo?",
        "Sirve cualquier proveedor con una dirección IPv4 pública y Ubuntu o Debian. Para ir rápido, elige una ubicación cerca de ti. Las webs verán el país del servidor, así que elígelo también con cuidado.",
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
        "Algunas webs fallan a ciertas horas donde vivo. ¿Me ayuda?",
        "A veces. En España, por ejemplo, el bloqueo de direcciones compartidas ordenado por un juez durante las retransmisiones de fútbol también ha dejado sin servicio a webs legítimas que no tenían nada que ver. Con PostQPN, tu tráfico sale desde tu propio servidor en otra red, así que los bloqueos que aplica tu proveedor local ya no afectan a esas webs. Tú sigues siendo responsable de usarlo dentro de la ley.",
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
        "Cuando pulsas <b>Comprobar mi conexión</b>, nuestro servidor lee la dirección desde la que se conecta tu navegador y el lugar y la red aproximados que Cloudflare deduce de ella, y te los devuelve. No se guardan. La parte de WebRTC pregunta al servidor STUN público de Cloudflare (stun.cloudflare.com) la dirección pública de tu navegador, dentro de tu navegador.",
      ],
      [
        "El vídeo",
        "El vídeo está incrustado desde YouTube en modo de privacidad mejorada (youtube-nocookie.com) y solo se carga cuando llegas a él. Desde ese momento, al vídeo se le aplica la política de privacidad de Google.",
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
