# Avisos de eventos especiales - plan de implementacion

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Que cada evento especial de la ultima accion se vea en la mesa como un aviso personalizado para cada jugador, en PC y movil.

**Architecture:** El engine anota en el estado (`Game.LastNotice`) el evento especial mas importante de cada `Apply`, igual que los metadatos de animacion v3. La web lo traduce en `buildNotice` a un `view.Notice` con texto desde el punto de vista del espectador, tono y asiento a resaltar; la plantilla lo dibuja y app.js evita reanimarlo en cada redibujado.

**Tech Stack:** Go 1.27 (stdlib), html/template, htmx 2 + SSE, CSS y JS propios sin dependencias.

**Spec:** `docs/superpowers/specs/2026-12-18-avisos-eventos-design.md`

## Global Constraints

- Todo el codigo, comentarios y textos de interfaz en ASCII de 7 bits (sin tildes ni enes).
- `engine` no importa `store` ni `web`; los textos para el jugador viven en `internal/web`.
- CSP `script-src 'self'`: sin scripts inline ni eval.
- Estados viejos sin el campo `notice` deben cargar y jugarse (campo `omitempty`, nil = sin aviso).
- Sin migracion de base de datos.
- Duraciones: 3500 ms para tono `other`, 6000 ms para `me` y `mine`, contadas desde `NoticeInfo.AtMs`.
- Prioridad (mayor a menor): eliminated, out_of_turn, swap, rotate, accuse, stack_taken, roulette_reveal, roulette, discard_all, skip_all, skip, stack, reverse, call_last, color.
- Textos: la tabla "Textos" del spec, al pie de la letra.
- Go no esta instalado: todos los comandos `go` se corren con
  `docker run --rm -v "$PWD":/src -v avalancha-gomod:/go/pkg/mod -v avalancha-gocache:/root/.cache/go-build -w /src golang:1.27 <cmd>`
  (abajo se abrevia `GO <cmd>`).

## Review Focus

- Partida guardada antes de este cambio (JSON sin `notice`): carga sin aviso y sin panico. Test en Task 1.
- Espectador eliminado (sigue mirando): `rotate` no le dice "tienes otra mano"; recibe el texto `other`. Test en Task 2.
- `Actor`/`Target` en `NoSeat` o fuera de rango (estado corrupto): sin panico, sin chip resaltado. Test en Task 2.
- Una accion que termina en eliminacion (acumulado o ruleta que llega a 30): el aviso es `eliminated`, no el robo. Test en Task 1.
- Redibujado por SSE o por `Tick` del reloj sin nueva accion: el aviso conserva su `ID` y no se borra. Tests en Task 1 y Task 2.

---

### Paso previo: dejar el arbol limpio

- [ ] Commit del arreglo pendiente de titulos de modales (`web/static/app.css`, assets `?v=6` en `web/templates/home.html` y `room.html`):

```bash
git add web/static/app.css web/templates/home.html web/templates/room.html
git commit -m "Modales: titulo legible sobre el panel blanco"
```

### Task 1: Engine - `LastNotice`

**Files:**
- Modify: `internal/engine/types.go` (tipos y campo en `Game`)
- Modify: `internal/engine/game.go` (`Clone` copia `LastNotice`)
- Modify: `internal/engine/apply.go` (limpiar en `Apply`, `t.notice` y llamadas)
- Test: `internal/engine/notice_test.go`
- Modify: `internal/engine/sim_test.go` (invariante)

**Interfaces:**
- Produces:
  - `type NoticeKind string` con constantes `NoticeEliminated "eliminated"`, `NoticeOutOfTurn "out_of_turn"`, `NoticeSwap "swap"`, `NoticeRotate "rotate"`, `NoticeAccuse "accuse"`, `NoticeStackTaken "stack_taken"`, `NoticeRouletteReveal "roulette_reveal"`, `NoticeRoulette "roulette"`, `NoticeDiscardAll "discard_all"`, `NoticeSkipAll "skip_all"`, `NoticeSkip "skip"`, `NoticeStack "stack"`, `NoticeReverse "reverse"`, `NoticeCallLast "call_last"`, `NoticeColor "color"`.
  - `type NoticeInfo struct { Kind NoticeKind; Actor, Target, N int; Color Color; AtMs int64 }` con tags JSON `k`, `a`, `t`, `n,omitempty`, `c,omitempty`, `at`.
  - `Game.LastNotice *NoticeInfo` con tag `json:"notice,omitempty"`.

- [ ] **Step 1: Write the failing tests** en `internal/engine/notice_test.go`, usando `mkGame`, `newCB`, `mustApply` de `helpers_test.go`. Cada test aplica una accion y compara `*g.LastNotice` campo a campo (AtMs = `g.Clock.RefMs`):
  - `TestNoticeSkip`: 3 jugadores, asiento 0 juega Salto rojo sobre rojo -> `{Kind: skip, Actor: 0, Target: 1}`.
  - `TestNoticeReverseTwoPlayersIsSkip`: 2 jugadores, Reversa -> `{Kind: skip, Actor: 0, Target: 1}`; con 3 jugadores -> `{Kind: reverse, Actor: 0, Target: NoSeat}`.
  - `TestNoticeSkipAll`, `TestNoticeDiscardAll` (N = cartas extra descartadas), `TestNoticeRotate` (regla 0 activa, `Target: NoSeat`), `TestNoticeCallLast`.
  - `TestNoticeStackColored`: no_mercy, +4 de color -> `{Kind: stack, Actor: 0, Target: 1, N: 4}`.
  - `TestNoticeStackWildOnColorChoice`: juega +6 -> tras `ActPlay` el aviso NO es `stack` (fase choose_color, puede ser `reverse` o nil); tras `ActChooseColor(Blue)` -> `{Kind: stack, Actor: 0, Target: 1, N: 6, Color: Blue}`. Con Comodin simple (classic) tras elegir -> `{Kind: color, Actor: 0, Color: Blue}`.
  - `TestNoticeStackTaken`: con `PendingDraw` 4, el actor roba -> `{Kind: stack_taken, Actor: seat, N: 4}`.
  - `TestNoticeStackTakenEliminates`: mano de 28 y acumulado +4 en no_mercy -> `{Kind: eliminated, Actor: seat}`.
  - `TestNoticeRoulette`: juega Ruleta -> `{Kind: roulette, Actor: 0, Target: 1}`; la victima elige Verde con 2 no verdes y 1 verde en el mazo -> `{Kind: roulette_reveal, Actor: 1, N: 3, Color: Green}`.
  - `TestNoticeRouletteEliminates`: la victima con 29 cartas y un mazo sin el color elegido llega a 30 -> `{Kind: eliminated, Actor: victima}`.
  - `TestNoticeSwap`: regla 7, tras `ActChooseSwap{Target: 2}` -> `{Kind: swap, Actor: 0, Target: 2}`; tras jugar el 7 (antes de elegir) `LastNotice == nil`.
  - `TestNoticeAccuse` (`N: AccusePenal`) y `TestNoticeOutOfTurn` (`N: OutOfTurnPenal`, Actor = castigado).
  - `TestNoticeClearedByNextApply`: tras un Salto, un `ActDraw` normal del siguiente deja `LastNotice == nil`.
  - `TestNoticeSurvivesTick`: tras un Salto, `g.Tick(now+1000)` no cambia `LastNotice`.
  - `TestNoticeOldStateJSON`: `json.Unmarshal` de un estado sin `"notice"` deja `LastNotice == nil` y `Apply` funciona.
  - `TestNoticeCloneIsDeep`: modificar `Clone().LastNotice.N` no cambia el original.

- [ ] **Step 2: Run tests to verify they fail**

Run: `GO go test ./internal/engine -run Notice -count=1`
Expected: FAIL de compilacion (`LastNotice`, `NoticeInfo` no definidos).

- [ ] **Step 3: Implement**
  - Tipos y campo en `types.go`; copia en `Clone` junto a `LastPenalty`.
  - En `Apply`, junto a `t.g.LastPlay = nil`: `t.g.LastNotice = nil`.
  - `func (t *tx) notice(k NoticeKind, actor, target, n int, c Color)` en `apply.go`: guarda si no hay aviso o si `noticeRank[k]` es mayor que el actual; `AtMs = t.g.Clock.RefMs`. `noticeRank` es un `map[NoticeKind]int` con el orden de Global Constraints.
  - Llamadas, junto al `t.emit` correspondiente: `play` (skip con victima; reversa con 2 vivos -> skip Target = el otro; reversa 3+ -> reverse; skip_all; discard_all si hubo arrastre; roulette con victima), `stack` solo para cartas de robo con color (las comodin avisan en `chooseColor`), `rotate`, `draw` con acumulado (stack_taken), `chooseColor` (fase choose_color: `stack` con Color y Target = `g.Actor()` tras `advance` si `PendingDraw > 0`, si no `color`; fase ruleta: `roulette_reveal`), `chooseSwap`, `callLast`, `accuse`, `outOfTurn`, `eliminate`.
  - Target de `stack` (color o comodin) = `g.Actor()` despues de `advance`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `GO go test ./internal/engine -count=1`
Expected: PASS (los 88 previos y los nuevos).

- [ ] **Step 5: Invariante en la simulacion**: en `sim_test.go`, tras cada accion, si `LastNotice != nil` entonces `Kind` esta en `noticeRank` y `Actor`/`Target` son `NoSeat` o un asiento valido. Run: `GO go test ./internal/engine -run Sim -count=1` -> PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/engine
git commit -m "Engine: LastNotice con el evento especial de cada accion"
```

### Task 2: Web - `buildNotice` y textos

**Files:**
- Create: `internal/web/notice.go`
- Test: `internal/web/notice_test.go`
- Modify: `internal/view/view.go` (`Notice`, `Table.Notice`, `Seat.Hit`; quitar `Alert`, `AlertKind`)
- Modify: `internal/web/build.go` (usar `buildNotice`; borrar `alertFrom`, `alertKinds`, `alertWindowMs`; marcar `Hit`)
- Modify: `internal/web/web_v2_test.go` (migrar `TestAlertFrom`, `TestAlertSurvivesNextPlay` y la asercion de fin por tiempo de la linea ~350)

**Interfaces:**
- Consumes: `engine.NoticeInfo`, `engine.NoticeKind` y constantes de Task 1.
- Produces:
  - `type view.Notice struct { ID int64; Kind, Text, Tone string; Seat int; LeftMs int64 }` (Tone: `"me"`, `"mine"`, `"other"`).
  - `view.Table.Notice *view.Notice`; `view.Seat.Hit bool`.
  - `func buildNotice(g *engine.Game, mySeat int, nowMs int64) *view.Notice` (sin `version`, a diferencia del borrador del spec: el ID es `AtMs`).
  - Constantes `noticeOtherMs = 3500`, `noticeMeMs = 6000`.

- [ ] **Step 1: Write the failing tests** en `internal/web/notice_test.go` (estado armado a mano como `tipGame` de `tips_test.go`, nombres "Yo", "Ana", "Beto"):
  - `TestNoticeTextsByTone`: tabla de casos `{kind, actor, target, n, color, mySeat, wantText, wantTone, wantSeat}` que cubre cada fila de la tabla "Textos" del spec con al menos un tono; por ejemplo skip actor 1 -> target 0 visto por 0: `"Ana te salto: pierdes el turno"`, `me`, Seat 0; visto por 2: `"Ana salto a Yo"`, `other`, Seat 0; stack N 6 Target 0 visto por 0: `"Te tiran +6: apila o roba 6"`, `me`.
  - `TestNoticeExpires`: `other` visible a `AtMs+3499` y nil a `AtMs+3500`; `me` visible a `AtMs+5999` y nil a `AtMs+6000`; `LeftMs` = vencimiento - now.
  - `TestNoticeIDStable`: dos llamadas con distinto `nowMs` dentro de la ventana devuelven el mismo `ID` (= `AtMs`).
  - `TestNoticeTimeUpWins`: con `EndReason = engine.EndTimeUp` devuelve `Kind "time_up"`, texto "Se acabo el tiempo", Seat -1, aunque haya `LastNotice`.
  - `TestNoticeEliminatedViewerRotate`: espectador eliminado ve `rotate` como `"Todas las manos rotan"`, tono `other`.
  - `TestNoticeBadSeats`: Actor 7 / Target -5 -> sin panico, Seat -1.
  - `TestNoticeNil`: sin `LastNotice` y sin fin por tiempo -> nil.

- [ ] **Step 2: Run** `GO go test ./internal/web -run Notice -count=1` -> FAIL (no compila).

- [ ] **Step 3: Implement** `buildNotice` en `notice.go` con los textos exactos del spec (`strconv`, sin `fmt` si no hace falta); `buildTable` asigna `t.Notice = buildNotice(g, mySeat, nowMs)` y pone `Hit = true` en el `view.Seat` (rival o `Me`) cuyo `Seat` coincide con `Notice.Seat`. Borrar `alertFrom`, `alertKinds`, `alertWindowMs` y los campos `Alert`/`AlertKind`.

- [ ] **Step 4: Migrar tests existentes**: `TestAlertFrom` pasa a cubrir solo `clockText` (su parte de avisos la cubre `notice_test.go`); `TestAlertSurvivesNextPlay` -> `TestNoticeSurvivesNextPlay` buscando `data-notice-kind="out_of_turn"` y su ausencia pasados 6 s; la asercion de fin por tiempo usa `tb.Notice.Kind == "time_up" && tb.Notice.Text == "Se acabo el tiempo"`.

- [ ] **Step 5: Run** `GO go test ./internal/web -count=1` -> FAIL solo por la plantilla (`.Alert` ya no existe); se arregla en Task 3. Si falla otra cosa, corregir aqui.

- [ ] **Step 6: Commit** (junto con Task 3 si la plantilla no compila sola):

```bash
git add internal/view internal/web
git commit -m "Web: aviso personalizado por jugador a partir de LastNotice"
```

### Task 3: Plantilla y estilos del aviso

**Files:**
- Modify: `web/templates/table.html` (bloque `.alert` -> `.notice`; `is-hit` en `.opp` y `.me-seat`)
- Modify: `web/static/app.css` (reemplazar estilos `.alert*` por `.notice*`, tonos, `.is-hit`)
- Test: `internal/web/notice_test.go` (`TestNoticeRendered`)

**Interfaces:**
- Consumes: `view.Table.Notice`, `view.Seat.Hit` (Task 2).
- Produces (para Task 4): el elemento
  `<div class="notice n-{{.Kind}} tone-{{.Tone}}" data-notice="{{.ID}}" data-notice-kind="{{.Kind}}" data-notice-left-ms="{{.LeftMs}}">` con icono `<span class="notice-ico">` (SVG `aria-hidden`) y `<span class="notice-text">`; clase `is-hit` en el chip afectado.

- [ ] **Step 1: Write the failing test** `TestNoticeRendered`: con una mesa cuyo aviso es skip actor 1 -> target 0, la plantilla `table` contiene `data-notice-kind="skip"`, `tone-me`, `"Ana te salto: pierdes el turno"`, la clase `is-hit` en el bloque del propio asiento, no contiene `class="alert`, y el HTML del aviso no contiene `data-card`.
- [ ] **Step 2: Run** `GO go test ./internal/web -run NoticeRendered -count=1` -> FAIL.
- [ ] **Step 3: Implement** el bloque en `table.html` en la posicion del `.alert` actual; un icono SVG por Kind (reutilizar `{{template "icon" "skip"}}` etc. de `cards.html` donde el tipo de carta existe; propios para swap, rotate, accuse, call_last, out_of_turn, eliminated, time_up con trazo 2.2). CSS: tonos `tone-me` (degradado naranja como el castigo actual), `tone-mine` (amarillo `--turn` con texto oscuro), `tone-other` (`--plate-solid`, texto `--felt-ink`), `n-eliminated` y `n-time_up` conservan sus colores; entrada con el `alert-in` existente; `.is-seen` anula animacion; `.is-out` fundido 0.3 s; `.is-hit` pulso 0.9 s en el chip; ancho maximo el de la mesa central, hasta 2 lineas en movil.
- [ ] **Step 4: Run** `GO go test ./... -count=1` -> PASS completo.
- [ ] **Step 5: Commit**

```bash
git add web/templates/table.html web/static/app.css internal/web/notice_test.go
git commit -m "Mesa: aviso de evento con tono, icono y chip resaltado"
```

### Task 4: Cliente - una sola animacion y anuncio accesible

**Files:**
- Modify: `web/static/app.js`
- Modify: `web/templates/room.html` (`<div id="notice-live" class="sr-only" aria-live="polite"></div>` fuera de `#board`; assets `?v=7`)
- Modify: `web/templates/home.html` (assets `?v=7`)

**Interfaces:**
- Consumes: atributos `data-notice`, `data-notice-left-ms` y clases `is-seen`, `is-out`, `is-hit` (Task 3).

- [ ] **Step 1: Implement** en app.js: conjunto de ids vistos; en `htmx:load` y al cargar la pagina, si el `data-notice` ya se vio agregar `is-seen` al aviso y a los `.is-hit`; si es nuevo, marcarlo visto, copiar el texto a `#notice-live` y programar `is-out` a `left-ms - 300`. Un solo temporizador vivo (cancelar el anterior en cada swap).
- [ ] **Step 2: Verify en navegador** (servidor `avalancha-dev` reiniciado): partida con bots en PC; un aviso de otro jugador no reanima su entrada en los redibujados siguientes (comprobar con `getAnimations()` vacio tras el segundo swap con el mismo `data-notice`), `#notice-live` cambia una vez por aviso, sin errores de consola.
- [ ] **Step 3: Commit**

```bash
git add web/static/app.js web/templates/room.html web/templates/home.html
git commit -m "Cliente: el aviso se anima y se anuncia una sola vez"
```

### Task 5: Verificacion completa y documentacion

**Files:**
- Modify: `README.md` (seccion "Como se juega" o "Animaciones": parrafo sobre los avisos; tabla de tests con los conteos nuevos)
- Modify: `docs/ARQUITECTURA.md` (seccion nueva "v5: avisos de eventos" con `LastNotice`, prioridad y ventana)

- [ ] **Step 1: Run** `GO sh -c 'gofmt -l . ; go vet ./... && go test ./... -count=1 -race -cover'` -> sin archivos listados por gofmt, PASS.
- [ ] **Step 2: Partida completa en navegador** con el jugador automatico usado en la prueba anterior, Extremo con reglas 7/0 en PC y Clasico en movil (375x812): por cada evento especial del historial, contar si hubo `.notice` visible en algun swap dentro de su ventana. Esperado: 100 % de los eventos de las acciones del jugador y de los que lo afectan; 0 errores de consola; el aviso nunca tapa la mano (su `getBoundingClientRect().bottom` menor que el `top` de `.me`).
- [ ] **Step 3: Actualizar README y ARQUITECTURA** con lo implementado y los conteos de tests del Step 1.
- [ ] **Step 4: Commit**

```bash
git add README.md docs/ARQUITECTURA.md
git commit -m "Docs: avisos de eventos especiales"
```

### Task 6: Pasada completa de impeccable (pedido del usuario)

**Files:** los que la pasada encuentre (`web/templates/*.html`, `web/static/app.css`, `web/static/app.js`).

- [ ] **Step 1:** Cargar contexto (`impeccable context --target web/templates/table.html`) y correr, sobre portada, sala de espera y mesa, en PC (1366x768 y 1024x768) y movil (375x812): `critique` (rubrica completa), `audit` (accesibilidad, rendimiento, responsive) y `polish` (whole path), con capturas reales de cada estado: lobby, turno propio, acumulado, modales de color/intercambio/ruleta, aviso de cada tono, eliminacion y fin de partida.
- [ ] **Step 2:** Corregir los defectos P0/P1 que salgan, en el orden de triage de polish (tareas rotas, estados faltantes, flujo/jerarquia, visual, limpieza); los P2+ se listan para el usuario.
- [ ] **Step 3:** `GO go test ./... -count=1` -> PASS; verificacion visual de lo corregido en PC y movil.
- [ ] **Step 4: Commit**

```bash
git add web
git commit -m "Pulido: hallazgos de la pasada completa de impeccable"
```
