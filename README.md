# UNOX

Juego de cartas de descarte **original**, multijugador y en tiempo real, que se
juega en el navegador en PC (mouse/teclado) y movil (tactil, mobile-first).
Juega todas tus cartas antes que tus rivales.

- Salas con codigo corto de 5 caracteres y enlace para compartir.
- Boton **Jugar contra bots**: crea la sala con 3 bots y empieza al instante.
- Bots para jugar solo o completar la mesa (de 2 a 12 jugadores; el anfitrion
  elige la capacidad, 6 por defecto).
- Modo espectador: si la sala esta llena o la partida ya empezo, quien entra
  mira la partida en vivo (sin ver ninguna mano) y lee el chat.
- Dos modos de juego: **Clasico** y **Extremo**.
- Reloj de partida con pausa automatica durante las animaciones de robo.
- Tiempo por turno (30 s por defecto) con aviso sonoro y visual: si se
  agota, el turno pasa al siguiente y el jugador roba 1 carta de castigo.
- Musica ambiente y efectos de sonido (barajado al repartir, aviso de turno),
  que se pueden apagar y volver a encender.
- Chat en tiempo real por sala con emojis y reacciones rapidas.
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
| Graficos | CSS + SVG inline | cartas, iconos y sectores de mesa |
| JS propio | `web/static/app.js` + `web/static/anim.js` | atajos, reloj interpolado y animaciones de cartas con Web Animations API (FLIP, giro 3D); Three.js local para efectos opcionales |

htmx y su extension SSE estan incluidos en `web/static/` (licencia 0BSD), asi
que el juego funciona sin conexion a internet.

## Como se juega

1. Crea una sala con tu nombre y elige la configuracion (el anfitrion puede
   cambiarla despues en la sala de espera):
   - **Modo**: Clasico o Extremo.
   - **Tiempo de partida**: sin limite, 5, 10, 15 (por defecto) o 20 minutos.
   - **Castigo por precoz** (activo por defecto).
   - **Jugadores maximos**: de 2 a 12 (6 por defecto).
   - **Reglas opcionales**: 7 intercambia, 0 rota y ganar con carta especial.
2. Comparte el codigo o el enlace; agrega bots si quieres.
3. En tu turno toca una carta jugable o **Robar**. Cuando aparezca el aviso, pulsa **¡UNO!** o la tecla **U**.

Atajos en PC: `D` robar, `P` pasar, `U` ¡UNO!, `1`-`4` en los selectores,
`M` musica on/off.

### Reglas comunes

- Se juega color, numero o tipo igual al tope; los comodines siempre.
- Salta, Reversa (con 2 jugadores actua como salto) y cartas de robo (Toma N).
- **Robo normal**: robas una sola carta. Si no tienes jugada, el turno pasa
  automaticamente. Si la tienes, puedes jugar o pasar.
- **Acumulacion**: sobre una carta de robo se puede apilar otra; quien no
  puede o no quiere, roba todo el acumulado y pierde el turno.
- **¡UNO!** Al quedar una carta se detiene el turno durante un máximo de 4 segundos. Si un rival pulsa primero, el jugador roba dos. Si nadie pulsa, la partida sigue sin penalización.
- **Rendirse** devuelve las cartas al mazo y permite seguir mirando hasta la revancha.
- **Expulsar** requiere más de la mitad de los humanos en juego, incluido el señalado en el total. Con 3 personas hacen falta 2 votos y con 4 hacen falta 3. Puedes retirar el voto. Las votaciones se reinician al salir un jugador. La expulsión bloquea el juego y el envío de mensajes y voz hasta la revancha.
- **Voz** se activa desde el chat con permiso del micrófono en HTTPS o localhost. Usa WebRTC entre jugadores (STUN de Google) y, si no hay ruta directa, audio cifrado retransmitido por el servidor. Los participantes pueden conocer la dirección IP de sus pares. Cerrar el panel mantiene la llamada. Usa Silenciar o Salir de voz para controlar el micrófono.
- **Castigo por precoz** (opcional): si tiras una carta fuera de turno, la
  carta vuelve a tu mano y robas 2. Toda la sala ve el aviso.
- **Reloj**: al llegar a 0 gana quien tenga menos cartas; desempate por menor
  suma de puntos (numero = su valor, accion = 20, comodin = 50); si persiste,
  empate entre ellos.
- **Pausa por animacion**: cuando alguien roba varias cartas, el reloj se
  congela 350 ms por carta (maximo 6 s) mientras se anima el robo.

### Modo Clasico (mazo de 108)

Numeros 0-9, Salta, Reversa, Toma 2, Comodin (la carta negra sin color:
se juega sobre cualquier carta y eliges el color) y Comodin toma 4.
Acumulacion **libre** (cualquier robo sobre cualquier robo), robo de una carta
por turno y **sin eliminacion**.

### Modo Extremo (mazo de 176)

Numeros 0-10 (el 6 y el 9 siempre subrayados) y las cartas especiales del
reglamento Extremo: **de accion** (con color) Toma 2, Toma 4, Salta, Reversa,
Tira un color y Salta a todos; **comodines** Reversa toma 4, Toma 6, Toma 10
y Ruleta de color, mas la Reversa toma 8 propia de UNOX.

- Acumulacion **estricta**: solo una carta de robo de igual o mayor valor
  (+2, +4, +6, +8, +10).
- **Ruleta de color**: el siguiente elige un color y da vuelta cartas hasta
  encontrarlo (los comodines no cuentan); se queda con todas y pierde el turno.
  Las cartas vuelan a su mano en el orden real en que salieron (la ultima es
  siempre la que trajo el color) y al terminar se abre una ventana con ese
  orden numerado. Quien la jugo ve las caras; los demas, solo dorsos.
- **Tira un color**: tiras ademas todas las cartas de ese color de tu mano;
  quedan debajo de esta carta.
- **Salta a todos**: vuelves a jugar.
- **Regla de Piedad**: con 30 o mas cartas en mano quedas eliminado al instante.

### Tiempo por turno

Cada decision (jugar, robar, pasar, elegir color, elegir con quien
intercambiar o elegir color en la ruleta) tiene un limite configurable: sin
limite, 15, 30 (por defecto) o 60 segundos. El plazo se renueva cuando
cambia quien debe jugar o cuando ese jugador hace una accion de turno y
sigue jugando (por ejemplo, despues de robar), y se corre con las pausas de
animacion. Si se agota:

- El jugador pierde el turno y roba **1 carta de castigo** (con chequeo de
  Piedad en Extremo).
- Si tenia un acumulado pendiente, roba el acumulado **mas** la carta de castigo.
- Si estaba eligiendo color tras un comodin, se le asigna su color mas
  frecuente; si debia intercambiar (7), no intercambia; si era victima de la
  ruleta, se elige un color al azar.

El servidor decide el vencimiento (un vigilante revisa cada segundo). En la
mesa se ve la cuenta regresiva junto al cartel de turno y un anillo alrededor
del avatar de quien juega; en los ultimos 10 s se pone en rojo y, si es tu
turno, suenan tics en los ultimos 5 s. Cuando empieza tu turno suena un
timbre, aparece el cartel "Tu turno!", vibra el movil y, si la pestana esta
en segundo plano, parpadea el titulo.

### Sonido

Web Audio reproduce la musica y los 25 efectos locales de edu-avalancha.
Cada pantalla tiene sus pistas y al entrar suena una distinta de la ultima
(se recuerda en el navegador): la portada alterna portada_b y portada_c,
la sala de espera alterna sala y sala_b, la mesa rota entre mesa, mesa_d,
mesa_f, mesa_g, mesa_h y mesa_i, y el ultimo minuto entre urgente,
urgente_b y urgente_c. Los efectos y la musica se generaron con los
scripts de tools/sonidos (sintesis por codigo y ACE-Step). Las pistas
arcade (portada_c, mesa_h, mesa_i, urgente_c: electro rapido de 132 a
172 bpm con melodia chiptune original) salen de
`tools/sonidos/gen_arcade.py` como bucles exactos y se codifican con
`tools/sonidos/codificar_bucle.sh`. En los ultimos cinco segundos de tu turno
la musica acelera y suena un tic por segundo. Se conserva el aviso de chat
sintetizado de UNOX. Los efectos de robo y fin se sincronizan con la mesa.

Los botones de nota musical y altavoz de la barra superior (tambien en la
pantalla de inicio) apagan o encienden la musica y los efectos por separado;
la preferencia se guarda en el navegador. Por las reglas de los navegadores,
la musica empieza con el primer toque o tecla en la pagina.

### Chat

Boton de chat en la barra superior, con contador de no leidos y vista previa
del ultimo mensaje cuando el panel esta cerrado. Mensajes de hasta 200
caracteres, selector de emojis y una fila de reacciones rapidas que se envian
con un toque (los mensajes de solo emojis se muestran grandes). Llegan a
todos por SSE (evento `chat`), se guardan en la base y al entrar o
reconectar se recibe el historial (ultimos 50). Limite anti-spam: rafagas de
5 mensajes, luego 1 por segundo.

### Ayuda y texto de las cartas

El boton **?** de la barra superior (tambien en la pantalla de inicio, o la
tecla `?`) abre la ayuda: cada carta con su dibujo, que hace y en que modo
existe (pestanas Todas / Clasico / Extremo; en una partida abre en el modo de
la mesa), las reglas clave y los atajos de teclado.

En tu turno, al pasar el puntero (o enfocar con el teclado) una carta de tu
mano aparece un texto con lo que hara si la juegas, con los nombres reales:
"Bob pierde el turno; despues juega Cami", "Apilas +4: el acumulado sube a
+10 y Bob debe robarlo o seguir apilando", "Descartas ademas 3 cartas Rojo",
"Es tu ultima carta: al jugarla ganas la partida!". En las cartas que no se
pueden jugar explica por que (color o numero distinto, acumulado pendiente).
En el movil se ve manteniendo pulsada la carta; esa pulsacion no la juega.

### Avatares

Pulsando tu nombre en la barra superior eliges un icono (18 animales y
personajes) y un color (10). El cambio se guarda al instante, todos lo ven
por SSE en el lobby, la mesa y el chat, y se recuerda para tus proximas
salas. Por defecto el avatar es la inicial del nombre con el color del
asiento; los bots conservan el suyo.

Al entrar con un enlace de invitacion (`/?code=`) el dialogo muestra la
sala (quien la creo, el modo, cuantos hay y sus avatares) y deja elegir
nombre, icono y color con vista previa antes de entrar; se aplica al
unirse y queda recordado. Si la partida ya empezo o la sala esta llena,
avisa que entras a mirar.

### Celular

Si tu mano no cabe en una fila sin taparse de mas, se reparte en varias
filas parejas que se solapan dejando ver la esquina con el numero de cada
carta: nunca hay que desplazarla de costado. Con muchas cartas se achican
un poco para que la mano no pase de un tercio de la pantalla. En pantallas
angostas la barra de partida, el cartel de turno y tu panel se compactan
para no taparse.

### Reglas opcionales (cualquier modo, apagadas por defecto)

Se activan al crear la sala o en el lobby:

- **7 intercambia**: al jugar un 7 intercambias tu mano completa con quien elijas.
- **0 rota**: al jugar un 0 todas las manos pasan al siguiente jugador en el
  sentido de giro.
- **Ganar con carta especial**: permite terminar la mano con una carta de
  accion o un comodin. Apagada (por defecto), la ultima carta debe ser un
  numero: una especial que te dejaria sin cartas (incluido Descartar todo
  cuando vacia la mano) no se puede jugar; hay que robar o jugar otra antes.
  El texto de la carta avisa el motivo y advierte cuando te quedaria solo
  una especial.

Con la regla apagada, el 7 y el 0 son numeros comunes.

### Salas grandes y espectadores

- La capacidad (2 a 12) se elige al crear la sala o en el lobby; no se
  puede bajar por debajo de los jugadores ya sentados.
- Con 6 o mas rivales la mesa reparte los asientos sobre un arco calculado
  (en PC un arco ancho arriba; en el telefono una elipse que baja por los
  costados) con tarjetas compactas.
- Si la sala esta llena o en juego, unirse lleva a mirar la partida: el
  tablero llega por SSE igual que a los jugadores pero sin mano propia, sin
  botones y con el chat en solo lectura. Si se libera un lugar en el lobby,
  aparece el boton **Unirme**.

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
- La mano se reacomoda con transiciones suaves (FLIP).
- Respeta `prefers-reduced-motion` y nunca bloquea el scroll tactil.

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
`out_of_turn_penalty`, `rule_7_swap`, `rule_0_rotate`, `turn_timer_seconds`,
`special_win`, `max_players`),
`players`, `games` (estado JSON, `version`, `remaining_ms`, `clock_ref_ms`,
`paused_until`), `game_events` (historial) y `chat_messages`; `players`
guarda ademas el avatar (`avatar_icon`, `avatar_color`).
Migraciones en `internal/store/migrations/` (`001_init.sql` a
`007_table_theme.sql`); una base de una version anterior se actualiza sola sin
perder datos.

## Estructura

```
cmd/avalancha/          arranque: flags, apagado ordenado
internal/engine/        reglas puras, mazos, bots, reloj + tests
internal/store/         SQLite, migraciones embebidas, repositorios + tests
internal/view/          modelos de vista
internal/web/           handlers htmx, sesiones, SSE, bots, reloj + tests
web/templates/          html/template (home, sala, mesa, cartas, configuracion)
web/static/             app.css, app.js, anim.js, sound.js, live.js, help.js, htmx.min.js, sse.js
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

## Desplegar en Render (gratis)

El repositorio incluye `Dockerfile` y `render.yaml`.

1. Crea una cuenta en https://render.com (no pide tarjeta).
2. New > Web Service > Public Git Repository y pega
   `https://github.com/AMDEVDESIGN/avalancha`.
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
| `internal/engine` | 100 | 97.8% | mazos de 108 y 176, acumulacion en ambos modos (incluida Reversa +8), Piedad a 30, reglas opcionales 7/0 y ganar con especial en ambos modos, partidas de 12, ruleta, descartar todo, salta a todos, robo obligatorio, ULTIMA (pre-declarar solo con carta jugable) y acusacion, castigo por precoz, reloj y pausa, fin por tiempo y empates, tiempo por turno en cada fase |
| `internal/store` | 37 | 79.4% | migraciones (incluida la de v1 a v2), WAL, restricciones, transacciones, concurrencia (20 escrituras simultaneas), chat, tiempo por turno, avatares, ganar con especial, capacidad de 2 a 12 y diseno de mesa |
| `internal/web` | 66 | 82.6% | flujo de salas, permisos, CSRF, SSE, partidas completas por HTTP en ambos modos, reloj con tiempo falso, fuera de turno, metadatos de animacion, que no se filtren cartas ajenas, turno vencido por el vigilante, chat por HTTP y SSE, limite anti-spam, ayuda, texto de cada carta segun la jugada, avatares (endpoint, recordado al crear o unirse), capacidad y regla especial por formulario, salas de 12 con arco de asientos y espectadores (redireccion, SSE sin mano, chat de solo lectura, sin permisos de accion), inicio con tarjetas de modo y jugar contra bots, mesa animada (sentido del anillo y asiento de quien juega), boton ULTIMA solo con carta jugable, disenos de mesa (solo el anfitrion, en espera y en partida) y cartas oscuras de Extremo |

Ademas, el motor simula cientos de partidas completas solo con bots en cada
modo (con y sin reloj) y verifica invariantes tras cada accion: total de cartas
constante, IDs unicos, nadie vivo por encima del limite y toda partida termina.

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
Version 4: reglas opcionales 7 intercambia / 0 rota (apagadas por defecto,
en cualquier modo), mesa radial verde con anillo y flechas de sentido, rivales
en arco con avatar e historial en panel desplegable.
Version 3: mazo Extremo de 176 (numeros 0-10 y Reversa +8), nueva identidad
de cartas (cantos oscuros, cristal hexagonal, esquinas dobles) y animaciones
realistas de cartas.
Version 5: tiempo por turno con castigo de 1 carta, aviso de turno, musica
ambiente y efectos sintetizados (barajado al repartir) y chat en vivo con
emojis.
Version 13: interfaz renovada: barra de la sala con chip de codigo (copia o
comparte el enlace), menu unico (sonido, diseno de mesa, avatar, invitar,
ayuda y salir), chat con pestanas de emojis y boton de enviar, sala de
espera con jugadores arriba y barra fija de acciones, hojas inferiores con
asa en el movil y cartel de turno que ya no tapa a los rivales.
Version 12: identidad de cartas "Cumbre" (cielo con nieve y cordillera
nevada, cristal de hielo facetado, comodines con aurora y Extremo con
ventisca).

Estandar de codigo: todo el codigo, comentarios, mensajes y textos de la
interfaz estan en ASCII puro de 7 bits (sin tildes ni enes). Los emojis del
chat se escriben con escapes (`\U0001F602`, `&#x1F60A;`); los mensajes de
los jugadores si admiten UTF-8.

## Mesa animada

La mesa integra los sectores y efectos de edu-avalancha (7449076) sobre
UNOX. El tema Pano muestra el remolino. Aurora, Nebulosa y Eclipse
conservan sus fondos. Los cuatro usan los sectores por jugador, el reparto
y las animaciones de robo, eliminacion y victoria.

Los efectos se sirven desde web/static, incluida la licencia de Three.js
en vendor. Se cargan al entrar en una partida. Sin WebGPU o WebGL2 se
mantienen los vuelos de cartas y el fondo estatico. La preferencia de
movimiento reducido del sistema desactiva los vuelos y las particulas.
El control de sonido de la sala tambien silencia los efectos de mesa.

## Munecos de la mesa

Cada jugador tiene un muneco (idea y dibujo tomados de MeriendaX) que pasea
por el pano, entre los asientos y el pozo. Viste el color del avatar de su jugador y engorda con la cantidad
de cartas que tiene en la mano: flaco con una o dos, redondo con muchas y,
pasadas las 26, con dorsos de carta girando alrededor como satelites.

Solo usan lo que todos ven en la mesa (la cantidad de cartas de cada
asiento y el historial). Nunca muestran ni sugieren cartas ocultas: las
cartas que vuelan son dorsos. Cada uno lleva su nombre debajo de los pies
(el tuyo en amarillo) y se presenta al empezar la partida. Reaccionan a lo
que pasa: celebran al jugar, quedan sepultados bajo una lluvia de cartas
cuando se llevan un acumulado (el que se lo mando se burla con nombre y la
victima se enoja y a veces le devuelve una carta), tropiezan al ser
salteados, todos dan media vuelta con una reversa, gritan ULTIMA, se tiran
cartas al acusar y el ganador baila con corona mientras los demas aplauden
(alguno pide revancha). El eliminado hace un berrinche, salta y rompe la
mesa de un golpe: el pano se agrieta, vuelan astillas y la mesa tiembla; a
los pocos segundos otro muneco la arregla y las grietas se cierran solas.
Entre ellos charlan, se pelean a los cartazos y se burlan del mas gordo o
avisan cuando a alguien le quedan pocas cartas (solo con la cantidad de
cartas, que todos ven).

Tocar a un muneco le tira una carta, arrastrarlo lo levanta y al soltarlo
cae sobre el pano; con el mouse, moverlo encima le hace cosquillas. Todo
pasa en vivo y todos ven lo mismo: los munecos estan en el mismo lugar de
la mesa en cada pantalla, dicen las mismas frases y, si alguien toca,
levanta o suelta un muneco, el resto lo ve al instante (con su nombre en la
queja del muneco). Los espectadores miran pero no tocan. Van
debajo de asientos, pozo e indicadores, asi nunca tapan nada que haga falta
para jugar. El interruptor "Munecos" del menu los oculta (queda guardado en
el dispositivo). Con movimiento reducido quedan quietos frente a su asiento.

## Identidad visual

- **Cartas** con indices dobles, 6 y 9 subrayados y una forma por color.
  Los numeros y las acciones van sobre un panel inclinado. Los robos
  combinan un abanico y su valor. El comodin lleva una estrella de cuatro
  colores. El logotipo UNOX aparece en el dorso, el inicio y la sala.
- **Clasico** usa marco y panel claros. **Extremo** usa marco oscuro,
  diagonales y simbolos claros. Los dos modos comparten los mismos controles.
- **Inicio**: cielo violeta con estrellas y un planeta, logo con la X
  en amarillo, "Elige tu modo" con dos tarjetas grandes (Clasico azul
  y Extremo rojo con rayos, cada una con un abanico de cartas de muestra),
  boton amarillo **Crear sala**, boton violeta **Unirme con codigo** (abre
  un dialogo; con un enlace `/?code=` se abre solo) y **Jugar contra bots**,
  que crea la sala con 3 bots y empieza al instante. El resto de la
  configuracion esta en "Mas opciones de la sala".
- **Sala**: barra superior y sala de espera con el mismo cielo violeta; la
  mesa conserva el pano verde.
- **Mesa animada** (v10): un cometa con estela recorre el anillo del pano en
  el sentido de la ronda (horario o antihorario); con una Reversa el anillo
  se da vuelta y las flechas del centro fluyen hacia el nuevo sentido. El
  asiento de quien juega pasa al frente y su avatar se agranda con un pulso
  de luz.
- **Disenos de mesa** (v11): el anfitrion elige el pano en la sala de espera
  o durante la partida (selector "Mesa"): **Pano** (verde), **Aurora**
  (noche azul con bandas de aurora), **Nebulosa** (violeta con nubes y
  estrellas) o **Eclipse** (casi negro con una corona dorada alrededor del
  mazo). Todos lo ven al instante.
