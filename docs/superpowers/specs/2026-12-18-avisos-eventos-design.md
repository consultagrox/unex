# Avisos de eventos especiales en la mesa - diseno

Fecha: 2026-12-18. Estado: propuesto (pendiente de aprobacion).
Texto en ASCII, como el resto del proyecto.

## Intencion

Hoy, cuando pasa algo especial en la partida (salto, reversa, intercambio de
manos, rotacion, ruleta, descartar todo, ULTIMA, acusacion...), casi nada lo
cuenta en la mesa: solo queda una linea en el Historial, y en el movil esa
linea ni siquiera se ve. Una prueba con dos partidas completas lo confirmo:
de 32 eventos especiales en movil, solo 4 tuvieron un aviso visible. El
jugador ve que su mano cambio o que perdio el turno sin saber por que.

Objetivo: que cada interaccion especial quede clara en el momento en que pasa,
en PC y en movil, con prioridad para lo que le afecta al propio jugador.

## Metas

- Un aviso visible en la mesa para cada evento especial de la ultima accion.
- Escrito desde el punto de vista de quien mira: "Bot Beto te salto: pierdes
  el turno", "Bot Ana cambio el sentido de giro".
- Lo que te afecta destaca mas y dura mas que lo que pasa entre rivales.
- El chip del jugador afectado se resalta un instante.
- El aviso aparece con animacion una sola vez, no en cada redibujado.
- Los lectores de pantalla lo anuncian una sola vez.
- Deja un gancho (`data-notice-kind`) para sumar sonidos despues.

## No metas

- Animaciones propias por evento sobre la mesa (opcion C): fase 2.
- Sonidos: otro trabajo, que usara este gancho.
- Cambiar el Historial ni los textos de los eventos que ya guarda.

## Anti-metas (seria un fracaso aunque funcione)

- Avisos que tapan las cartas o los botones de la mano.
- Avisos que parpadean o se reanimen con cada jugada de un bot.
- Filtrar informacion oculta (cartas de otros jugadores, cartas reveladas que
  no son publicas).
- Romper partidas guardadas con estados anteriores.

## Restricciones

- El servidor es la unica fuente de verdad; el cliente no tiene reglas.
- CSP `script-src 'self'`, sin scripts inline ni eval.
- Todo en ASCII de 7 bits (codigo, comentarios y textos de interfaz).
- `engine` no importa `store` ni `web`; los textos para el jugador viven en
  `web` (como `tips.go`).
- Estados viejos (JSON sin el campo nuevo) deben seguir funcionando.

## Enfoques considerados

- **A. El servidor decide el aviso + resaltado del afectado (elegido).** El
  engine anota que paso en la ultima accion; la web lo convierte en un texto
  personalizado por jugador. Funciona por POST y por SSE, en PC y movil, y se
  prueba en Go.
- **B. Toast en el navegador a partir del Historial.** No toca el servidor,
  pero no puede personalizar ("te..."), depende de la redaccion de los textos
  y deja la logica fuera de los tests. Descartado.
- **C. Animacion propia por evento sobre la mesa.** Lo mas claro, pero lo mas
  costoso. Queda como fase 2 encima de A.

El usuario eligio A.

## Diseno

### 1. Engine: `LastNotice` en el estado de la partida

Se sigue el patron de los metadatos de animacion v3 (`LastPlay`, `LastDraw`,
`LastPenalty`): un campo en `Game` que `Apply` limpia y vuelve a llenar. Va en
el JSON del estado, asi que **no hace falta migracion** de base de datos, y un
estado viejo sin el campo se lee como `nil` (sin aviso).

```go
// NoticeInfo describe el evento especial mas importante de la ultima accion
// (para el aviso de la mesa). Seats en NoSeat si no aplican.
type NoticeInfo struct {
    Kind   NoticeKind `json:"k"`
    Actor  int        `json:"a"`           // quien lo provoco
    Target int        `json:"t"`           // a quien afecta (NoSeat si a todos o a nadie)
    N      int        `json:"n,omitempty"` // cantidad: cartas robadas, total acumulado, cartas descartadas
    Color  Color      `json:"c,omitempty"` // color elegido (color, ruleta)
    AtMs   int64      `json:"at"`          // Clock.RefMs al aplicar (mismo reloj que LastPlay)
}

LastNotice *NoticeInfo `json:"notice,omitempty"`
```

`Apply` pone `LastNotice = nil` al empezar (como `LastPlay`) y cada efecto
especial propone su aviso con `t.notice(kind, actor, target, n, color)`. Si en
la misma accion hay varios, se queda el de mayor prioridad. Las mutaciones que
no pasan por `Apply` (solo `Tick` del reloj) no lo tocan: el aviso expira por
tiempo en la web.

Tipos y prioridad (de mayor a menor). Entre parentesis, que es Actor / Target:

| Kind | Cuando | Actor / Target / N / Color |
|---|---|---|
| `eliminated` | regla de Piedad | eliminado / NoSeat / cartas |
| `out_of_turn` | castigo por precoz | castigado / NoSeat / cartas de castigo |
| `swap` | 7 intercambia | quien eligio / con quien |
| `rotate` | 0 rota | quien jugo el 0 / NoSeat |
| `accuse` | acusacion de ULTIMA | acusador / acusado / cartas |
| `stack_taken` | alguien roba el acumulado | quien roba / NoSeat / cartas robadas |
| `roulette_reveal` | la victima de la ruleta elige y revela | victima / NoSeat / cartas / color |
| `roulette` | se juega la ruleta | quien la jugo / victima que debe elegir |
| `discard_all` | descartar todo con arrastre | quien / NoSeat / cartas extra |
| `skip_all` | salta a todos | quien / NoSeat |
| `skip` | salto (o reversa con 2 jugadores) | quien jugo / quien pierde el turno |
| `stack` | se juega una carta de robo | quien / siguiente que debe responder / total |
| `reverse` | cambia el sentido (3+ jugadores) | quien / NoSeat |
| `call_last` | canta ULTIMA | quien / NoSeat |
| `color` | elige color tras un comodin | quien / NoSeat / - / color |

Notas:
- `stack` lleva como Target al jugador que debe apilar o robar (el Actor tras
  avanzar el turno), para poder decirle "Te tiran +6".
- **Comodines que piden color** (+6, +10, Reversa +4/+8, Comodin +4): el aviso
  `stack` no se fija al jugar la carta sino al elegir el color (la accion
  `ActChooseColor` limpia el aviso anterior). Ahi, si hay acumulado, se emite
  `stack` con Color y Target = siguiente actor, en lugar de `color`. El
  Comodin simple emite `color`.
- El 7 no avisa al jugarse (el jugador ve su modal); avisa `swap` cuando se
  elige con quien.
- Reversa con 2 jugadores emite `skip` (el otro pierde el turno), que es lo que
  el jugador vive.
- Si un `stack` termina en `eliminated` del que roba, gana `eliminated`.
- `start`, `draw` normal, `pass`, `reshuffle` y `win` no generan aviso (el
  final ya tiene su modal; robar normal ya tiene su animacion).

### 2. Web: de `LastNotice` a un aviso para cada jugador

Nuevo `internal/web/notice.go` (junto a `tips.go`):

```go
// buildNotice devuelve el aviso para el espectador mySeat a la hora nowMs,
// o nil si no hay o ya vencio.
func buildNotice(g *engine.Game, version int64, mySeat int, nowMs int64) *view.Notice
```

`view.Notice`:

```go
type Notice struct {
    ID     int64  // NoticeInfo.AtMs: estable entre redibujados (el cliente anima ids nuevos)
    Kind   string // NoticeKind (clase CSS, icono, gancho para sonidos)
    Text   string // personalizado: "Bot Beto te salto: pierdes el turno"
    Tone   string // "me" (te afecta), "mine" (lo hiciste tu), "other"
    Seat   int    // asiento a resaltar: Target si hay, si no Actor; -1 en rotate y time_up
    LeftMs int64  // ms que le quedan visible (para el fundido de salida)
}
```

`view.Table` reemplaza `Alert` y `AlertKind` por `Notice *view.Notice`; el fin
por tiempo pasa a ser un `Notice` de Kind `time_up` (texto actual, sin chip
resaltado). Los tests existentes que miran `Alert`/`AlertKind` (castigo por
precoz, eliminacion, fin por tiempo) se migran a `Notice` conservando lo que
verifican.

- **ID**: hace falta un id estable que no cambie en los redibujados por SSE.
  Se usa `NoticeInfo.AtMs` (unico por accion en la practica; si dos acciones
  cayeran en el mismo ms, el segundo aviso no se reanima, lo cual es
  aceptable). No se usa la version porque los Tick del reloj la cambian.
- **Duracion**: 3.5 s para `other`, 6 s para `me` y `mine`, contados desde
  `AtMs`. Pasado el tiempo, `buildNotice` devuelve nil.
- **Fin por tiempo**: el aviso `time_up` actual se mantiene tal cual (sale de
  `EndReason`); reemplaza a cualquier `LastNotice`.
- Se elimina el aviso basado en eventos (`alertFrom` / `alertKinds`): sus tres
  casos (`out_of_turn`, `eliminated`, `time_up`) quedan cubiertos por el nuevo.

Textos (ASCII; `X` es el actor, `Y` el objetivo; "tu" cuando el espectador es
actor u objetivo):

| Kind | Te afecta (Tone me) | Lo hiciste tu (mine) | Entre otros (other) |
|---|---|---|---|
| skip | X te salto: pierdes el turno | Saltaste a Y | X salto a Y |
| skip_all | - | Saltaste a todos: vuelves a jugar | X salta a todos y vuelve a jugar |
| reverse | - | Cambiaste el sentido de giro | X cambio el sentido de giro |
| stack | Te tiran +N: apila o roba N | Le tiras +N a Y | X le tira +N a Y |
| stack_taken | - | Robaste N cartas del acumulado | X roba N cartas del acumulado |
| discard_all | - | Descartaste N cartas mas | X descarta N cartas mas |
| roulette | Ruleta: elige un color | Ruleta para Y | X juega la ruleta: Y elige color |
| roulette_reveal | - | Ruleta: robaste N hasta sacar C | Ruleta: X roba N hasta sacar C |
| swap | X te cambio la mano | Cambiaste tu mano con Y | X cambio su mano con Y |
| rotate | Todas las manos rotan: tienes otra mano | (igual que me) | Todas las manos rotan |
| accuse | X te acuso: robas N | Acusaste a Y: roba N | X acuso a Y: roba N |
| call_last | - | Cantaste ULTIMA | X canta ULTIMA: le queda 1 |
| color | - | Elegiste C | X elige C |
| out_of_turn | - | Tiraste fuera de turno: +N | X tiro fuera de turno: +N |
| eliminated | - | Quedaste eliminado (Piedad) | X queda eliminado (Piedad) |

`rotate` es siempre `me` para los vivos (a todos les cambia la mano).

### 3. Plantilla y estilo

- `table.html` reemplaza el bloque `.alert` actual por
  `<div class="notice n-{{.Kind}} tone-{{.Tone}}" data-notice="{{.ID}}"
  data-notice-kind="{{.Kind}}">` con icono SVG propio por tipo (mismo trazo
  2.2 que los emblemas de las cartas; se reutilizan los de `cards.html` donde
  existan) y el texto. Va en la misma posicion que el aviso actual, sobre el
  descarte, sin `aria-live` (ver accesibilidad).
- Tonos: `me` con fondo saturado (acento naranja como el castigo actual),
  `mine` con el color del turno (amarillo), `other` con la placa oscura del
  fieltro y texto claro. `eliminated` conserva su rojo.
- `view.Seat` gana `Hit bool`: el chip del asiento `Notice.Seat` (o
  `.me-seat` si soy yo) recibe la clase `is-hit` con un pulso de 0.9 s.
- No tapa la mano ni los botones: ancho maximo de la mesa central, una linea
  en PC y hasta dos en movil, con elipsis si hiciera falta.

### 4. Cliente (app.js)

- Animacion una sola vez: app.js guarda los ids vistos; en cada `htmx:load`,
  si el `data-notice` ya se vio, agrega `is-seen` (que anula la animacion de
  entrada y el pulso del chip). Sin JS, la animacion corre en cada redibujado
  (aceptable).
- Salida: el servidor deja de mandarlo al vencer; para que no desaparezca de
  golpe, app.js programa la clase `is-out` (fundido) segun el tiempo restante
  que el servidor manda en `data-notice-left-ms`.
- Accesibilidad: un `<div id="notice-live" class="sr-only" aria-live="polite">`
  fijo en `room.html`, fuera de `#board`; app.js copia ahi el texto solo cuando
  el id es nuevo. Asi se anuncia una vez y no en cada SSE.
- `prefers-reduced-motion`: sin animacion de entrada ni pulso (ya lo cubre la
  regla global).

### 5. Pruebas

- engine: un test por tipo que verifica `LastNotice` (Kind, Actor, Target, N,
  Color) tras `Apply`; prioridad cuando una accion produce varios (salto,
  acumulado que termina en eliminacion); `Apply` lo limpia; JSON viejo sin
  `notice` carga como nil; la simulacion de bots verifica que nunca queda un
  Kind desconocido ni seats fuera de rango.
- web: `buildNotice` por tono (me/mine/other) con los textos de la tabla;
  vencimiento por tiempo (3.5 s / 6 s); `time_up` gana; la plantilla renderiza
  `data-notice`, `data-notice-kind` y `is-hit` en el chip correcto; el aviso no
  contiene IDs de cartas.
- navegador: una partida completa con el jugador automatico en PC y en movil
  contando que cada evento especial tuvo aviso visible, sin errores de consola,
  y que el aviso no se reanima con las jugadas siguientes.

## Lo que queda al implementador

- Iconos concretos de cada tipo y los colores exactos de los tonos, dentro de
  la paleta actual.
- Como agrupar el codigo de `t.notice` dentro de `apply.go`.
- Ajustes finos de posicion del aviso en el apaisado de poca altura.
