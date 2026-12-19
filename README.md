# Avalancha

Juego de cartas de descarte **original**, multijugador y en tiempo real, que se
juega en el navegador en PC (mouse/teclado) y movil (tactil, mobile-first).
Vacia tu mano antes de que la nieve te entierre.

- Salas con codigo corto de 5 caracteres y enlace para compartir.
- Bots para jugar solo o completar la mesa (2 a 6 jugadores).
- Dos modos de juego: **Clasico** y **Extremo**.
- Reloj de partida con pausa automatica durante las animaciones de robo.
- Castigo por tirar fuera de turno.
- Toda la autoridad en el servidor: el navegador nunca recibe las manos rivales.

## Tecnologias

| Capa | Tecnologia | Detalle |
|---|---|---|
| Lenguaje | Go 1.27 | solo biblioteca estandar + un driver SQLite |
| HTTP | `net/http` (stdlib) | enrutador con patrones de Go 1.22+ (`POST /r/{code}/play`), sin frameworks |
| Plantillas | `html/template` | escape automatico; plantillas y estaticos embebidos con `go:embed` |
| Persistencia | SQLite con [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) v1.64 | Go puro, **sin CGO**: compila en Windows/Linux/macOS sin gcc |
| Modo BD | WAL, `busy_timeout`, `foreign_keys`, `BEGIN IMMEDIATE` | tablas `STRICT`, migraciones SQL embebidas y versionadas |
| Interaccion | [htmx](https://htmx.org) 2.0.4 | botones `hx-post`, intercambio de fragmentos HTML, sin SPA |
| Tiempo real | Server-Sent Events + `htmx-ext-sse` 2.2.2 | la mesa se actualiza sin recargar para todos los jugadores |
| Estilos | CSS puro | mobile-first, `100dvh`, `env(safe-area-inset-*)`, tema claro/oscuro, `prefers-reduced-motion` |
| Graficos | CSS + SVG inline | cartas, iconos y paisajes sin imagenes externas |
| JS propio | `web/static/app.js` + `web/static/anim.js` + `web/static/feel.js` + `web/static/avatar.js` | atajos, reloj interpolado y animaciones de cartas con Web Animations API (FLIP, giro 3D); sin dependencias ni `eval` |

htmx y su extension SSE estan incluidos en `web/static/` (licencia 0BSD), asi
que el juego funciona sin conexion a internet.

## Como se juega

1. Crea una sala con tu nombre y elige la configuracion (el anfitrion puede
   cambiarla despues en la sala de espera):
   - **Modo**: Clasico o Extremo.
   - **Tiempo de partida**: sin limite, 5, 10, 15 (por defecto) o 20 minutos.
   - **Tiempo por turno**: sin limite, 15, 30 (por defecto) o 60 segundos.
   - **Castigo por precoz** (activo por defecto).
2. Comparte el codigo o el enlace; agrega bots si quieres.
3. En tu turno toca una carta jugable o **Robar**. Con 1 carta pulsa
   **ULTIMA!**; si no lo haces, cualquiera puede acusarte y robas 2.

Atajos en PC: `D` robar, `P` pasar, `U` ultima, `1`-`4` en los selectores.

Ayuda en la mesa: pasa el mouse sobre una carta (o enfocala con el teclado;
en el movil, mantenla pulsada) para ver que hace y si puedes jugarla ahora o
por que no. En tu turno, una linea sobre la mano resume que puedes hacer.

### Reglas comunes

- Se juega color, numero o tipo igual al tope; los comodines siempre.
- Salto, Reversa (con 2 jugadores actua como salto) y cartas de robo.
- **Acumulacion**: sobre una carta de robo se puede apilar otra; quien no
  puede o no quiere, roba todo el acumulado y pierde el turno.
- **ULTIMA**: obligatorio al quedar con 1 carta (o pre-declararlo con 2 en tu turno).
- **Se cierra con un numero**: no se puede ganar con una carta especial
  (cualquiera que no sea un numero, comodines incluidos). Si tu ultima carta
  es especial no se puede jugar y toca robar; tampoco vale un Descartar todo
  que se llevaria el resto de la mano.
- **Castigo por precoz** (opcional): si tiras una carta fuera de turno, la
  carta vuelve a tu mano y robas 2. Toda la sala ve el aviso.
- **Tiempo por turno** (opcional): si se te acaba, robas y pasas
  automaticamente (con acumulado, lo robas; si estabas eligiendo color o con
  quien intercambiar, se elige por ti). La cuenta atras se ve junto al turno.
- **Avisos de eventos**: cada evento especial (salto, acumulado, ruleta,
  intercambio, rotacion, acusacion, eliminacion...) aparece sobre la mesa
  escrito para quien mira: "Bot Ana te salto: pierdes el turno", "Le tiras
  +4 a Bot Beto", "Bot Carla roba 8 cartas del acumulado". Lo que te afecta
  sale en naranja y dura 6 s; lo que hiciste tu, en amarillo; lo de los
  demas, en la placa del fieltro durante 3,5 s. El asiento afectado late.
- **Revancha por votacion**: al terminar, cada jugador pulsa "Quiero
  revancha" (y puede arrepentirse); los bots aceptan solos. El primer voto
  abre una cuenta atras de 10 s que ven todos. Si aceptan todos, empieza
  enseguida con toda la sala, eliminados incluidos; si vence el plazo,
  empieza con quienes aceptaron y el resto sale de la sala ("La revancha
  empezo sin ti"); si el anfitrion sale, lo hereda el primer humano que
  queda. Si no hay al menos dos que aceptaron, no hay revancha y la
  votacion se reinicia. Si el anfitrion cambia las reglas antes, la
  votacion vuelve a empezar.
- **Reloj**: al llegar a 0 gana quien tenga menos cartas; desempate por menor
  suma de puntos (numero = su valor, accion = 20, comodin = 50); si persiste,
  empate entre ellos.
- **Pausa por animacion**: cuando alguien roba varias cartas, el reloj se
  congela 350 ms por carta (maximo 6 s) mientras se anima el robo; si
  ese robo elimina a alguien, 1.4 s mas para el sello. Durante la pausa
  nadie puede jugar (ni el siguiente en turno, ni fuera de turno, ni
  acusar): el servidor lo rechaza y la mesa no deja pulsar.

### Modo Clasico (mazo de 108)

Numeros 0-9, Salto, Reversa, +2, Comodin y Comodin +4.
Acumulacion **libre** (cualquier robo sobre cualquier robo), robo de una carta
por turno y **sin eliminacion**.

### Modo Extremo (mazo de 176)

Numeros 0-10 (el 6 y el 9 siempre subrayados) y agrega +4 de color, Salta a
todos, Descartar todo y los comodines Reversa +4, +6, Reversa +8, +10 y
Ruleta de color.

- Acumulacion **estricta**: solo una carta de robo de igual o mayor valor
  (+2, +4, +6, +8, +10).
- **Robo obligatorio**: robas de a una hasta obtener una carta jugable.
- **Ruleta de color**: el siguiente elige un color y revela cartas hasta encontrarlo.
- **Descartar todo**: descartas ademas todas las cartas de ese color de tu mano.
- **Salta a todos**: vuelves a jugar.
- **Regla de Piedad**: con 30 o mas cartas en mano quedas eliminado al instante.

### Reglas opcionales (cualquier modo, apagadas por defecto)

Se activan al crear la sala o en el lobby:

- **7 intercambia**: al jugar un 7 intercambias tu mano completa con quien elijas.
- **0 rota**: al jugar un 0 todas las manos pasan al siguiente jugador en el
  sentido de giro.

Con la regla apagada, el 7 y el 0 son numeros comunes.

Gana quien se queda primero sin cartas, el ultimo vivo o quien gane por tiempo.

### Animaciones

Capa ligera en `web/static/anim.js` (Web Animations API + CSS), compatible con
los intercambios de htmx por POST y por SSE:

- La carta jugada vuela desde la mano (o desde el chip del rival, con giro de
  dorso a cara) hasta el descarte y aterriza con un rebote amortiguado; el
  pozo muestra las cartas anteriores apiladas con leve rotacion.
- Los robos salen del mazo con giro 3D en cascada, repartidos dentro de la
  pausa del reloj (`paused_until`) para que no se descuente tiempo en vuelo.
- Castigo por precoz: micro-sacudida y destello rojo en la carta devuelta.
- Aviso de evento: entra una sola vez aunque el tablero se redibuje con cada
  jugada de un bot, y se anuncia una sola vez al lector de pantalla
  (`#notice-live`, fuera de `#board`).
- La mano se reacomoda con transiciones suaves (FLIP).
- Reparto al empezar (y en la revancha): las cartas salen del mazo una
  vuelta por jugador, las tuyas se dan vuelta al llegar a la mano, los
  dorsos van a cada rival y al final se descubre la primera del descarte.
  Todo en ~1,2 s; si un bot juega antes, las cartas quedan en su sitio.
- Rafaga al robar varias cartas: llegan una cada 65 ms, cada una con su
  golpecito de papel (tono algo al azar) y, desde 3 cartas, un tono que sube
  un semitono por carta. Al aterrizar la carta se pasa, gira y se asienta, y
  tu contador sube de uno en uno.
- Robo de un rival: los dorsos salen del mazo mas despacio (dentro de la
  pausa del servidor, hasta ~260 ms por carta) y se apilan al lado de su
  ficha, cada uno algo mas alto y torcido, con golpe de papel y tono que sube
  un semitono por carta; su contador sube con cada carta y al final la pila
  se recoge en su avatar con un remolino 3D.
- Dramatismo en rafagas (tuyas o de un rival): cada carta inclina y sacude
  la mesa en 3D, mas fuerte cuanto mas larga es la rafaga; un "+N" gigante
  crece y pasa de amarillo a rojo; los dorsos del rival dan una vuelta de
  campana 3D en el aire y la pila brilla cada vez mas. Desde 4 cartas, un
  golpe grave final sacude la mesa y hace latir el avatar.
- Robo que elimina (Piedad): la pila se ve entera, con el contador subiendo
  hasta el limite, y la eliminacion llega como remate tras el golpe final:
  el rotulo ELIMINADO, el aviso, su sonido y, si era el penultimo, el cartel
  de fin esperan a la pila. Vale tambien si el eliminado eres tu. Efectos `carta` y `ficha` en `tools/sonidos/sintetizar.py`.
- Ruleta de color: las cartas reveladas llegan una a una (170-420 ms entre
  cada una, dentro de la pausa del servidor), tuyas o de un rival, y el
  aviso "roba N hasta sacar ...", el rotulo "Robas N cartas" y la ultima
  linea del historial esperan a la ultima carta para no adelantar el final.
- Eliminado (rival o tu): la ficha tiembla con un brillo rojo creciente y
  entonces cae un sello ELIMINADO con un golpe pesado (`sello`), la ficha
  se rompe en trozos, la mesa salta y su sector se tine de rojo antes de
  quedar gris. El aviso y su sonido llegan con el sello.
- Turno: el sector de quien juega se eleva como una losa (cantos y sombra
  debajo, borde amarillo) y su ficha sube con el.
- Victoria: la losa del ganador se vuelve dorada, su ficha recibe un golpe
  de oro, el tapete arde, aparece GANA ... (o GANASTE!) y estallan fuegos
  artificiales (`estallido`); si ganaste tu, ademas confeti. El cartel
  final espera a que termine la celebracion (~2.6 s).
- Fin de partida: el cartel espera a que la carta ganadora aterrice.
- Sala de espera: quien entra aparece con un pequeno rebote.
- Mesa con zonas: el tapete ovalado se reparte en un sector por jugador
  (tinte y franja del borde con su color, costuras entre sectores, pozo
  central neutro). El sector se ilumina en su turno, late en rojo en
  peligro y se apaga al quedar eliminado. Cada rival tiene en su sector un
  taquito de dorsos que crece con sus cartas (hasta 12; el numero exacto va
  en la ficha) y sus robos caen sobre el. Geometria en `internal/web/zones.go`.
- Rafagas al estilo "puntuacion de cartas" (medido en un video de
  referencia): las cartas salen cada vez mas rapido (~380 ms a ~110 ms
  entre cada una en la pila de un rival; 210 a 70 ms en tu mano), cada una
  con un roce de papel al despegar y, al aterrizar, una ficha que sube un
  3.7 % de tono (2/3 de semitono) por carta; cada 5 cartas, un acento grave
  (`mult`). Sobre cada carta salta una etiqueta "+k" que va de azul a rojo,
  la carta da un salto con rebote y el contador de la ficha late; al final,
  "+N" grande, golpe y, desde 6 cartas, un soplido de fuego (`fuego`). La
  ruleta conserva el paso fijo (suspense). Sonidos en
  `tools/sonidos/sintetizar.py` (`ficha`, `roce`, `mult`, `fuego`).
- Tapete en remolino (WebGPU/WebGL2, shader TSL propio en `fx3d.js`):
  pintura verde que gira despacio detras de la mesa y, con cada carta de
  una rafaga, se acelera y se calienta hacia naranja y oro; luego se enfria.
  Sin la capa (o con movimiento reducido), la mesa usa su degradado de
  siempre.
- Particulas (three.js 0.187.0, en `web/static/vendor/`, MIT): chispas del
  color del jugador en cada carta de una rafaga, cada vez mas calientes;
  estallido con doble onda en el golpe final; la ficha del eliminado se
  rompe en trozos; confeti al ganar. Usa WebGPU y, si el navegador no lo
  ofrece, WebGL2; sin ninguno, o con movimiento reducido, no hay particulas
  y el resto de animaciones sigue igual. `fx.js` precarga la capa
  (`fx3d.js` + three.js, ~3.9 MB sin comprimir, cacheado) al abrir la sala.
- Sensacion de juego (`web/static/feel.js` + CSS):
  - Cartas vivas: la mano flota sola, cada carta se inclina en 3D hacia el
    raton (solo con raton o lapiz) y se hunde al pulsarla.
  - Brillo holografico en los comodines (todas las cartas sin color): un
    arco iris que se desliza solo y sigue al puntero.
  - El remolino toma el color activo (rojo, azul, amarillo o verde) y, con
    un acumulado grande, gira mas rapido y se oscurece hacia el rojo
    (`avalanchaFx.mood`, se mezcla en ~1.5 s).
  - El acumulado arde: el "+N" cuenta hacia arriba paso a paso con un golpe
    por paso y, por niveles (`data-heat` 1 a 4: +1, +6, +12, +20), tiembla,
    echa llamas y chispas.
  - Las cartas extra de "Descartar todo" caen sobre la pila y se queman, y
    la mano del eliminado arde junto al sello ELIMINADO.
  - Los avisos entran letra a letra y se mecen; el rotulo de victoria
    tambien ondula. El texto completo queda en `aria-label`.
- Avatares pixel art (`web/static/avatar.js`): cada jugador tiene una cara
  propia de 24x28 pixeles, siempre la misma para su nombre (forma de cabeza,
  piel, peinado, color de pelo, barba y pecas). Se deteriora con las cartas
  en mano (5 grados, de limpio a ojo morado, hasta el limite de Piedad o 25)
  y reacciona a la partida: mueca al recibir 2 o mas cartas, ceno si le
  saltan, sonrisa malvada al tirar un comodin o castigar, ojos como platos
  con la ruleta, grito al cantar ULTIMA, ojos en X al quedar eliminado y
  alegria al ganar. En reposo mira de reojo a los lados. Sin JS queda la
  inicial de siempre.
- Con `prefers-reduced-motion` no hay vuelos ni sacudidas: lo nuevo (cartas
  recibidas, tope del descarte, rival eliminado) aparece con un fundido
  breve. Tampoco flotan ni se inclinan las cartas, ni ondula el texto: el
  color del remolino y el valor del acumulado cambian sin mas. Nunca
  bloquea el scroll tactil.

### Sonido y musica

`web/static/sound.js` (Web Audio) con dos botones en la barra superior,
musica y efectos, que se recuerdan en el navegador. Nada suena hasta el
primer click o tecla (regla de los navegadores) y todo se pausa con la
pestana oculta.

- Musica de fondo en bucle sin corte: funk y big beat en la portada, funk
  en la sala de espera y drum and bass en la mesa. En el ultimo minuto de
  la partida cambia a una pista de cuenta atras mas frenetica, y en tus
  ultimos 5 s de turno se acelera un 8 %. Se apaga en la pantalla final.
  Cada pantalla tiene varias pistas (`PISTAS` en `sound.js`: 1 de portada,
  2 de sala, 4 de mesa, 2 de ultimo minuto); al entrar suena una distinta
  de la ultima que sono ahi.
  Generada con ACE-Step 1.5 XL (licencia MIT) en una RTX 3080 Ti
  (`tools/sonidos/gen_musica.py`, `gen_mas_musica.py`; `prueba_modelos.py`
  compara XL turbo y XL sft), recortada en bucle y normalizada a -20 LUFS
  (`tools/sonidos/codificar.sh`).
- Efectos sintetizados por codigo, sin muestras de terceros
  (`tools/sonidos/sintetizar.py`): jugar, robar, empieza tu turno, evento
  especial, te afecta, robas el acumulado, ULTIMA, tic en los ultimos 5 s
  del turno, tiempo agotado, castigo por precoz, eliminado, victoria y fin.
- Menus (portada y sala de espera, con sus propios botones de sonido): clic
  suave al pulsar un boton, pop al cambiar una opcion, aviso cuando entra o
  sale un jugador y un acorde al empezar la partida.
- `web/static/audio/` pesa unos 2,6 MB (MP3); los efectos, pocos KB cada uno.

## Arquitectura

```
navegador (htmx + SSE)
   |  POST /r/{code}/play ...           ^  event: board (HTML personalizado)
   v                                    |
internal/web   handlers, sesiones, hub SSE por sala, bots, vigilante de reloj
   |                 |
   v                 v
internal/engine   internal/store
reglas puras      SQLite (WAL) + migraciones + repositorios
(sin SQL/HTTP)
        \           /
      internal/view  modelos de vista: lo UNICO que llega a las plantillas
```

- **Motor puro** (`internal/engine`): reglas, mazo, bots y reloj sin
  dependencias de red ni de base de datos. La aleatoriedad entra por un
  `*rand.Rand` inyectado y el tiempo por `Tick(nowMs)`, asi los tests son
  deterministas. `Apply` valida todo antes de mutar: si falla, el estado no cambia.
- **Transacciones atomicas**: cada accion abre `BEGIN IMMEDIATE`, lee el estado
  (JSON) y su version, aplica la regla en el motor y guarda estado, version,
  reloj y eventos en la misma transaccion. Cualquier error hace rollback.
- **Tiempo real**: el hub SSE solo emite una senal de "cambio" por sala; cada
  conexion renderiza su propio tablero, de modo que nunca se serializa la mano
  de otro jugador.
- **Reloj**: el servidor es la unica fuente de verdad (`remaining_ms`,
  `paused_until`). El cliente solo interpola la cuenta regresiva entre
  actualizaciones. Un vigilante revisa cada segundo las partidas con reloj y
  las cierra al llegar a 0. Los bots esperan a que termine la pausa.

### Seguridad

- Sesion por cookie `HttpOnly`, `SameSite=Lax`, token aleatorio de 32 bytes;
  en la base solo se guarda su hash SHA-256.
- Validacion estricta en servidor: turno, propiedad de la carta, legalidad,
  color valido, objetivo valido, fase.
- Proteccion CSRF por `Origin` y `Sec-Fetch-Site`; cuerpos limitados a 64 KB.
- Cabeceras: CSP (`script-src 'self'`, sin scripts inline), `nosniff`,
  `X-Frame-Options: DENY`, `Referrer-Policy`.
- Consultas SQL siempre parametrizadas.
- Un test verifica que el HTML de cada jugador no contiene ningun ID de carta ajena.

### Base de datos

Tablas: `sessions`, `rooms` (con `game_mode`, `match_timer_minutes`,
`out_of_turn_penalty`, `rule_7_swap`, `rule_0_rotate`), `players`, `games` (estado JSON, `version`,
`remaining_ms`, `clock_ref_ms`, `paused_until`) y `game_events` (historial).
Migraciones en `internal/store/migrations/` (`001_init.sql`, `002_modes_clock.sql`,
`003_house_rules.sql`);
una base de la version 1 se actualiza sola sin perder datos.

## Estructura

```
cmd/avalancha/          arranque: flags, apagado ordenado
internal/engine/        reglas puras, mazos, bots, reloj + tests
internal/store/         SQLite, migraciones embebidas, repositorios + tests
internal/view/          modelos de vista
internal/web/           handlers htmx, sesiones, SSE, bots, reloj + tests
web/templates/          html/template (home, sala, mesa, cartas, configuracion)
web/static/             app.css, app.js, htmx.min.js, sse.js
docs/ARQUITECTURA.md    contratos entre capas y reglas detalladas
```

## Ejecutar

Requisitos: Go 1.27.5 o superior (con Go 1.21+ instalado, Go descarga la
version necesaria por si solo). No hace falta gcc ni CGO.

Linux, macOS o Git Bash:

```bash
go test ./... -count=1
go run ./cmd/avalancha -addr :8080
```

Windows PowerShell:

```powershell
go test ./... -count=1
go run ./cmd/avalancha -addr :8080
```

Abre http://localhost:8080. Desde el movil en la misma red usa
`http://IP-DE-TU-PC:8080` (en Windows, permite el puerto en el firewall).

Compilar binarios:

```bash
CGO_ENABLED=0 go build -o dist/avalancha ./cmd/avalancha
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/avalancha.exe ./cmd/avalancha
```

| Flag | Defecto | Uso |
|---|---|---|
| `-addr` | `:8080` (o `:$PORT`) | direccion de escucha |
| `-db` | `avalancha.db` | archivo SQLite (en modo WAL crea tambien `-wal` y `-shm`) |
| `-bot-delay` | `700ms` | pausa entre jugadas de los bots |
| `-secure-cookie` | `false` | ponlo en `true` detras de HTTPS |
| `-retention` | `168h` | borra salas sin actividad y sesiones sin asiento pasado este tiempo (`0` = nunca); corre cada hora |
| `-trust-proxy` | `false` | toma la IP del cliente de `X-Forwarded-For` (solo con un proxy propio delante) |
| `-metrics-addr` | vacio | sirve `/metrics` de Prometheus en otra direccion, p.ej. `:9090` |
| `-log-format` | `text` | `text` o `json`; una linea por peticion con metodo, ruta, estado, ms e IP |

Proteccion y observabilidad:

- Cupo por IP en los POST: 5 salas seguidas y luego 6 por minuto; 10
  acciones por segundo con rafagas de 40. Pasado el cupo, 429 con
  `Retry-After` y aviso en pantalla.
- `GET /healthz` responde `ok` si la base contesta (503 si no), sin sesion.
- Metricas: peticiones por ruta y codigo, duracion, streams SSE abiertos,
  salas con gente conectada, rechazos por cupo y limpiezas, mas las de Go.

## Desplegar con Docker Compose

`compose.yaml` construye la imagen del `Dockerfile` y guarda la base SQLite
en el volumen `datos` (sobrevive a reinicios y actualizaciones).

```bash
docker compose up -d --build
```

Abre http://IP-DEL-SERVIDOR:8080. Actualizar tras un `git pull`: el mismo
comando. Parar: `docker compose down` (con `-v` borra tambien los datos).
Logs: `docker compose logs -f`.

Variables (en el entorno o en un `.env` junto a `compose.yaml`):

| Variable | Defecto | Uso |
|---|---|---|
| `PORT` | `8080` | puerto del host |
| `SECURE_COOKIE` | `false` | `true` solo si hay HTTPS delante (Caddy, Traefik, nginx); con `http://` el navegador no guardaria la sesion |
| `BOT_DELAY` | `700ms` | pausa entre jugadas de los bots |
| `RETENTION` | `168h` | limpieza de salas sin actividad |
| `TRUST_PROXY` | `false` | `true` con un proxy propio delante (cupo por IP real) |
| `LOG_FORMAT` | `text` | `json` para enviarlos a Loki, Elastic, etc. |
| `METRICS_PORT` | `9090` | `/metrics`, publicado solo en `127.0.0.1` |

Copia de seguridad de la base (parar antes asegura una copia consistente):

```bash
docker compose stop && docker compose cp avalancha:/data/avalancha.db ./copia.db && docker compose start
```

## Desplegar en Dokploy

`compose.dokploy.yaml` es la variante para Dokploy: no publica puertos
(Traefik va delante y pone el HTTPS), confia en `X-Forwarded-For` para el
cupo por IP, marca la cookie como `Secure` y saca los logs en JSON.

1. En tu proyecto de Dokploy: **Create Service > Compose**.
2. **Provider**: GitHub (o Git) con este repositorio y la rama a desplegar.
   **Compose Path**: `./compose.dokploy.yaml`.
3. **Domains**: agrega tu dominio, servicio `avalancha`, puerto `8080`,
   HTTPS activado con Let's Encrypt.
4. **Environment** (opcional): `BOT_DELAY`, `RETENTION`, `LOG_FORMAT`; ver
   el comentario del archivo.
5. **Deploy**. Comprueba `https://tu-dominio/healthz` (debe responder `ok`).

Notas:

- **Una sola replica.** Conexiones en vivo, bots y relojes viven en memoria
  y la base es SQLite en el volumen `datos`: con 2 replicas cada una tendria
  su propia base.
- La base sobrevive a los redespliegues (volumen con nombre). Para copias,
  usa las copias de volumenes de Dokploy si las tienes configuradas, o el
  comando de copia de la seccion de Docker Compose desde el servidor.
- Las metricas (`:9090/metrics`) quedan solo dentro de la red de Docker:
  un Prometheus en la misma red las lee en `avalancha:9090`.
- Si pones Cloudflare con proxy (nube naranja) delante, la IP que llega es
  la de Cloudflare y el cupo por IP la compartiria entre todos; en ese caso
  hay que tomar la IP de `CF-Connecting-IP` (no implementado).

## Desplegar en Render (gratis)

El repositorio incluye `Dockerfile` y `render.yaml`.

1. Crea una cuenta en https://render.com (no pide tarjeta).
2. New > Web Service > Public Git Repository y pega
   `https://github.com/consultagrox/unex`.
3. Render detecta el Dockerfile. Elige la instancia **Free** y pulsa Deploy.
4. Comparte la URL `https://<nombre>.onrender.com` con tus amigos.

Notas del plan gratis: el servicio se duerme tras 15 minutos sin visitas
(tarda cerca de un minuto en despertar) y el disco es efimero, asi que salas
y partidas se borran al dormir o redesplegar. La imagen corre como usuario
sin privilegios, escucha en `$PORT` y marca la cookie como `Secure`.

## Pruebas

```bash
go test ./... -count=1 -cover
```

| Paquete | Tests | Cobertura | Que cubre |
|---|---|---|---|
| `internal/engine` | 108 | 98.1% | mazos de 108 y 176, acumulacion en ambos modos (incluida Reversa +8), Piedad a 30, reglas opcionales 7/0 en ambos modos, ruleta, descartar todo, salta a todos, robo obligatorio, ULTIMA y acusacion, castigo por precoz, reloj y pausa, fin por tiempo y empates, aviso de evento de cada accion (`LastNotice`) |
| `internal/store` | 31 | 79.0% | migraciones (incluida la de v1 a v2), WAL, restricciones, transacciones, concurrencia (20 escrituras simultaneas) |
| `internal/web` | 45 | 81.3% | flujo de salas, permisos, CSRF, SSE, partidas completas por HTTP en ambos modos, reloj con tiempo falso, fuera de turno, metadatos de animacion, que no se filtren cartas ajenas, textos de ayuda de cartas y pista de turno, textos y tonos de los avisos, vencimiento y que el aviso no lleve cartas |

Ademas, el motor simula cientos de partidas completas solo con bots en cada
modo (con y sin reloj) y verifica invariantes tras cada accion: total de cartas
constante, IDs unicos, nadie vivo por encima del limite, avisos con tipo y
asientos validos y toda partida termina.

Tambien se jugaron partidas completas en Google Chrome real (headless,
manejado por el protocolo de depuracion) contra el servidor real, en
1366x768 y en movil 390x844 con tactil emulado: sin errores de consola, sin
scroll accidental y con las actualizaciones llegando por SSE.

## Como se construyo

El proyecto se organizo en cuatro roles de desarrollo con responsabilidades
separadas y contratos definidos de antemano (`internal/engine/types.go`,
`internal/store/store.go`, `internal/view/view.go`):

1. **db-architect**: esquema SQLite, migraciones y repositorios.
2. **game-engine**: paquete de reglas puras y sus tests.
3. **http-htmx**: handlers, sesiones, hub SSE, bots y reloj.
4. **ui-responsive**: plantillas, CSS y la identidad visual.

Version 1: reglas del modo Extremo, salas, bots y SSE.
Version 2: modos Clasico/Extremo, Piedad a 30, reloj con pausa, castigo por
precoz, configuracion de sala y rediseno de las cartas con iconos SVG.
Version 3: mazo Extremo de 176 (numeros 0-10 y Reversa +8), nueva identidad
de cartas (cantos oscuros, cristal hexagonal, esquinas dobles) y animaciones
realistas de cartas.
Version 4: reglas opcionales 7 intercambia / 0 rota (apagadas por defecto,
en cualquier modo), mesa radial verde con anillo y flechas de sentido, rivales
en arco con avatar e historial en panel desplegable.

Estandar de codigo: todo el codigo, comentarios, mensajes y textos de la
interfaz estan en ASCII puro de 7 bits (sin tildes ni enes).

## Identidad visual

Diseno propio con tema de montana y hielo: canto oscuro grueso de alto
contraste, campo de color con facetas de hielo y un cristal hexagonal al
centro, indice en dos esquinas (6 y 9 subrayados), emblemas SVG geometricos
propios por tipo de efecto y una forma distinta por color (triangulo,
circulo, rombo, cruz) ademas del color, pensando en el daltonismo. Paleta:
carmin, ambar, esmeralda y cobalto. Los comodines son casi negros con brillos
de cuatro colores, y los robos altos (+6, +8, +10) llevan un anillo de
peligro creciente.

La portada usa el mismo tapete que la partida: el remolino verde de
`fx3d.js` de fondo (con el degradado del tapete como respaldo) y paneles
oscuros translucidos como las fichas de la mesa. Tiene un solo campo de
nombre y dos puertas: **Me invitaron**, donde el codigo se escribe en
cartas que se dan vuelta al teclear, y **Crear sala**, con un resumen de los
ajustes (modo, partida, turno, castigo) y todos los ajustes en "Cambiar
ajustes". La logica de la portada esta en `web/static/home.js`.

Portada y sala comparten armazon (`<div id="app"><div class="page ...">`
y los mismos scripts). Crear sala, entrar con codigo y volver con el logo
no recargan el documento: el servidor responde `HX-Location` y htmx solo
reemplaza el contenido de `#app`, asi el remolino y las particulas (fuera
de `#app`) siguen vivos; la conexion en vivo de la sala se abre y se
cierra con su contenido. Atras/adelante tampoco recargan: `#app` es la
zona de historial (`hx-history-elt`) y, sin cache, htmx pide la pagina al
servidor (nunca se muestra una mesa vieja). Solo una carga completa
(recargar o abrir un enlace) arranca el remolino de nuevo; entonces se
retoma desde una foto del ultimo cuadro.
