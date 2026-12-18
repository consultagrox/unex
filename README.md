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
| JS propio | `web/static/app.js` (~150 lineas) | atajos de teclado, reloj interpolado, conservar scroll; sin `eval` |

htmx y su extension SSE estan incluidos en `web/static/` (licencia 0BSD), asi
que el juego funciona sin conexion a internet.

## Como se juega

1. Crea una sala con tu nombre y elige la configuracion (el anfitrion puede
   cambiarla despues en la sala de espera):
   - **Modo**: Clasico o Extremo.
   - **Tiempo de partida**: sin limite, 5, 10, 15 (por defecto) o 20 minutos.
   - **Castigo por precoz** (activo por defecto).
2. Comparte el codigo o el enlace; agrega bots si quieres.
3. En tu turno toca una carta jugable o **Robar**. Con 1 carta pulsa
   **ULTIMA!**; si no lo haces, cualquiera puede acusarte y robas 2.

Atajos en PC: `D` robar, `P` pasar, `U` ultima, `1`-`4` en los selectores.

### Reglas comunes

- Se juega color, numero o tipo igual al tope; los comodines siempre.
- Salto, Reversa (con 2 jugadores actua como salto) y cartas de robo.
- **Acumulacion**: sobre una carta de robo se puede apilar otra; quien no
  puede o no quiere, roba todo el acumulado y pierde el turno.
- **ULTIMA**: obligatorio al quedar con 1 carta (o pre-declararlo con 2 en tu turno).
- **Castigo por precoz** (opcional): si tiras una carta fuera de turno, la
  carta vuelve a tu mano y robas 2. Toda la sala ve el aviso.
- **Reloj**: al llegar a 0 gana quien tenga menos cartas; desempate por menor
  suma de puntos (numero = su valor, accion = 20, comodin = 50); si persiste,
  empate entre ellos.
- **Pausa por animacion**: cuando alguien roba varias cartas, el reloj se
  congela 350 ms por carta (maximo 6 s) mientras se anima el robo.

### Modo Clasico (mazo de 108)

Numeros 0-9, Salto, Reversa, +2, Comodin y Comodin +4.
Acumulacion **libre** (cualquier robo sobre cualquier robo), robo de una carta
por turno y **sin eliminacion**.

### Modo Extremo (mazo de 164)

Agrega +4 de color, Reversa +4, +6, +10, Salta a todos, Descartar todo y
Ruleta de color.

- Acumulacion **estricta**: solo una carta de robo de igual o mayor valor.
- **Robo obligatorio**: robas de a una hasta obtener una carta jugable.
- **7**: intercambias tu mano completa con quien elijas.
- **0**: todas las manos pasan al siguiente jugador en el sentido de giro.
- **Ruleta de color**: el siguiente elige un color y revela cartas hasta encontrarlo.
- **Descartar todo**: descartas ademas todas las cartas de ese color de tu mano.
- **Salta a todos**: vuelves a jugar.
- **Regla de Piedad**: con 30 o mas cartas en mano quedas eliminado al instante.

Gana quien se queda primero sin cartas, el ultimo vivo o quien gane por tiempo.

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
`out_of_turn_penalty`), `players`, `games` (estado JSON, `version`,
`remaining_ms`, `clock_ref_ms`, `paused_until`) y `game_events` (historial).
Migraciones en `internal/store/migrations/` (`001_init.sql`, `002_modes_clock.sql`);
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

## Pruebas

```bash
go test ./... -count=1 -cover
```

| Paquete | Tests | Cobertura | Que cubre |
|---|---|---|---|
| `internal/engine` | 68 | 98.1% | acumulacion en ambos modos, Piedad a 30, 7/0, ruleta, descartar todo, salta a todos, robo obligatorio, ULTIMA y acusacion, castigo por precoz, reloj y pausa, fin por tiempo y empates |
| `internal/store` | 23 | 78.9% | migraciones (incluida la de v1 a v2), WAL, restricciones, transacciones, concurrencia (20 escrituras simultaneas) |
| `internal/web` | 21 | 79.0% | flujo de salas, permisos, CSRF, SSE, partidas completas por HTTP en ambos modos, reloj con tiempo falso, fuera de turno, que no se filtren cartas ajenas |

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

Estandar de codigo: todo el codigo, comentarios, mensajes y textos de la
interfaz estan en ASCII puro de 7 bits (sin tildes ni enes).

## Identidad visual

Diseno propio con tema de montana y nieve: cartas rectangulares con franja
diagonal y picos nevados, icono SVG por tipo de efecto, indice en ambas
esquinas, y una forma distinta por color (triangulo, circulo, rombo, cruz)
ademas del color, pensando en el daltonismo. En el modo Extremo las cartas de
accion son oscuras y de alto contraste, y +6 y +10 llevan un borde de peligro.
