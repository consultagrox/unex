// Package engine contiene las reglas puras del juego de cartas Avalancha.
//
// CONTRATO COMPARTIDO (definido por el arquitecto). No cambiar nombres,
// tipos ni etiquetas JSON sin coordinar: el estado se persiste como JSON en
// SQLite y la capa web construye las vistas a partir de estos campos.
//
// Reglas de diseno:
//   - Cero dependencias de SQL, HTTP o plantillas. Solo stdlib.
//   - Toda la aleatoriedad entra por un *rand.Rand (math/rand/v2) inyectado,
//     para que los tests sean deterministas.
//   - Apply valida TODO antes de mutar: si devuelve error, el Game queda intacto.
//   - Los textos de Event son ASCII puro en espanol y nunca revelan cartas
//     ocultas (solo cartas jugadas o reveladas publicamente).
package engine

import "errors"

// Limites del juego.
const (
	MinPlayers        = 2
	MaxPlayers        = 12 // v7: antes 6; la sala elige su capacidad (2..12)
	HandSize          = 7  // cartas iniciales por jugador
	MercyLimitNoMercy = 30 // modo no_mercy: con 30 o mas cartas en mano el jugador queda eliminado
	AccusePenal       = 2  // cartas que roba quien es acusado de no cantar ULTIMA
	OutOfTurnPenal    = 2  // cartas que roba quien tira una carta fuera de turno (si la sala lo activa)
	TurnTimeoutPenal  = 1  // v5: cartas de castigo para quien agota el tiempo de su turno
	NoSeat            = -1

	// Pausa del reloj de partida durante animaciones de robo.
	DrawPauseMsPerCard = 350  // ms de pausa por carta robada en una accion
	MaxDrawPauseMs     = 6000 // tope de pausa por accion
)

// Mode es el modo de juego de la partida.
type Mode string

const (
	ModeClassic Mode = "classic"  // mazo estandar de 108, sin eliminacion, stacking libre (7/0 segun HouseRules)
	ModeNoMercy Mode = "no_mercy" // mazo extendido de 176, Piedad a 30, stacking estricto (7/0 segun HouseRules)
	DefaultMode      = ModeNoMercy
)

// Valid indica si m es un modo conocido.
func (m Mode) Valid() bool { return m == ModeClassic || m == ModeNoMercy }

// Options configura una partida nueva (viene de la configuracion de la sala).
type Options struct {
	Mode             Mode
	OutOfTurnPenalty bool  // tirar carta fuera de turno: carta devuelta y +OutOfTurnPenal
	TimerMinutes     int   // 0 = sin limite; si no, duracion total de la partida
	NowMs            int64 // reloj del servidor (unix ms) al crear la partida
	Rule7Swap        bool  // v4: regla opcional "7 intercambia mano" (cualquier modo)
	Rule0Rotate      bool  // v4: regla opcional "0 rota manos" (cualquier modo)
	TurnSeconds      int   // v5: segundos por turno (0 = sin limite por turno)
	SpecialWin       bool  // v7: regla opcional: se puede ganar con una carta especial
}

// HouseRules son las reglas opcionales de la sala (v4). En Game es un
// puntero: nil significa estado anterior a v4 y conserva el comportamiento
// viejo (7 y 0 activos en no_mercy, inactivos en classic).
type HouseRules struct {
	Rule7Swap   bool `json:"r7,omitempty"`
	Rule0Rotate bool `json:"r0,omitempty"`
	// v7: NoSpecialWin prohibe terminar la mano con una carta especial (no
	// numero). Se guarda negado para que los estados anteriores (campo
	// ausente) conserven el comportamiento viejo: se podia ganar con todo.
	NoSpecialWin bool `json:"nsw,omitempty"`
}

// Clock es el reloj de partida. El servidor es la unica fuente de verdad: el
// tiempo se descuenta solo al llamar a Tick(nowMs), excluyendo el intervalo
// congelado hasta PausedUntilMs (animaciones de robo).
type Clock struct {
	Enabled       bool  `json:"on,omitempty"`
	RemainingMs   int64 `json:"rem,omitempty"`   // tiempo restante al instante RefMs
	RefMs         int64 `json:"ref,omitempty"`   // unix ms del ultimo asentamiento (ultimo Tick)
	PausedUntilMs int64 `json:"pause,omitempty"` // unix ms: el tiempo anterior a esto no descuenta
}

// DrawInfo describe el ultimo robo multiple (para animar en el cliente).
type DrawInfo struct {
	Seat    int   `json:"seat"`
	Count   int   `json:"n"`
	StartMs int64 `json:"start"` // unix ms en que empieza la animacion (= RefMs del Tick previo)
	UntilMs int64 `json:"until"` // unix ms en que termina (= PausedUntilMs resultante)
}

// PlayInfo describe la ultima jugada de carta (v3, para animar la carta
// desde el asiento hasta el descarte). ExtraIDs son las cartas descartadas
// junto con ella por Descartar todo.
type PlayInfo struct {
	Seat     int   `json:"seat"`
	CardID   int   `json:"card"`
	ExtraIDs []int `json:"extra,omitempty"`
	AtMs     int64 `json:"at"` // Clock.RefMs al jugar
}

// RevealInfo es la ultima ruleta de color: las cartas reveladas EN ORDEN
// (la ultima es la que trajo el color, salvo que Piedad o el mazo vacio la
// corten antes). Cards solo se muestra a la victima; los demas ven cuantas
// fueron y en cual aparecio el color.
type RevealInfo struct {
	Seat  int    `json:"seat"`
	Color Color  `json:"color"`
	Cards []Card `json:"cards"`
	Found bool   `json:"found"`           // la ultima es del color elegido
	Mercy bool   `json:"mercy,omitempty"` // la victima llego al limite y quedo eliminada
	AtMs  int64  `json:"at"`
}

// PenaltyInfo describe el ultimo castigo por precoz (v3): la carta que se
// intento tirar y fue devuelta a la mano.
type PenaltyInfo struct {
	Seat   int   `json:"seat"`
	CardID int   `json:"card"`
	AtMs   int64 `json:"at"`
}

// Razones de fin de partida.
const (
	EndEmptyHand = "empty_hand" // alguien se quedo sin cartas
	EndLastAlive = "last_alive" // los demas fueron eliminados por Piedad
	EndTimeUp    = "time_up"    // se acabo el reloj
)

// Color de una carta o color activo de la mesa.
type Color string

const (
	ColorNone Color = "" // comodines en mano / sin color
	Red       Color = "red"
	Yellow    Color = "yellow"
	Green     Color = "green"
	Blue      Color = "blue"
)

// Colors lista los cuatro colores jugables en orden estable.
var Colors = []Color{Red, Yellow, Green, Blue}

// Valid indica si c es uno de los cuatro colores jugables.
func (c Color) Valid() bool {
	return c == Red || c == Yellow || c == Green || c == Blue
}

// Kind es el tipo de carta.
type Kind string

const (
	KindNumber     Kind = "number"      // 0-9 con color (0-10 en no_mercy)
	KindSkip       Kind = "skip"        // con color: salta al siguiente
	KindReverse    Kind = "reverse"     // con color: invierte sentido (con 2 vivos actua como skip)
	KindDraw2      Kind = "draw2"       // con color: +2 acumulable
	KindDraw4      Kind = "draw4"       // con color: +4 acumulable
	KindSkipAll    Kind = "skip_all"    // con color: salta a todos, el mismo jugador vuelve a jugar
	KindDiscardAll Kind = "discard_all" // con color: descarta ademas todas las cartas de ese color de tu mano

	KindReverseDraw4  Kind = "reverse_draw4"  // comodin: invierte sentido y +4
	KindReverseDraw8  Kind = "reverse_draw8"  // comodin (v3): invierte sentido y +8
	KindDraw6         Kind = "draw6"          // comodin: +6
	KindDraw10        Kind = "draw10"         // comodin: +10
	KindColorRoulette Kind = "color_roulette" // comodin: el siguiente elige color y revela hasta encontrarlo

	// Solo modo classic.
	KindWild      Kind = "wild"       // comodin: elige color
	KindWildDraw4 Kind = "wild_draw4" // comodin: elige color y +4 acumulable
)

// Card es una carta fisica. ID es unico dentro de una partida y estable:
// las acciones referencian cartas por ID, nunca por indice.
type Card struct {
	ID     int   `json:"id"`
	Kind   Kind  `json:"k"`
	Color  Color `json:"c,omitempty"` // ColorNone para comodines
	Number int   `json:"n,omitempty"` // solo KindNumber (0-9; 0-10 en no_mercy)
}

// Phase es la fase de la partida y determina que accion se espera del Actor.
type Phase string

const (
	PhasePlay        Phase = "play"         // Actor = Turn: jugar, robar, pasar (si ya robo)
	PhaseChooseColor Phase = "choose_color" // Actor = Turn: eligio comodin, debe elegir color
	PhaseChooseSwap  Phase = "choose_swap"  // Actor = Turn: jugo un 7, debe elegir con quien intercambiar mano
	PhaseRoulette    Phase = "roulette"     // Actor = RouletteSeat: elige color y revela hasta encontrarlo
	PhaseFinished    Phase = "finished"
)

// Player es un asiento de la partida. Seat coincide con el indice en Game.Players.
type Player struct {
	Exit       string `json:"exit,omitempty"`
	Votes      uint16 `json:"votes,omitempty"`
	Seat       int    `json:"seat"`
	Name       string `json:"name"`
	IsBot      bool   `json:"bot,omitempty"`
	Hand       []Card `json:"hand"`
	Eliminated bool   `json:"elim,omitempty"`
	CalledLast bool   `json:"called,omitempty"` // canto ULTIMA (o la pre-declaro con 2 cartas en su turno)
	Vulnerable bool   `json:"vuln,omitempty"`   // quedo con 1 carta sin cantar: puede ser acusado
}

// StackContribution recuerda solo datos publicos de una carta jugada.
type StackContribution struct {
	Seat  int    `json:"seat"`
	Card  string `json:"card"`
	Value int    `json:"value"`
}

// Game es el estado completo y autoritativo de una partida.
// Se serializa entero a JSON (games.state_json). Contiene manos ocultas:
// JAMAS se envia al navegador.
type Game struct {
	TimedUNO     bool                `json:"timedUno,omitempty"`
	Race         Race                `json:"race,omitzero"`
	Players      []Player            `json:"players"`
	DrawPile     []Card              `json:"draw"`    // tope = ultimo elemento
	Discard      []Card              `json:"discard"` // tope = ultimo elemento
	CurrentColor Color               `json:"color"`   // color activo (define el color tras un comodin)
	Turn         int                 `json:"turn"`    // asiento con el turno
	Direction    int                 `json:"dir"`     // +1 o -1
	Phase        Phase               `json:"phase"`
	PendingDraw  int                 `json:"pending,omitempty"` // acumulado de robo pendiente (+N)
	DrawStack    []StackContribution `json:"draw_stack,omitempty"`
	StackMin     int                 `json:"stack_min,omitempty"` // valor minimo de carta de robo para apilar (valor de la ultima apilada)
	DrewThisTurn bool                `json:"drew,omitempty"`      // el jugador del turno ya robo su carta y puede jugar o pasar
	RouletteSeat int                 `json:"roulette"`            // victima de la ruleta (NoSeat si no aplica)
	Winner       int                 `json:"winner"`              // NoSeat mientras no termina
	NextCardID   int                 `json:"next_id"`             // generador de IDs (por si hiciera falta)

	// Configuracion y reloj (agregados en la v2). Un estado viejo sin "mode"
	// se interpreta como ModeNoMercy.
	Mode             Mode         `json:"mode,omitempty"`
	OutOfTurnPenalty bool         `json:"oot,omitempty"`
	Clock            Clock        `json:"clock"`
	LastDraw         *DrawInfo    `json:"last_draw,omitempty"`   // ultimo robo de 2+ cartas
	LastPlay         *PlayInfo    `json:"last_play,omitempty"`   // v3: ultima carta jugada
	LastPenalty      *PenaltyInfo `json:"last_oot,omitempty"`    // v3: ultimo castigo por precoz
	LastReveal       *RevealInfo  `json:"last_reveal,omitempty"` // ultima ruleta: cartas reveladas en orden
	Winners          []int        `json:"winners,omitempty"`     // empate por tiempo: todos los ganadores (Winner = Winners[0])
	EndReason        string       `json:"end,omitempty"`         // EndEmptyHand | EndLastAlive | EndTimeUp
	House            *HouseRules  `json:"house,omitempty"`       // v4: reglas opcionales 7/0 (nil = legado)

	// Temporizador de turno (v5). TurnMs = 0 lo desactiva (estados viejos).
	// TurnDeadlineMs es el unix ms en que vence la decision del Actor: se
	// renueva cuando cambia el Actor o cuando el Actor hace una accion de
	// turno y sigue siendolo, y se corre con las pausas de animacion.
	TurnMs         int64 `json:"turn_ms,omitempty"`
	TurnDeadlineMs int64 `json:"turn_dl,omitempty"`
}

// ActionType identifica la accion que envia un jugador.
type ActionType string

const (
	ActPlay        ActionType = "play"         // CardID
	ActDraw        ActionType = "draw"         // sin acumulado: roba una y pasa si no hay jugada; con acumulado: roba todo y pierde turno
	ActPass        ActionType = "pass"         // solo si DrewThisTurn
	ActChooseColor ActionType = "choose_color" // Color (en PhaseChooseColor y PhaseRoulette)
	ActChooseSwap  ActionType = "choose_swap"  // Target (en PhaseChooseSwap)
	ActCallLast    ActionType = "call_last"    // cantar ULTIMA: con 1 carta (cualquier momento) o con 2 en su turno (pre-declarar)
	ActAccuse      ActionType = "accuse"       // Target: acusar a quien quedo con 1 carta sin cantar (cualquier momento)
)

// Action es una accion de un jugador. Solo se usan los campos que aplican al Type.
type Action struct {
	RaceID int64
	Type   ActionType `json:"type"`
	CardID int        `json:"card,omitempty"`
	Color  Color      `json:"color,omitempty"`
	Target int        `json:"target,omitempty"`
}

// EventType clasifica los eventos para el historial.
type EventType string

const (
	EvStart       EventType = "start"
	EvPlay        EventType = "play"
	EvDraw        EventType = "draw"
	EvStackTaken  EventType = "stack_taken"
	EvColor       EventType = "color"
	EvSkip        EventType = "skip"
	EvReverse     EventType = "reverse"
	EvSwap        EventType = "swap"
	EvRotate      EventType = "rotate"
	EvRoulette    EventType = "roulette"
	EvDiscardAll  EventType = "discard_all"
	EvPass        EventType = "pass"
	EvCallLast    EventType = "call_last"
	EvAccuse      EventType = "accuse"
	EvEarlyUNO    EventType = "early_uno"
	EvEliminated  EventType = "eliminated"
	EvReshuffle   EventType = "reshuffle"
	EvWin         EventType = "win"
	EvOutOfTurn   EventType = "out_of_turn_penalty" // tiro fuera de turno: carta devuelta y +2
	EvTimeUp      EventType = "time_up"             // se acabo el reloj de partida
	EvTurnTimeout EventType = "turn_timeout"        // v5: el Actor agoto el tiempo de su turno
)

// Event es una entrada publica del historial. Text es ASCII puro y seguro de
// mostrar a todos los jugadores (no revela cartas ocultas).
type Event struct {
	Type EventType `json:"type"`
	Seat int       `json:"seat"` // NoSeat si no aplica
	Text string    `json:"text"`
}

// PlayerInit describe un asiento al crear la partida (en orden de asiento).
type PlayerInit struct {
	Name  string
	IsBot bool
}

// Errores de validacion. La capa web los traduce a mensajes para el usuario.
var (
	ErrPlayerCount  = errors.New("cantidad de jugadores invalida")
	ErrGameOver     = errors.New("la partida ya termino")
	ErrNotYourTurn  = errors.New("no es tu turno")
	ErrWrongPhase   = errors.New("accion no valida en esta fase")
	ErrCardNotOwned = errors.New("la carta no esta en tu mano")
	ErrIllegalMove  = errors.New("esa carta no se puede jugar ahora")
	ErrInvalidColor = errors.New("color invalido")
	ErrInvalidTgt   = errors.New("jugador objetivo invalido")
	ErrCannotPass   = errors.New("solo puedes pasar despues de robar")
	ErrCannotCall   = errors.New("solo puedes cantar ULTIMA con 1 carta, o con 2 en tu turno si puedes jugar una")
	ErrNotVuln      = errors.New("ese jugador no puede ser acusado")
	ErrEliminated   = errors.New("estas eliminado")
	ErrUnknownSeat  = errors.New("asiento desconocido")
	ErrUnknownAct   = errors.New("accion desconocida")
)

// API PUBLICA OBLIGATORIA v2 (la implementa el subagente game-engine en otros
// archivos del paquete; la capa web depende exactamente de estas firmas):
//
//   func NewDeck(mode Mode) []Card
//       Mazo completo sin barajar con IDs 1..N: 176 en no_mercy (v3), 108
//       en classic (ver docs/ARQUITECTURA.md, seccion v3).
//   func NewGame(players []PlayerInit, opts Options, rng *rand.Rand) (*Game, []Event, error)
//       Valida 2..6 jugadores y opts.Mode (vacio -> DefaultMode), baraja,
//       reparte HandSize, voltea carta inicial (solo numero), Turn=0,
//       Direction=+1. Si TimerMinutes > 0: Clock{Enabled, RemainingMs =
//       minutos*60000, RefMs = NowMs}.
//   func (g *Game) Tick(nowMs int64) []Event
//       Asienta el reloj: descuenta el tiempo transcurrido desde RefMs que no
//       cae dentro de la pausa (hasta PausedUntilMs), RefMs = nowMs. Si llega
//       a 0 con la partida en curso, la termina por tiempo (EvTimeUp + EvWin).
//       Sin reloj o partida terminada: no hace nada. nowMs menor que RefMs se
//       trata como RefMs (nunca suma tiempo). La web llama Tick(now) SIEMPRE
//       antes de Apply; Apply usa Clock.RefMs como "ahora" para las pausas.
//   func (g *Game) RemainingMs(nowMs int64) int64
//       Tiempo restante a nowMs sin mutar (para mostrar). -1 si no hay reloj.
//   func (g *Game) Paused(nowMs int64) bool
//   func (g *Game) Rule7Active() bool   // v4: House.Rule7Swap; si House nil: modo no_mercy
//   func (g *Game) Rule0Active() bool   // v4: House.Rule0Rotate; si House nil: modo no_mercy
//   func (g *Game) MercyLimit() int
//       30 en no_mercy, 0 (sin limite) en classic.
//   func (g *Game) GameMode() Mode   // Mode con default para estados viejos
//   func (g *Game) Apply(seat int, a Action, rng *rand.Rand) ([]Event, error)
//       Valida y aplica la accion del asiento seat. Atomico: con error no muta.
//       ActPlay de un asiento que no es el Actor con OutOfTurnPenalty activo:
//       NO juega la carta, el jugador roba OutOfTurnPenal (Piedad en no_mercy),
//       EvOutOfTurn, y devuelve nil (exito). Sin la opcion: ErrNotYourTurn.
//   func (g *Game) Actor() int
//   func (g *Game) Top() Card
//   func (g *Game) CanPlay(seat int, c Card) bool
//   func (g *Game) PlayableIDs(seat int) map[int]bool
//   func (g *Game) AliveCount() int
//   func (g *Game) Clone() *Game
//   func (c Card) IsWild() bool
//   func (c Card) DrawValue() int       // 2,4,4,6,8(reverse_draw8),10,4(wild_draw4) o 0
//   func (c Card) Points() int          // numero=valor (0-10); accion con color=20; comodin=50
//   func (c Card) Label() string        // texto corto ASCII: "7", "+4", "SALTO", "COMODIN"
//   func (c Card) Name() string         // nombre accesible ASCII: "Rojo 7", "Comodin +4"
//   func ColorName(c Color) string      // "Rojo", "Amarillo", "Verde", "Azul"
//   func BotNext(g *Game, rng *rand.Rand) (seat int, a Action, ok bool)
//       Nunca propone jugar fuera de turno.
//
// API v5 (temporizador de turno, ver turn.go):
//
//   func (g *Game) TurnTimerOn() bool
//   func (g *Game) TurnLeftMs(nowMs int64) int64   // -1 sin temporizador
//   func (g *Game) TurnExpired(nowMs int64) bool
//   func (g *Game) ExpireTurn(rng *rand.Rand) ([]Event, bool)
//       Usa Clock.RefMs como "ahora" (llamar Tick antes). Si vencio el turno
//       del Actor: pierde el turno y roba TurnTimeoutPenal (mas el acumulado
//       si lo habia); un comodin sin color recibe uno automatico, la ruleta
//       elige un color al azar y el 7 no intercambia.
