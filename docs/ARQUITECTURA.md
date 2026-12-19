# Avalancha - Arquitectura y contratos

Juego de cartas de descarte, original, multijugador en tiempo real.
Todo el codigo, comentarios, logs y mensajes: ASCII puro de 7 bits.

## Estructura de carpetas

```
avalancha/
  go.mod                      modulo "avalancha"
  cmd/avalancha/main.go       arranque: flags, store.Open, web.NewServer, http.ListenAndServe   [http-htmx]
  internal/engine/            reglas puras, sin SQL/HTTP                                         [game-engine]
    types.go                  CONTRATO (arquitecto)
  internal/store/             SQLite WAL + migraciones embebidas + repositorios                  [db-architect]
    store.go                  CONTRATO (arquitecto)
    migrations/*.sql
  internal/view/view.go       CONTRATO de modelos de vista (arquitecto)
  internal/web/               handlers net/http, sesiones, hub SSE, runner de bots, render      [http-htmx]
  web/                        paquete "assets": //go:embed templates static                     [ui-responsive]
    assets.go
    templates/*.html          html/template
    static/app.css, htmx.min.js (2.0.4), sse.js (htmx-ext-sse 2.2.2)
  docs/ARQUITECTURA.md
```

Flujo de capas: `web` -> (`engine`, `store`, `view`, `assets`). `engine` y `store`
no se importan entre si. `view` no importa nada del proyecto.

## Driver SQLite

`modernc.org/sqlite`: SQLite traducido a Go puro, sin CGO. Compila igual en
Windows, Linux y macOS sin gcc/MinGW y permite compilacion cruzada
(`GOOS=windows go build`). Costo: algo mas lento que mattn/go-sqlite3, irrelevante
para este volumen.

DSN (ruta sin prefijo `file:` para tolerar rutas de Windows): `<path>?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate`.
`db.SetMaxOpenConns(1)`: un unico escritor serializa las transacciones, sin SQLITE_BUSY.
Consecuencia: dentro de la MutateFunc de UpdateGame NO se puede llamar al store (deadlock).

## Mazo (164 cartas)

| Carta | Tipo | Por color | Total |
|---|---|---|---|
| Numeros 0-9 | color | 2 de cada numero | 80 |
| Salto (skip) | color | 3 | 12 |
| Reversa (reverse) | color | 3 | 12 |
| +2 (draw2) | color | 2 | 8 |
| +4 (draw4) | color | 2 | 8 |
| Salta a todos (skip_all) | color | 2 | 8 |
| Descartar todo (discard_all) | color | 3 | 12 |
| Reversa +4 (reverse_draw4) | comodin | - | 8 |
| +6 (draw6) | comodin | - | 4 |
| +10 (draw10) | comodin | - | 4 |
| Ruleta de color (color_roulette) | comodin | - | 8 |

Valores de robo: draw2=2, draw4=4, reverse_draw4=4, draw6=6, draw10=10.

## Reglas (fuente de verdad para engine/)

1. **Inicio**: 2-6 jugadores, 7 cartas, Turn=0, Direction=+1. La carta inicial
   debe ser numero (si no, se mete al fondo del mazo y se voltea otra).
   CurrentColor = color de la inicial.
2. **Jugada normal** (sin acumulado): legal si es comodin, o mismo color que
   CurrentColor, o mismo numero (numero vs numero), o mismo Kind (no numero).
3. **Comodin** (no ruleta): tras jugarlo Phase=choose_color con el mismo Actor;
   ActChooseColor fija CurrentColor y recien entonces avanza el turno.
4. **Acumulacion**: con PendingDraw>0 solo son legales cartas de robo con
   DrawValue >= StackMin (sin importar color). Al apilar: PendingDraw += valor,
   StackMin = valor. ActDraw con acumulado = roba PendingDraw de a una, pierde
   turno, PendingDraw=StackMin=0. Reversa +4 invierte el sentido y el acumulado
   va al siguiente en el nuevo sentido. Una carta de robo con color fija
   CurrentColor a su color; la de comodin pasa por choose_color.
5. **Salto**: salta al siguiente vivo. **Reversa**: invierte; con 2 vivos actua
   como salto (el mismo jugador vuelve a jugar). **Salta a todos**: el mismo
   jugador vuelve a jugar (DrewThisTurn=false).
6. **Descartar todo**: ademas de la carta jugada, se descartan todas las demas
   cartas de ese color de la mano (no comodines). Se insertan bajo el tope;
   el tope sigue siendo la carta Descartar todo. Sin efectos de las descartadas.
7. **7**: si al jugador le quedan cartas, Phase=choose_swap; ActChooseSwap
   intercambia manos completas con Target (vivo, distinto) y avanza turno.
8. **0**: si al jugador le quedan cartas, cada jugador vivo pasa su mano al
   siguiente vivo en el sentido actual. Luego avanza turno.
9. **Ruleta de color**: tras jugarla, Phase=roulette, RouletteSeat = siguiente
   vivo. Esa persona hace ActChooseColor; revela cartas del mazo de a una
   llevandolas a su mano hasta que aparece una con ese color (los comodines no
   cuentan); CurrentColor = color elegido; pierde el turno (el turno pasa al
   siguiente despues de ella). Game.LastReveal guarda la tirada (asiento,
   color, cartas en orden, Found, Mercy, AtMs). La vista arma Table.Reveal: la
   victima recibe caras e IDs en orden (anim.js los usa para volar en ese
   orden, la ultima siempre al final); los demas y espectadores solo dorsos.
   ruleta.js abre la ventana una vez por tirada (sessionStorage) cuando
   terminan los robos.
10. **Robo normal**: ActDraw sin acumulado roba una carta en ambos modos.
    Si hay jugada legal, DrewThisTurn=true y puede jugar o hacer ActPass.
    Si no hay jugada o no se puede robar, se emite EvPass y avanza el turno.
11. **Mazo vacio**: se rebaraja el descarte excepto el tope (EvReshuffle).
12. **Regla de Piedad**: al llegar a MercyLimit (25) cartas en mano el jugador
    queda eliminado al instante (se corta su robo). Sus cartas van al fondo del
    mazo. Si era el Actor, el turno pasa al siguiente vivo, Phase=play, se
    limpia el acumulado. Si queda 1 vivo, gana.
13. **ULTIMA**: ActCallLast valido con 1 carta (cualquier momento, aunque no
    sea su turno) o con 2 cartas siendo Actor en PhasePlay con al menos
    una carta jugable (pre-declara, `CanPreCall`; el bot y el boton usan lo
    mismo).
    Al jugar y quedar con 1 carta sin CalledLast -> Vulnerable=true.
    ActAccuse(Target) por cualquier vivo != Target: si Target.Vulnerable roba
    AccusePenal (2) (con chequeo de Piedad) y Vulnerable=false; si no,
    ErrNotVuln. Robar cartas, intercambios (7) y rotaciones (0) limpian
    CalledLast y Vulnerable de los afectados.
14. **Victoria**: el primero en quedarse sin cartas (se chequea apenas juega,
    antes de cualquier efecto o fase) o el ultimo vivo. Phase=finished, Winner.
15. **Bots** (`BotNext`), prioridad: (a) un bot Vulnerable canta ULTIMA;
    (b) si el Actor es bot: si hay otro jugador Vulnerable, lo acusa; si tiene 2
    cartas en PhasePlay sin cantar, canta; si no, su accion de fase:
    choose_color/roulette -> color mas frecuente en su mano; choose_swap ->
    rival vivo con menos cartas; play -> con acumulado apila la carta de robo
    legal de menor valor o roba; sin acumulado juega una legal (prefiere
    color/numero, luego acciones, comodines al final), si no hay roba, y si ya
    robo y no puede, pasa.

## Persistencia (tablas minimas)

`sessions`, `rooms`, `players`, `games`, `game_events` (ver migrations/001_init.sql).
El estado de la partida es `games.state_json` (engine.Game serializado) con
`games.version`. Cada accion: `Store.UpdateGame` abre BEGIN IMMEDIATE, lee el
estado, la web deserializa, llama `engine.Apply`, serializa, y el store guarda
estado + version+1 + eventos en la misma transaccion. Error -> rollback.

## HTTP + htmx (contrato web <-> plantillas)

Cookie `avs` HttpOnly, SameSite=Lax, Path=/, token aleatorio 32 bytes
(base64url); en BD solo sha256 hex. POST con chequeo de Origin/Host.

| Metodo y ruta | Form | Quien | Respuesta |
|---|---|---|---|
| GET `/` | `?code=` | todos | pagina `home` |
| POST `/rooms` | `name` | todos | HX-Redirect `/r/{code}` |
| POST `/join` | `name`, `code`, [`av`=1, `icon`, `color`] | todos | HX-Redirect `/r/{code}`; con `av`=1 aplica y recuerda el avatar elegido (si no, el recordado) |
| GET `/r/{code}` | | miembro | pagina `room` (no miembro -> 303 a `/?code=`) |
| GET `/r/{code}/events` | | miembro | SSE |
| POST `/r/{code}/bots` | | host, lobby | fragmento `board` |
| POST `/r/{code}/start` | | host | fragmento `board` |
| POST `/r/{code}/rematch` | | host, partida terminada | fragmento `board` |
| POST `/r/{code}/play` | `card` | actor | fragmento `board` |
| POST `/r/{code}/color` | `color` | actor (choose_color o roulette) | fragmento `board` |
| POST `/r/{code}/swap` | `target` | actor (choose_swap) | fragmento `board` |
| POST `/r/{code}/draw` | | actor | fragmento `board` |
| POST `/r/{code}/pass` | | actor | fragmento `board` |
| POST `/r/{code}/call` | | jugador | fragmento `board` |
| POST `/r/{code}/accuse` | `target` | jugador | fragmento `board` |
| POST `/r/{code}/chat` | `text` | jugador | 204 (el mensaje llega por SSE) o `flash` |
| POST `/r/{code}/avatar` | `icon`, `color` | jugador | v6: 204 (el cambio llega por SSE) o `flash` |
| POST `/r/{code}/muneco` | `a`, `s`, `p`, `r`, `c` | jugador | 204 (llega a todos por SSE, evento `muneco`) o 400 |
| GET `/static/*` | | todos | embebidos |

Errores de accion: HTTP 200 con `HX-Retarget: #flash` y `HX-Reswap: innerHTML`,
cuerpo = plantilla `flash` (dato: string). Los botones de accion usan
`hx-post`, `hx-target="#board"`, `hx-swap="innerHTML"`.

### Plantillas (nombres exactos, `{{define "..."}}`)

| Nombre | Dato | Uso |
|---|---|---|
| `home` | `view.Home` | pagina completa |
| `room` | `view.RoomPage` | pagina completa; contiene `#flash` y `#board` con SSE |
| `board` | `view.Board` | contenido de `#board`: llama a `lobby` o `table` |
| `lobby` | `*view.Lobby` | sala de espera |
| `table` | `*view.Table` | mesa, incluye modales segun flags |
| `flash` | `string` | mensaje de error |
| `chatmsgs` | `view.ChatBatch` | v5: mensajes del chat, un `<li>` por mensaje |
| `chat`, `soundtools`, `hourglass` | varios | v5: panel de chat, botones de sonido, icono |
| `help`, `helpbtn` | `view.Help` / - | v6: dialogo de ayuda y su boton |
| `avatarpick` | `view.AvatarPicker` | v6: dialogo del avatar propio |
| `avatarfields` | `view.AvatarPicker` | iconos y colores (dialogo del avatar y dialogo de unirse) |
| `avtxt` | `view.Seat`, `view.LobbyPlayer`, `view.ChatMessage` | v6: contenido de un avatar (emoji o inicial) |

### SSE

`GET /r/{code}/events` con `Content-Type: text/event-stream`. Al conectar envia
un `board` inicial; luego, cada vez que el hub de la sala notifica un cambio,
renderiza `board` PERSONALIZADO para ese jugador y lo emite como:

```
event: board
data: <linea 1 del html>
data: <linea 2 del html>

```

(cada linea del HTML en su propio `data:`). Comentario `: ping` cada 20 s.
En la pagina `room`:

```html
<div id="flash" role="alert" aria-live="assertive"></div>
<div id="board" hx-ext="sse" sse-connect="/r/CODE/events" sse-swap="board">...</div>
```

El hub solo envia una senal "cambio" por sala; cada suscriptor renderiza su
propia vista, por lo que nunca se serializa la mano de otro jugador.

## v2: modos, reloj y castigo por precoz (fuente de verdad)

Esta seccion PREVALECE sobre las anteriores donde se contradigan.

### Modos (`rooms.game_mode`, `engine.Mode`)

Etiquetas de UI: `classic` = "Clasico", `no_mercy` = "Extremo".

**classic** - mazo de 108:

| Carta | Tipo | Por color | Total |
|---|---|---|---|
| 0 | color | 1 | 4 |
| 1-9 | color | 2 de cada | 72 |
| Salto | color | 2 | 8 |
| Reversa | color | 2 | 8 |
| +2 (draw2) | color | 2 | 8 |
| Comodin (wild) | comodin | - | 4 |
| Comodin +4 (wild_draw4) | comodin | - | 4 |

- Sin regla de Piedad (MercyLimit() = 0), sin efectos de 7 y 0 (son numeros comunes).
- Stacking LIBRE: con PendingDraw > 0 es legal CUALQUIER carta de robo
  (draw2 o wild_draw4) sin importar valor ni color. StackMin no se usa (0).
- Robo: ActDraw sin acumulado roba UNA carta. Sin jugada pasa automaticamente.
  Si hay jugada, puede jugar o pasar. Con acumulado: roba todo y pierde turno.
- Reversa con 2 vivos = salto. ULTIMA/acusar igual que en no_mercy.
- Comodines (wild, wild_draw4) pasan por choose_color.

**no_mercy** - todo lo de las secciones anteriores, con estos cambios:
- Piedad a **30** cartas (`MercyLimitNoMercy`), en cualquier robo: normal,
  acumulado, ruleta, acusacion o castigo por precoz.
- Stacking ESTRICTO: carta de robo con DrawValue >= StackMin (igual que antes).

### Castigo por precoz (`rooms.out_of_turn_penalty`, default true)

ActPlay de un asiento vivo que NO es el Actor (cualquier fase en curso), con
carta propia: si `Game.OutOfTurnPenalty`, la carta NO se juega (queda en la
mano), el jugador roba `OutOfTurnPenal` (2) con chequeo de Piedad en no_mercy,
se emite `EvOutOfTurn` con texto "X tiro fuera de turno! Carta devuelta y +2
cartas de castigo", y Apply devuelve nil. Si la opcion esta apagada:
`ErrNotYourTurn` como antes. Carta ajena: `ErrCardNotOwned` siempre. Los bots
nunca tiran fuera de turno.

### Reloj de partida (`rooms.match_timer_minutes`: 0, 5, 10, 15, 20; default 15)

- El estado vive en `Game.Clock` (engine) y se espeja en `games.remaining_ms`
  (NULL sin reloj), `games.clock_ref_ms`, `games.paused_until` (unix ms).
- `Tick(now)`: descuenta `now - max(RefMs, PausedUntilMs)` si es positivo;
  `RefMs = now`. Si `RemainingMs <= 0` y la partida sigue: termina por tiempo.
- Pausa por animacion: toda accion que hace robar 2 o mas cartas a un jugador
  (acumulado, ruleta, acusacion, castigo por
  precoz) suma `min(n * 350, 6000)` ms: `PausedUntilMs = max(PausedUntilMs,
  RefMs) + pausa`, y deja `LastDraw{Seat, Count, StartMs, UntilMs}` para la
  animacion del cliente. Si en una accion roban varios jugadores (no deberia),
  se suma todo y LastDraw apunta al ultimo.
- Fin por tiempo: gana el vivo con menos cartas; desempate por menor suma de
  `Points()`; si sigue el empate, todos ellos son ganadores (`Winners`,
  `Winner = Winners[0]`). Eventos `EvTimeUp` ("Se acabo el tiempo") y `EvWin`.
  `EndReason = EndTimeUp`.
- Puntos: numero = su valor; accion con color = 20; comodin = 50.
- La web: en cada mutacion llama `g.Tick(now)` y, si eso termino la partida,
  guarda ese resultado (exito) y responde con el board (y flash "Se acabo el
  tiempo"); si no, `Apply`. Un vigilante (goroutine, cada 1 s) usa
  `ListTimedGames` y, si `RemainingMs(now) <= 0`, hace UpdateGame con solo Tick.
- Los bots esperan `max(BotDelay, PausedUntilMs - now)` antes de actuar.
- Cliente: el board lleva `data-remaining-ms`, `data-paused-until`,
  `data-server-now`; `app.js` interpola la cuenta regresiva (corrigiendo el
  desfase con server-now) y la muestra congelada con indicador mientras
  `now < paused-until`. El servidor decide el fin.

### Endpoints nuevos o cambiados

| Metodo y ruta | Form | Quien |
|---|---|---|
| POST `/rooms` | `name`, `mode`, `timer`, `penalty` (checkbox "1") | todos |
| POST `/r/{code}/config` | `mode`, `timer`, `penalty` | host, sala lobby o finished |
| POST `/r/{code}/play` | `card` | cualquier jugador (fuera de turno -> castigo si la sala lo activa) |

## v3: mazo Extremo de 176 y metadatos de animacion (fuente de verdad)

Esta seccion PREVALECE sobre las anteriores donde se contradigan. No agrega
mecanicas nuevas: solo cartas que reutilizan reglas existentes.

### Mazo no_mercy (176 cartas)

| Carta | Tipo | Por color | Total |
|---|---|---|---|
| Numeros 0-10 | color | 2 de cada numero | 88 |
| Salto (skip) | color | 3 | 12 |
| Reversa (reverse) | color | 3 | 12 |
| +2 (draw2) | color | 2 | 8 |
| +4 (draw4) | color | 2 | 8 |
| Salta a todos (skip_all) | color | 2 | 8 |
| Descartar todo (discard_all) | color | 3 | 12 |
| Reversa +4 (reverse_draw4) | comodin | - | 8 |
| +6 (draw6) | comodin | - | 4 |
| Reversa +8 (reverse_draw8) | comodin | - | 4 |
| +10 (draw10) | comodin | - | 4 |
| Ruleta de color (color_roulette) | comodin | - | 8 |

- El **10** es un numero comun (solo en no_mercy): se juega sobre 10 o mismo
  color, vale 10 puntos, sin efecto. 7 y 0 conservan sus reglas.
- **Reversa +8** se comporta exactamente como Reversa +4 pero con valor de
  robo 8 (stacking estricto: entre +6 y +10; sobre ella solo +8 o +10), pasa
  por choose_color y vale 50 puntos.
- La carta comodin "de caras" de la referencia queda FUERA del mazo hasta que
  se defina su regla.
- classic no cambia (108 cartas, numeros 0-9).
- 6 y 9 se muestran SIEMPRE subrayados (el 10 no).

### Metadatos de animacion

- El engine limpia `LastPlay` y `LastPenalty` al inicio de cada Apply exitoso
  y los vuelve a llenar si la accion jugo una carta (Seat, CardID del tope,
  ExtraIDs de Descartar todo, AtMs = Clock.RefMs) o fue un castigo por precoz
  (Seat, CardID devuelta, AtMs). `LastDraw` mantiene su semantica (el cliente
  usa UntilMs). Una mutacion de solo Tick no toca nada de esto.
- La web construye `view.Anim` con esos datos y `games.version`; el CardID de
  un castigo solo se expone al propio castigado (`OOTIsMe`).
- El board lleva `<div id="anim-meta" hidden data-version data-play-seat
  data-play-me data-play-card data-play-extra data-play-fresh data-oot-seat
  data-oot-me data-oot-card data-paused-until data-draw-seat data-draw-count
  data-draw-per-card-ms data-draw-left-ms data-draw-delay-ms>`.
- Los rivales y el mazo llevan anclas para trayectorias: `data-seat="N"` en
  cada chip de rival, `data-seat` del propio en la mano, `#deck` en el mazo y
  `#discard-top` en el tope.
- Cliente (`web/static/anim.js`, sin dependencias): antes de cada swap de
  `#board` (POST o SSE) guarda los rectangulos (getBoundingClientRect) de
  cartas de la mano (`data-card`), del tope y de los chips; despues del swap
  aplica FLIP: carta jugada desde su origen (mano propia o chip del rival)
  al tope; cartas nuevas de la mano desde `#deck` con giro 3D (dorso ->
  cara); dorsos en cascada hacia el chip de un rival que roba; reacomodo
  suave de la mano; rebote amortiguado y rotacion leve estable (derivada del
  CardID) en el tope; sacudida + destello rojo en la carta devuelta por
  precoz. La cascada se reparte dentro de `paused_until` (el reloj no
  descuenta durante el vuelo). No repite animaciones de una version ya vista.
  Con `prefers-reduced-motion` no anima. Nunca bloquea el scroll tactil
  (sin preventDefault, capas con pointer-events: none).

### Notas de implementacion del cliente (v3)

- `anim.js` toma la foto previa en `htmx:beforeSwap` (POST) y en
  `htmx:sseBeforeMessage` (la extension SSE no dispara beforeSwap); mide y
  hace FLIP en `htmx:afterSwap` y lanza los vuelos en `htmx:afterSettle`,
  porque htmx 2 restaura `class`/`style` de los elementos con id al asentar.
  Por eso el angulo estable del tope (`(id*37 % 13) - 6`) va como `--tilt`
  en `.discard` y el ocultamiento durante el vuelo con `.discard.top-flying`.
- Un board de `#board` con la misma `data-version` que el actual no se aplica
  (el actor recibe la respuesta del POST y el eco SSE identicos).
- Mientras una carta vuela, su destino en la mano esta oculto y no es
  clicable (cientos de ms; un 0 que rota manos grandes anima 12 y muestra el
  resto directo).
- Los estaticos se sirven con `Cache-Control: max-age=3600`: al cambiar CSS o
  JS hay que subir el `?v=N` de `home.html` y `room.html`.

## v4: reglas opcionales 7/0 y mesa radial (fuente de verdad)

Prevalece sobre las secciones anteriores donde se contradigan.

### Reglas opcionales de sala (apagadas por defecto)

- `rooms.rule_7_swap` y `rooms.rule_0_rotate` (INTEGER 0/1, default 0).
  Formulario: `rule7` / `rule0` con valor "1" (checkbox) y hidden
  `rules_present=1` (ausente con rules_present = apagado; sin nada = default).
- Se aplican en CUALQUIER modo (son interruptores de la sala). Con la regla
  apagada, el 7 o el 0 es un numero comun sin efecto.
- `engine.Options.Rule7Swap/Rule0Rotate` -> `Game.House`. `Game.House == nil`
  (estado anterior a v4) conserva el comportamiento viejo: 7/0 activos en
  no_mercy e inactivos en classic. `Rule7Active()` / `Rule0Active()` deciden.
- Los bots respetan las reglas (sin fase choose_swap si la regla esta apagada).
- UI: la tarjeta de modo Extremo ya no dice "7 intercambia, 0 rota"; se
  muestran badges solo si estan activas (formulario, resumen de sala y barra
  de partida).

### Reloj y pausa

Sin cambios de regla: `paused_until` se extiende en todo robo de 2+ cartas
(acumulado, ruleta de color, acusacion, castigo
por precoz). Los tests deben cubrir explicitamente la ruleta de color.

### Mesa (UI)

Mesa circular/radial verde esmeralda con anillo y flechas de sentido de giro
alrededor del mazo y el descarte; rivales en arco alrededor de la mesa (chip
con avatar de iniciales, contador y barra hacia el limite); jugador propio
abajo; historial en un drawer colapsable. Diseno de cartas sin cambios.
Anclas de animacion obligatorias se mantienen: `li.opp[data-seat]`, `#deck`,
`#discard-top[data-top-card]`, `.hand[data-seat]`, `#anim-meta`.

## v5: tiempo por turno, sonido y chat

### Tiempo por turno (engine/turn.go)

- `rooms.turn_timer_seconds` IN (0, 15, 30, 60), default 30 (migracion 004).
  Formulario: `turn`. `engine.Options.TurnSeconds` -> `Game.TurnMs` y
  `Game.TurnDeadlineMs` (unix ms). `TurnMs == 0` (estados viejos) = apagado.
- `Apply` ajusta el plazo: plazo nuevo `max(RefMs, PausedUntilMs) + TurnMs` si
  cambio el Actor o si el Actor hizo una accion de turno (play, draw, pass,
  choose_color, choose_swap) y sigue siendolo; si no (acusar, cantar, precoz
  de otro), el plazo se corre lo que crecio la pausa de animacion.
- `ExpireTurn(rng)` (usa `Clock.RefMs`, llamar tras `Tick`): evento
  `turn_timeout`, el Actor roba `TurnTimeoutPenal` (1) y pierde el turno;
  con acumulado roba acumulado + 1; en choose_color se asigna su color mas
  frecuente; en choose_swap no intercambia; en roulette elige un color al
  azar y revela. Piedad aplica en todos los robos.
- Web: `mutation.mutateFunc` llama `ExpireTurn` despues de `Tick`; si vencio,
  guarda el castigo y NO aplica la accion pedida (`turnExpired`, flash "Se
  acabo el tiempo del turno"). El vigilante (`checkClocks`) recorre
  `ListPlayingGames` cada segundo, vence turnos y patea a los bots.
- Vista: `Table.TurnTimerOn/TurnMs/TurnLeftMs/TurnDeadlineMs`; alerta
  `turn_timeout`. `live.js` interpola la cuenta y pinta el anillo `--tp` en
  `.is-actor .seat-av`.

### Chat

- Tabla `chat_messages (id, room_id, player_id, seat, name, text, created_at)`,
  `text` 1..200 caracteres UTF-8. Store: `AddChatMessage`, `ListChatMessages`.
- `POST /r/{code}/chat`: miembro; texto saneado (sin controles ni bidi,
  espacios colapsados); cubeta de 5 mensajes que recupera 1 por segundo.
- SSE: un segundo hub (`Server.chat`) por sala. Al conectar se envia un
  evento `chat` con el historial (ultimos 50, aunque este vacio); luego solo
  los mensajes con ID mayor al ultimo enviado. Cada conexion renderiza su
  lista (marca `is-me`). El cliente descarta IDs repetidos.
- `sse-connect` paso de `#board` a `<body>`: `#board` (`sse-swap="board"`) y
  `#chat-list` (`sse-swap="chat"`, `hx-swap="beforeend"`) comparten la conexion.

### Sonido (web/static/sound.js)

Web Audio sintetizado, sin archivos. `window.AvSound.play(nombre)`:
`shuffle`, `turn`, `tick`, `timeout`, `chat`. Musica generativa con
programador adelantado 2 s. Preferencias en localStorage (`av-music`,
`av-sfx`); botones `[data-sound]`. `live.js` dispara `shuffle` cuando llega
una mesa con otro `data-game` (inicio o revancha) y `turn` cuando
`data-my-turn` pasa a true.

## v6: ayuda, texto de las cartas y avatares

### Ayuda (web/cardhelp.go, plantilla `help`)

- `helpData` (fijo): una entrada por tipo de carta con una carta de ejemplo,
  titulo, texto y `Modes` (`all`, `classic`, `no_mercy`, `house` para 7/0).
  Un test verifica que todo tipo de los dos mazos tenga su entrada.
- `<dialog id="help-dlg">` nativo en el inicio y en la sala; `help.js` lo
  abre con `showModal` (boton `[data-dlg-open]` o tecla `?`) y filtra por
  modo. Con un dialogo abierto `app.js` ignora los atajos de la mesa.

### Texto de la carta (`view.Card.Tip`)

- `buildTable` lo llena solo si el espectador es el Actor en `PhasePlay`
  (`cardTip`): efecto concreto con nombres (`engine.Game.NextAlive`,
  `PlayerName`), acumulado resultante, Descartar todo con su cuenta, aviso
  de ULTIMA con 2 cartas y victoria con la ultima. Si no es jugable,
  `blockedTip` da el motivo.
- La mano lo expone como `data-tip` y `aria-description`. `help.js` muestra
  `#card-tip` (fijo, fuera de `#board`) con hover o foco de teclado; en
  tactil con pulsacion larga de 450 ms, y el clic que la sigue se anula en
  fase de captura (no juega la carta).

### Avatares

- Migracion `005_avatars.sql`: `players.avatar_icon`, `players.avatar_color`
  (TEXT, claves ASCII de hasta 16, vacio = por defecto). Store:
  `SetPlayerAvatar(ctx, roomID, playerID, icon, color)` (otra sala o
  inexistente -> `ErrNotFound`).
- La web valida contra listas fijas (`avatarIcons` con emojis escapados,
  `avatarColors` -> clases CSS `.avc-<color>` que redefinen `--av-bg`).
  `view.Avatar{Icon, Color}` en `Seat`, `LobbyPlayer` y `ChatMessage`; los
  bots siempre con avatar vacio (conservan el suyo).
- `POST /r/{code}/avatar` guarda, deja la cookie `ava` ("icono.color") y
  notifica el hub de la sala. Al crear una sala o unirse se aplica el
  avatar de esa cookie al jugador nuevo.
- `buildBoard` lee `ListPlayers` tambien en partida para poner los avatares;
  el SSE del chat los resuelve por ID de jugador en cada envio.

## v7: ganar con especial, salas de hasta 12 y espectadores

### Ganar con carta especial (regla opcional, apagada por defecto)

- Migracion `006_special_capacity.sql`: `rooms.special_win` (0/1, default 0)
  y `rooms.max_players` (2..12, default 6). `store.RoomConfig` gana
  `SpecialWin` y `MaxPlayers`; `validateConfig` rechaza capacidades fuera
  de rango.
- Motor: `Options.SpecialWin`; el estado guarda `HouseRules.NoSpecialWin`
  (JSON `nsw`) negado a proposito para que un estado viejo (sin el campo)
  siga permitiendo ganar con especial como antes.
- `Game.SpecialLastBlocked(seat, c)`: con la regla apagada, una carta no
  numerica que vaciaria la mano (es la unica, o es Descartar todo y todas
  las demas comparten su color) no es jugable; `CanPlay` la rechaza, asi
  que bots, servidor y cliente respetan la regla sin casos aparte.
- `blockedTip` explica el bloqueo y `cardTip` advierte cuando jugar una
  carta dejaria como ultima una especial.
- Formulario: checkbox `special` (con `rules_present`, como 7/0).

### Capacidad (2 a 12)

- Formulario: `players` (entero 2..12, si no `msgBadCapacity`). En el lobby
  no se puede bajar por debajo de los jugadores sentados (`msgCapacityLow`).
- `handleJoin`, `handleAddBot` y `CanAddBot` usan `room.Config.MaxPlayers`;
  `engine.MaxPlayers = 12`.
- Mesa: con `crowdFrom` (6) o mas rivales, `placeCrowd` (web/seats.go) da a
  cada `view.Seat` un `Pos` con dos puntos del arco: `--dcos/--dsin` (PC,
  elipse ancha de 177 a 363 grados) y `--mcos/--msin` (telefono, elipse alta
  de 162 a 378 grados), a igual distancia sobre el arco. La plantilla los
  pone en estilo en linea y `.felt.is-crowd` en app.css elige cual usar y
  compacta las tarjetas.

### Espectadores

- `spectator` (build.go) es un `store.Player` con `Seat = -1`.
  `s.viewer()` devuelve el jugador de la sesion o `spectator` si no es
  miembro; lo usan `handleRoom` y `handleEvents` (SSE). Las acciones
  siguen usando `member()` y responden 403 a quien no es miembro.
- `GET /r/{code}` de un no miembro: lobby con lugar -> 303 a `/?code=`;
  lobby lleno o partida en juego -> pagina de espectador. `POST /join`
  con `ErrRoomFull` o `ErrRoomStarted` redirige (HX-Redirect) a la sala.
- `buildTable` con el espectador: todos los asientos van como rivales (sin
  `Me`, sin `Tip`, sin IDs de cartas), `Table.Spectator` oculta la mano,
  ULTIMA/acusar y la revancha; la sala muestra la etiqueta "Espectador" y
  el chat sin formulario. El lobby marca `Spectator` y `CanJoin`.

## v8: cartas planas, inicio espacial y jugar contra bots

- Cartas (app.css seccion 5, misma estructura de cardface): campo plano del
  color, medallon hexagonal con aro blanco (`--edge`) y fondo `--kd` (color
  oscurecido), textos blancos con contorno por text-shadow (`--o`, `--ol`).
- Inicio (home.html): `view.Home.ModeCards` (`modeCards` en build.go, orden
  Clasico y Extremo, cartas de muestra en `modeArt`) son radios
  `name="mode"` dentro del formulario de crear sala. `configfields` se
  dividio en `modefields` (selector compacto, sala de espera) y `configrest`
  (el inicio lo usa en "Mas opciones"). Unirse es un `<dialog id="join-dlg">`;
  con `/?code=` lleva `data-autoopen` y help.js lo abre al cargar.
- `POST /rooms` con `quick=bots`: `quickPlay` agrega `quickBots` (3) bots sin
  pasar la capacidad y llama a `beginGame`. `handleAddBot` y `startGame`
  usan los mismos helpers (`addBot`, `beginGame`), que devuelven un mensaje
  para el usuario o un error interno. Si algo falla la sala queda en espera.
- Tema: variables de :root violeta, siempre oscuro (`color-scheme: dark`);
  el pano de la mesa sigue verde.


## v9: nombres y dibujos de las cartas especiales del reglamento

- Nombres (`Card.Label` / `Card.Name` en engine/deck.go): Salta, Reversa,
  Toma 2, Toma 4, Salta a todos, Tira un color y los comodines Reversa toma
  4, Reversa toma 8 (propia de Avalancha), Toma 6, Toma 10 y Ruleta de
  color; en Clasico Comodin y Comodin toma 4. Nombre accesible: numeros
  "Rojo 7", accion "Toma 2 azul", comodines "Comodin toma 10".
- Emblemas SVG propios (cards.html, plantilla `icon`) con la idea del
  reglamento: circulo tachado (Salta), dos flechas diagonales (Reversa),
  flecha circular (Salta a todos), abanico de cartas (Tira un color), cuatro
  cartas (Toma 4), pilas de cartas de colores (Toma 6 y 10) y rueda de 4
  colores (Ruleta).
- Ayuda: textos propios de cada carta segun el reglamento y titulos de grupo
  (`view.HelpCard.Group`: numero, accion, comodin, reglas opcionales);
  help.js oculta un titulo cuando el filtro de modo deja su grupo vacio.
- Las reglas de juego no cambian: ya coincidian con el reglamento.


## v10: mesa animada

- Sentido de giro: `#felt-ring` lleva `dir-cw` o `dir-ccw` segun
  `Direction`. Su `::before` es una banda (borde de 6px recortado con
  `mask-composite: exclude`) con un `conic-gradient` que gira con la
  propiedad registrada `--flow` (`@property`, 0 a 360deg en 9 s): un cometa
  blanco con estela del color activo (`--cur`) y trazos que avanzan en el
  sentido de la ronda. En antihorario el anillo se espeja (`scaleX(-1)`) y,
  como lleva id, htmx asienta la clase anterior primero: el cambio de
  sentido se ve como un giro del anillo. Las flechas del centro tienen el
  trazo animado (`stroke-dashoffset`) hacia la punta.
- Continuidad: cada evento recrea el tablero; live.js (`syncFlow`) fija
  `--sync` en `.felt` (sin id) con un retardo negativo segun el reloj, asi
  el cometa sigue donde iba y todos los jugadores lo ven parejo.
- Quien juega: los asientos tienen id (`seat-N`, `me-seat`) para que el
  cambio de turno sea una transicion. El asiento activo pasa al frente
  (`z-index`, `scale` 1.06) y su avatar crece (`scale` 1.28, 1.2 con 6 o mas
  rivales) con un pulso de luz (`av-glow`); el asiento deja margen para no
  tapar el nombre. Se usa la propiedad `scale` y no `transform`, que ya
  ubica el asiento en el arco.
- Con `prefers-reduced-motion` no hay movimiento: queda el cometa quieto y
  el avatar agrandado.


## v11: cartas de dos estilos, minicartas y disenos de mesa

Inspirado en la parte grafica de otro proyecto basado en Avalancha, rehecho
con dibujos y estilos propios (sin el ovalo inclinado ni otras senas de un
juego comercial) y sin cambiar el stack.

- Cartas (app.css seccion 5): marco blanco (`--frame`) con canto oscuro
  (`--frame-edge`) y sombreado radial (`--sh-hi`, `--sh-lo`); paleta
  `--red-k #f53c3e`, `--blue-k #009fec`, `--green-k #42ad50`,
  `--yellow-k #ffab00`.
- Extremo: la clase `.deck-dark` (en `.table` con modo no_mercy, en la
  tarjeta de Extremo del inicio, en las entradas de ayuda solo de Extremo y
  en `#fly-layer`, que anim.js marca segun el tablero) cambia a marco negro,
  colores profundos, rafagas de nieve por gradientes y aro de hielo azulado
  (v12).
- Emblemas (cards.html, plantilla `icon`): los robos y la ruleta son
  montones de minicartas `.mc` (canto blanco); `.mc-k` toma el color de la
  carta, los comodines usan `ic-red`... La cara de Reversa toma 4/8 usa su
  propio emblema (flechas + minicartas).
- Disenos de mesa: migracion `007_table_theme.sql` (`rooms.table_theme`,
  CHECK pano | aurora | nebulosa | eclipse), `store.Themes`,
  `Store.SetRoomTheme` (cualquier estado de la sala) y
  `POST /r/{code}/theme` (solo anfitrion, `Notify` a la sala). La vista
  lleva `Theme`, `Themes` y `CanTheme` en `Lobby` y `Table`; la plantilla
  `themepick` (board.html) dibuja el selector y `.table.theme-*` cambia el
  pano. El tablero lleva `data-theme`: anim.js no descarta un board de la
  misma version de partida si cambio el diseno.

## v12: cartas "Cumbre"

- Solo CSS (app.css seccion 5); cards.html, view y motor sin cambios.
- `--peaks` y `--peaks-night` (en `:root`) son la cordillera nevada como SVG
  en data URI: dos cadenas en negro translucido (oscurecen el color del
  campo sin depender de el) con cumbres blancas, y la version nocturna con
  colores fijos para comodines y dorso. Van al pie del campo con
  `100% 40%` (el SVG usa `preserveAspectRatio='none'`).
- El campo de `.card` apila: bruma de nieve al pie, la cordillera, tres
  capas de copos (radial-gradient con tamanos coprimos para que no se vea
  una grilla), el sombreado radial y el cielo (degrade del color).
- `.cf-mid::after` es el cristal facetado: `conic-gradient` de 6 sectores
  de 60 grados (uno por cara del hexagono) sobre `--kd`, con un destello.
- `.c-wild`: noche con estrellas, cuatro elipses de aurora (una por color)
  y `--peaks-night`. Extremo (`.deck-dark`): rafagas en diagonal
  (`repeating-linear-gradient`) y `--edge` como degrade de hielo.

## v13: interfaz renovada

- Barra de la sala (room.html): marca, chip `.topbar-room` con el codigo
  (`data-copy` + `data-share`: en pantallas tactiles abre la hoja de
  compartir del sistema, si no copia el enlace), avatar, chat y el boton
  del menu.
- Menu (`roommenu`, `<dialog id="menu-dlg">`): interruptores de musica y
  efectos (los mismos `[data-sound]` que pinta sound.js), diseno de mesa,
  avatar, invitar, ayuda y salir. help.js copia `#board .theme-pick` al
  abrirlo (solo existe si el jugador puede cambiar la mesa) y llama a
  `htmx.process`; abrir un dialogo desde otro cierra el primero.
- `dlgclose`: boton X comun de los dialogos. En el movil los dialogos son
  hojas inferiores con asa.
- Chat: `view.EmojiGroup` (Caras, Gestos, Juego) con pestanas que desplazan
  la grilla (live.js marca la pestana del grupo visible). Enviar es un
  boton redondo con icono.
- Sala de espera: codigo, boton "Invitar amigos", jugadores y despues la
  configuracion; `.lobby-actions` queda fija abajo (sticky en `#board`).
- Mesa: en el movil el selector de mesa sale de la barra de partida (esta
  en el menu) y el limite se acorta; el cartel "Tu turno!" aparece sobre
  la mano.
- Estilos en app.css, seccion "v13" al final.

## Munecos de la mesa
- web/static/munecos.js y munecos.css, cargados por room.html; el relevo en
  vivo esta en internal/web/munecos.go.
- Capas dentro de `.felt`: `.munecos` (z-index 1, justo despues del SVG
  de la mesa, debajo de asientos, pozo e indicadores) y `.munecos-talk`
  (z-index 3: globos y flecha de turno, debajo del historial y los avisos).
  Un MutationObserver sobre `#board` las vuelve a colgar del `.felt` nuevo
  despues de cada swap (htmx o SSE); el estado vive en el script.
- Todos ven lo mismo, sin que el servidor guarde nada:
  - Coordenadas de mesa: cada pantalla ve la mesa girada (uno mismo abajo),
    asi que las posiciones son `phi = k + f`: el asiento k (en orden de
    asiento) mas la fraccion f del camino al siguiente, y `rho`, la
    distancia al centro (1 = sobre el paseo). Cada cliente mide el angulo de
    cada asiento en su pantalla e interpola.
  - Reloj comun: cada evento SSE "muneco" trae `t`, la hora del servidor en
    ms; el cliente se queda con el mayor `t - Date.now()` como desfase.
  - Paseo: funcion pura de la hora del servidor, la partida (`data-game`) y
    el asiento: ciclos de 14 a 20 s, camina el 70% y se para el resto,
    vuelta completa en unos 75 s. No viaja ninguna posicion.
  - Azar con semilla: reacciones al historial (partida + seq), charlas
    (tramos de 9 s de la hora del servidor), toques (asiento + `t`), etc.
    Las anclas (quedar tirado, aplaudir, aterrizar) frenan el paseo y lo
    retoman con una transicion.
  - Acciones de los jugadores: `POST /r/{code}/muneco` (solo miembros; en
    la sala de espera se ignora) con `a` = tap | tickle | grab | move | drop,
    `s` asiento del muneco, `p` phi en [0, 12], `r` rho en [0, 3] y `c` id
    de la pestana ([a-z0-9]{1,16}). Cupo por jugador: 30 seguidos, uno cada
    50 ms. El servidor agrega `t`, `n` (nombre) y `b` (asiento de quien lo
    hizo) y lo reparte a todas las conexiones de la sala (toyHub, sin
    bloquear: si una conexion no da abasto se descarta). Al conectar, el SSE
    manda `{"a":"clock"}` y los "drop" de los ultimos 25 s.
  - Toque y cosquillas se animan al llegar el eco (a la vez en todas las
    pantallas; si el POST falla, solo localmente). Al arrastrar se manda
    grab, move cada 100 ms y drop; los demas ignoran el eco de su propia
    pestana. Si un muneco queda 3 s levantado sin noticias, cae solo.
  - En la pagina, `#muneco-feed` (sse-swap="muneco") recibe los mensajes;
    el script los toma en `htmx:sseBeforeMessage` y cancela el swap.
- Nombre siempre visible (`.mn-tag`, debajo de los pies; el propio en
  amarillo). Al empezar la partida cada muneco se presenta (tambien si la
  pagina se abre con la partida recien empezada).
- Culpables: `track()` recuerda quien jugo por ultimo y quien sumo al
  acumulado, para que el culpable de un salto o de un +N se burle con nombre
  y la victima se enoje con el (estado `angry`: cara roja, cejas, vapor,
  pataleo).
- Eliminacion (lo detecta `sync()` al ver el asiento `is-out`): el muneco va
  al pano libre junto a su asiento (phi = k + .5), hace un berrinche
  (`rage`), salta y cae (`smash`): grietas SVG en la capa `.munecos`
  (semilla del asiento), astillas, temblor del `.felt` y sonido
  `estallido`. A los ~4 s otro muneco la "arregla" (`fix`) y a los 5,2 s las
  grietas se cierran con brillitos. Recien despues queda como fantasma.
- Profundidad por la altura: arriba mas chicos y detras.
- Datos que lee (solo publicos): nombre, `.opp-count` / `.me-count`, clases
  is-actor, is-out, is-winner, is-danger, `.bot-ico`, color de `.seat-av`,
  `data-seat` de cada asiento y `.log-list li[data-seq][data-event][data-player]`.
  Reacciona solo a entradas con seq mayor que la ultima vista (al entrar no
  repite el historial). `data-game` distinto reinicia los munecos.
- Tamano 0-9 por cartas en mano (umbrales 3, 5, 7, 9, 11, 14, 17, 21, 26).
  Apariencia estable por hash del nombre; los bots llevan antena.
- Preferencia en localStorage `unox-munecos` ('0' oculta). Movimiento
  reducido: sin bucle ni proyectiles, quietos frente a su asiento. Textos
  con escapes \uXXXX (ASCII).
