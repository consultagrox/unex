// Package view define los modelos de vista que la capa web (http-htmx)
// construye y que las plantillas (ui-responsive) renderizan.
//
// CONTRATO COMPARTIDO (definido por el arquitecto). Regla de seguridad:
// estos structs son lo UNICO que llega al navegador. Nunca incluir aqui
// cartas de manos ajenas: de los rivales solo se expone CardCount.
package view

// Card es una carta visible para el espectador (su propia mano o el tope).
type Card struct {
	ID       int
	Kind     string // engine.Kind: "number", "skip", "draw10", ...
	Color    string // "red" | "yellow" | "green" | "blue" | "wild"
	Label    string // texto corto de la cara: "7", "+4", "SALTO", "RULETA"
	Name     string // nombre accesible: "Rojo 7", "Comodin +10"
	Wild     bool
	Playable bool   // solo en la mano propia: se puede jugar ahora
	Tip      string // que hace al jugarla ("" en numeros sin efecto)
	Hint     string // solo en la mano propia: si se puede jugar ahora y si no, por que
}

// Seat es un jugador en la mesa tal como lo ve el espectador.
type Seat struct {
	Seat       int
	Name       string
	IsBot      bool
	IsMe       bool
	CardCount  int
	IsTurn     bool // tiene el turno (Game.Turn)
	IsActor    bool // se espera una accion suya ahora (Game.Actor())
	Eliminated bool
	Vulnerable bool // quedo con 1 carta sin cantar ULTIMA: se puede acusar
	CalledLast bool
	Danger     bool // MercyLimit > 0 y CardCount >= MercyLimit-5: cerca de la regla de Piedad
	Hit        bool // es el asiento afectado por el aviso vigente (pulso en su chip)
	IsWinner   bool
}

// LogEntry es una linea del historial corto.
type LogEntry struct {
	Seq  int64
	Text string
}

// Table es la mesa de juego personalizada para un espectador.
type Table struct {
	RoomCode string
	Version  int64  // version del estado (games.version)
	Phase    string // engine.Phase

	Me        Seat   // el espectador
	Opponents []Seat // resto de asientos en orden de turno empezando despues de Me
	Hand      []Card // mano propia ordenada por color y valor

	Top            Card   // carta del tope del descarte
	CurrentColor   string // color activo: "red" | "yellow" | "green" | "blue"
	CurrentColorES string // "Rojo", "Amarillo", ...
	Direction      int    // +1 horario, -1 antihorario
	PendingDraw    int    // acumulado +N (0 si no hay)
	StackMin       int    // valor minimo para apilar
	DrawPileCount  int
	ActorName      string // a quien se espera
	MercyLimit     int    // 30 en no_mercy; 0 = sin eliminacion (classic)

	// Modo y opciones de la partida.
	Mode             string // "classic" | "no_mercy"
	ModeLabel        string // "Clasico" | "Extremo"
	OutOfTurnPenalty bool   // si true, las cartas propias son clicables aunque no sea tu turno (castigo +2)
	Rule7Swap        bool   // v4: badge "7 intercambia"
	Rule0Rotate      bool   // v4: badge "0 rota"

	// Reloj de partida (el servidor es la fuente de verdad; app.js solo
	// interpola la cuenta regresiva entre actualizaciones).
	TimerEnabled   bool
	RemainingMs    int64  // restante a ServerNowMs (ya descontada la pausa)
	PausedUntilMs  int64  // unix ms; mientras ServerNowMs < PausedUntilMs el reloj esta congelado
	ServerNowMs    int64  // unix ms del servidor al renderizar
	Paused         bool   // ServerNowMs < PausedUntilMs
	ClockText      string // "mm:ss" a ServerNowMs (para render sin JS)
	ClockLow       bool   // RemainingMs <= 60000
	TurnLimitMs    int64  // v6: limite por turno (0 = sin limite)
	TurnDeadlineMs int64  // v6: unix ms en que vence el turno del Actor
	TurnLeftMs     int64  // v6: restante a ServerNowMs

	// Animacion del ultimo robo multiple (solo si sigue en curso al renderizar).
	DrawAnim *DrawAnim

	// Metadatos de animacion v3 (el cliente anima comparando el board
	// anterior con el nuevo; esto le dice origen y destino).
	Anim Anim

	// Aviso destacado para toda la sala (castigo fuera de turno, eliminacion,
	// fin por tiempo): texto del ultimo evento si es de ese tipo y reciente.
	Notice *Notice // nil si no hay aviso vigente

	// Acciones disponibles para el espectador (calculadas en el servidor).
	MyTurn      bool // soy el actor en PhasePlay
	CanDraw     bool
	DrawLabel   string // "Robar" o "Robar +N"
	CanPass     bool
	CanCallLast bool
	TurnHint    string // pista breve de que hacer en el propio turno ("" si no aplica)

	// Modales a mostrar al espectador.
	ChooseColor    bool   // eligio comodin: elegir color
	ChooseSwap     bool   // jugo un 7: elegir con quien intercambiar
	RouletteChoose bool   // es victima de la ruleta: elegir color
	SwapTargets    []Seat // asientos vivos distintos de Me
	Colors         []ColorOption

	Log []LogEntry // ultimos eventos, el mas reciente al final

	// Fin de partida / eliminacion.
	Finished      bool
	EndReason     string   // "empty_hand" | "last_alive" | "time_up"
	WinnerNames   []string // varios si hubo empate por tiempo
	WinnerName    string
	IWon          bool
	IAmEliminated bool
	IsHost        bool // puede cambiar las reglas de la revancha

	// Votacion de revancha (partida terminada): empieza cuando aceptan todos.
	RematchVoted   bool     // el espectador ya acepto
	RematchYes     int      // aceptaron (los bots siempre)
	RematchTotal   int      // jugadores
	RematchWaiting []string // humanos que faltan
	RematchLeftMs  int64    // ms hasta que vence el plazo (0 = sin votos)
	RematchFailed  bool     // vencio el plazo sin dos jugadores que aceptaran
}

// DrawAnim describe la animacion del ultimo robo multiple.
type DrawAnim struct {
	Seat      int
	Name      string
	IsMe      bool
	Count     int   // cartas robadas
	PerCardMs int   // 350
	DelayMs   int64 // ms desde ServerNowMs hasta que empieza (0 si ya empezo)
	LeftMs    int64 // ms que faltan para que termine
}

// Anim son los metadatos de animacion de la ultima accion (v3). Solo
// contienen informacion publica: la carta jugada ya es visible en el tope,
// y la carta devuelta por precoz solo se identifica si es del espectador.
type Anim struct {
	Version       int64 // games.version: el cliente no repite una animacion ya vista
	PlaySeat      int   // asiento que jugo la ultima carta (-1 si no aplica)
	PlayIsMe      bool
	PlayCardID    int  // ID de la carta del tope recien jugada (0 si no aplica)
	PlayExtra     int  // cuantas cartas extra se descartaron con ella (Descartar todo)
	PlayFresh     bool // la jugada ocurrio en esta version (animar); false = solo estado
	OOTSeat       int  // asiento castigado por precoz en esta version (-1 si no)
	OOTIsMe       bool
	OOTCardID     int   // solo si OOTIsMe: ID de la carta propia devuelta (para sacudirla)
	PausedUntilMs int64 // fin de la pausa del reloj (sincroniza la cascada de robo)
}

// Option es una opcion de un selector (modo, temporizador).
type Option struct {
	Value    string
	Label    string
	Selected bool
}

// RoomConfig es la configuracion de sala tal como se muestra/edita.
type RoomConfig struct {
	Mode             string
	ModeLabel        string
	TimerMinutes     int
	TimerLabel       string // "Sin limite" | "15 min"
	OutOfTurnPenalty bool
	Rule7Swap        bool // v4
	Rule0Rotate      bool // v4
	MercyLimit       int  // 30 o 0
	ModeOptions      []Option
	TimerOptions     []Option
	TurnSeconds      int      // v6: limite por turno (0 = sin limite)
	TurnLabel        string   // "Sin limite" | "30 s"
	TurnOptions      []Option // v6
}

// ColorOption es un boton del selector de color.
type ColorOption struct {
	Value  string // "red"
	Label  string // "Rojo"
	InHand int    // cartas de ese color en la mano propia (sin comodines)
}

// LobbyPlayer es un jugador en la sala de espera.
type LobbyPlayer struct {
	Seat   int
	Name   string
	IsBot  bool
	IsHost bool
	IsMe   bool
}

// Lobby es la sala de espera.
type Lobby struct {
	RoomCode   string
	Players    []LobbyPlayer
	IsHost     bool
	CanStart   bool // host y al menos MinPlayers
	CanAddBot  bool // host y hay lugar
	MinPlayers int
	MaxPlayers int
	Config     RoomConfig
	CanConfig  bool // host: puede cambiar la configuracion (POST /r/{code}/config)
}

// Home es la pantalla inicial (crear o unirse a sala).
type Home struct {
	Error string
	Name  string // nombre recordado
	Code  string // codigo prellenado (p.ej. /?code=ABCDE)
	// Opciones para crear sala (con la default seleccionada).
	ModeOptions      []Option
	TimerOptions     []Option
	TurnOptions      []Option // v6
	OutOfTurnPenalty bool     // default true
	Rule7Swap        bool     // v4: default false
	Rule0Rotate      bool     // v4: default false
}

// Board es el contenido intercambiable de la sala: exactamente uno de Lobby
// o Table es no nulo. Es el dato de la plantilla "board", que se usa en la
// pagina completa, en cada evento SSE y en las respuestas de los POST.
type Board struct {
	RoomCode string
	Lobby    *Lobby
	Table    *Table
	Left     bool // el espectador quedo fuera (revancha sin el)
}

// RoomPage es la pagina completa de una sala.
type RoomPage struct {
	RoomCode string
	MyName   string
	Board    Board
}

// Notice es el aviso de un evento especial, escrito para un espectador.
type Notice struct {
	ID     int64  // estable entre redibujados: el cliente anima solo ids nuevos
	Kind   string // engine.NoticeKind o "time_up" (clase CSS, icono, sonidos)
	Text   string // "Bot Beto te salto: pierdes el turno"
	Tone   string // "me" (te afecta), "mine" (lo hiciste tu), "other"
	Seat   int    // asiento a resaltar (-1 ninguno)
	Actor  int    // asiento que lo provoco (-1 ninguno; avatares)
	LeftMs int64  // ms que le quedan visible (0 = sin vencimiento)
}
