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

## Mazo v1 (164 cartas, historico)

Mazo original de la version 1. Ya no se usa: el mazo vigente de no_mercy es
el de 176 cartas (seccion v3) y el de classic el de 108 (seccion v2).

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
   siguiente despues de ella).
10. **Robo obligatorio**: ActDraw sin acumulado roba de a una hasta obtener una
    carta jugable; DrewThisTurn=true; el jugador sigue en su turno y puede jugar
    o hacer ActPass. Si el mazo y el descarte se agotan sin jugable, pasa turno.
11. **Mazo vacio**: se rebaraja el descarte excepto el tope (EvReshuffle).
12. **Regla de Piedad**: al llegar a MercyLimit (25 en v1; desde v2 es 30 y
    solo en no_mercy, ver seccion v2) cartas en mano el jugador
    queda eliminado al instante (se corta su robo). Sus cartas van al fondo del
    mazo. Si era el Actor, el turno pasa al siguiente vivo, Phase=play, se
    limpia el acumulado. Si queda 1 vivo, gana.
13. **ULTIMA**: ActCallLast valido con 1 carta (cualquier momento, aunque no
    sea su turno) o con 2 cartas siendo Actor en PhasePlay (pre-declara).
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
| POST `/rooms` | `name` | todos | HX-Location `/r/{code}` (solo `#app`) |
| POST `/join` | `name`, `code` | todos | HX-Location `/r/{code}` (solo `#app`) |
| GET `/r/{code}` | | miembro | pagina `room` (no miembro -> 303 a `/?code=`) |
| GET `/r/{code}/events` | | miembro | SSE |
| POST `/r/{code}/bots` | | host, lobby | fragmento `board` |
| POST `/r/{code}/start` | | host | fragmento `board` |
| POST `/r/{code}/rematch` | `vote` (`no` retira el voto) | todos, partida terminada | fragmento `board`; con todos los votos, partida nueva; el vigilante la arranca a los 10 s del primer voto con quienes aceptaron |
| POST `/r/{code}/play` | `card` | actor | fragmento `board` |
| POST `/r/{code}/color` | `color` | actor (choose_color o roulette) | fragmento `board` |
| POST `/r/{code}/swap` | `target` | actor (choose_swap) | fragmento `board` |
| POST `/r/{code}/draw` | | actor | fragmento `board` |
| POST `/r/{code}/pass` | | actor | fragmento `board` |
| POST `/r/{code}/call` | | jugador | fragmento `board` |
| POST `/r/{code}/accuse` | `target` | jugador | fragmento `board` |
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
- Robo: ActDraw sin acumulado roba UNA carta; DrewThisTurn = true; luego
  puede jugar cualquier carta legal o pasar. Con acumulado: roba todo y pierde turno.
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
  (acumulado, ruleta, robo obligatorio de varias, acusacion, castigo por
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
(acumulado, ruleta de color, robo obligatorio multiple, acusacion, castigo
por precoz). Los tests deben cubrir explicitamente la ruleta de color.

### Mesa (UI)

Mesa circular/radial verde esmeralda con anillo y flechas de sentido de giro
alrededor del mazo y el descarte; rivales en arco alrededor de la mesa (chip
con avatar de iniciales, contador y barra hacia el limite); jugador propio
abajo; historial en un drawer colapsable. Diseno de cartas sin cambios.
Anclas de animacion obligatorias se mantienen: `li.opp[data-seat]`, `#deck`,
`#discard-top[data-top-card]`, `.hand[data-seat]`, `#anim-meta`.

## v5: avisos de eventos especiales (fuente de verdad)

Diseno: `docs/superpowers/specs/2026-12-18-avisos-eventos-design.md`.

### Engine: `Game.LastNotice` (`json:"notice,omitempty"`, sin migracion)

`NoticeInfo{Kind, Actor, Target, N, Color, AtMs}` (tags `k`, `a`, `t`, `n`,
`c`, `at`). `AtMs` es `Clock.RefMs` al aplicar. Estados viejos sin `notice`
cargan como nil.

- Lo fija `tx.notice` junto al `emit` de cada evento especial. Dentro de una
  misma accion gana el de mayor prioridad: eliminated > out_of_turn > swap >
  rotate > accuse > stack_taken > roulette_reveal > roulette > discard_all >
  skip_all > skip > stack > reverse > call_last > color.
- `Apply` NO lo limpia: una accion sin evento especial (robo normal, pasar)
  conserva el aviso anterior, que vence por tiempo en la web; el primer
  evento de una accion nueva lo reemplaza aunque tenga menos prioridad. Asi
  un aviso de 6 s no se pierde con la jugada de un bot 400 ms despues.
- `stack` lleva como Target al siguiente que debe apilar o robar. Los
  comodines que piden color avisan `stack` (con Color) al elegir el color;
  el comodin simple avisa `color`. El 7 avisa `swap` al elegir con quien;
  la reversa con 2 jugadores avisa `skip`.

### Web: `buildNotice` (`internal/web/notice.go`)

`buildNotice(g, mySeat, nowMs) *view.Notice` escribe el aviso para quien
mira, con tono `me` (te afecta), `mine` (lo hiciste tu) u `other`. Vence a
los 6000 ms (`me`, `mine`) o 3500 ms (`other`) desde `AtMs`; `LeftMs` es lo
que le queda. `ID` = `AtMs` (estable entre redibujados). El fin por tiempo
(`time_up`) gana a todo y no vence. `view.Seat.Hit` marca el asiento
afectado (clase `is-hit`). Solo usa nombres, cantidades y colores publicos.

### Cliente

`<div class="notice n-KIND tone-TONO" data-notice data-notice-kind
data-notice-left-ms style="--left: ...">` en la mesa. El fundido lo hace CSS
con `--left` (funciona sin JS). `app.js` (`markNotice`, en `htmx:afterSwap`)
pone `is-seen` si el aviso ya se mostro (no repite la entrada ni el pulso) y
copia el texto de los avisos nuevos a `#notice-live` (`aria-live="polite"`,
fuera de `#board`).

## v6: limite de tiempo por turno (fuente de verdad)

Diseno: `docs/superpowers/specs/2026-12-18-limite-turno-design.md`.

- Sala: `rooms.turn_seconds` (0, 15, 30, 60; migracion 004). Salas nuevas
  usan `store.DefaultTurn` (30); las migradas quedan en 0 (sin limite).
  Formulario: campo `turn`.
- Engine: `Options.TurnSeconds` -> `Game.TurnLimitMs` (`tlim`) y
  `Game.TurnDeadlineMs` (`tdl`). `Apply` reinicia el plazo
  (`max(RefMs, PausedUntilMs) + limite`) cuando actuo el Actor o cambio el
  Actor o la fase; las acciones de otros no lo tocan.
- `TimeoutTurn(rng)` (llamar tras `Tick`): en PhasePlay roba el acumulado, o
  roba si no robo y pasa; en las fases de eleccion elige como un bot. Emite
  `EvTurnTimeout` ("X se quedo sin tiempo") y deja `NoticeTimeout` con N =
  cartas robadas (salvo que el robo lo elimine: queda `NoticeEliminated`).
- Web: el vigilante (`checkClocks`, cada 1 s) lista con `ListTimedGames` las
  partidas con reloj o con sala con `turn_seconds > 0`; si `TurnExpired(now)`
  aplica `TimeoutTurn` en la misma transaccion que el `Tick`, avisa por SSE y
  despierta a los bots. Una accion del jugador que llega tras el plazo pero
  antes del vigilante se acepta.
- Mesa: `.turn-timer` en la linea de turno con `data-turn-deadline`,
  `data-turn-limit` y `data-server-now`; `app.js` (`tickTurn`) descuenta con
  el mismo intervalo del reloj, en rojo los ultimos 10 s. Es `aria-hidden`
  (no anuncia cada segundo); la cabecera muestra "N s por turno".

## v7: sonido y musica

- Cliente: `web/static/sound.js`, independiente de `app.js`. Crea el
  `AudioContext` en el primer `pointerdown`/`keydown`, decodifica los MP3 de
  `/static/audio` bajo demanda y los reproduce por dos ganancias (musica 0,3,
  efectos 0,7). Preferencias en `localStorage["avalancha-sonido"]`; botones
  `[data-sound="music"|"sfx"]` con `aria-pressed` en la barra (fuera de
  `#board`, sobreviven a los swaps).
- Disparo: en cada `htmx:afterSwap` de `#board` compara una instantanea con
  la anterior. Aviso nuevo (`data-notice` + kind/tono) -> efecto del aviso;
  si no, `#anim-meta` (fuera de turno, robo de 2+, carta jugada) o la mano
  propia que crece; `.turn.is-mine` que aparece -> turno; fase `finished`
  -> victoria (`.backdrop-end.is-win`) o fin. La primera vista no suena.
  Los ultimos 5 s del turno propio suenan con un tic por segundo
  (`.turn-secs`).
- Musica: `AudioBufferSourceNode` con `loop` (sin hueco del decodificador),
  fundidos de 0,8 s al salir y 1,5 s al entrar; sala -> `sala`, mesa ->
  `mesa`, ultimo minuto de partida (`.clock.is-low`, que app.js recalcula
  cada segundo) -> `urgente`, final -> silencio. En los ultimos 5 s del
  turno propio `playbackRate` sube a 1,08 (rampa de 0,15 s).
- Menus: la portada tambien carga `sound.js` (botones fijos arriba a la
  derecha; musica `sala`). Clic en `button`/`a.btn` (en captura, antes de
  que htmx los deshabilite) y `change` de radios/casillas -> `clic` /
  `opcion`, salvo dentro de `#board .table`. En la sala de espera, el
  numero de jugadores que sube o baja -> `entra` / `sale`; pasar de la sala
  a la mesa -> `empieza`. Un efecto pedido en el mismo gesto que crea el
  `AudioContext` espera a `resume()` en vez de perderse.
- Servidor: `.mp3` se sirve con `Content-Type: audio/mpeg` explicito (Go no
  lo trae en su tabla). CSP sin cambios (`default-src 'self'` cubre fetch).
- Generacion (fuera del build): `tools/sonidos/` (`sintetizar.py`,
  `gen_musica.py`, `codificar.sh`).

## v8: operacion

- Limpieza (`internal/web/purge.go`, `Store.Purge`): al arrancar y cada hora
  borra, en una transaccion, las salas sin actividad de sala ni de partida
  desde hace `-retention` (cascada a jugadores, partidas y eventos) y las
  sesiones viejas sin asiento. Una cookie de sesion borrada solo hace que el
  visitante reciba otra.
- Cupo por IP (`ratelimit.go`, `golang.org/x/time/rate`): dos token buckets
  por IP (crear salas y el resto de POST), descartados tras 10 min sin uso.
  La IP es `RemoteAddr` salvo con `-trust-proxy`.
- Lecturas compartidas en SSE (`snapshot.go`): el hub numera los avisos por
  sala; el primer stream que atiende un aviso lee sala, partida y eventos y
  los demas reutilizan esa lectura (cada uno arma su tablero sobre un
  `Clone` del estado). Una lectura vale como mucho 1 s aunque no haya aviso.
- Observabilidad (`observe.go`, `metrics.go`): log estructurado con
  `log/slog`, `/healthz` con ping a la base y metricas Prometheus en un
  registro propio, servidas en otro puerto (`-metrics-addr`).

