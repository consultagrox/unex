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
	Short    string // cinta de la cara: "SALTA", "TOMA 2"; vacio en numeros
	Wild     bool
	Playable bool // solo en la mano propia: se puede jugar ahora
	// v6: Tip describe lo que hara la carta si la juegas ahora (o por que no
	// se puede). Solo en la mano propia y en tu turno; vacio en otro caso.
	Tip string
}

// Avatar es el avatar elegido por un jugador (v6). Icon es el emoji ya
// resuelto (vacio = inicial del nombre); Color es la clave de color
// (vacio = color del asiento), que la plantilla usa como clase avc-<Color>.
type Avatar struct {
	Key   string // clave validada del dibujo en avatars.svg
	Icon  string
	Color string
}

// AvatarOption es una opcion del selector de avatar.
type AvatarOption struct {
	Key      string // clave enviada en el formulario ("" = por defecto)
	Emoji    string // icono (solo en las opciones de icono)
	Label    string // nombre accesible
	Selected bool
}

// AvatarPicker es el formulario para personalizar el avatar propio.
type AvatarPicker struct {
	RoomCode string
	Name     string
	Seat     int
	Av       Avatar
	Icons    []AvatarOption
	Colors   []AvatarOption
}

// HelpCard es una entrada de la ayuda: una carta de ejemplo con su
// descripcion y en que modos existe.
type HelpCard struct {
	Card    Card
	Title   string
	Text    string
	Modes   string // "all" | "classic" | "no_mercy" | "house" (regla opcional)
	ModeTag string // texto de la etiqueta: "Ambos", "Clasico", "Extremo", "Opcional"
	Group   string // v9: titulo de grupo que empieza en esta carta ("" = sigue el anterior)
}

// Help es el contenido del panel de ayuda.
type Help struct {
	Cards []HelpCard
}

// Seat es un jugador en la mesa tal como lo ve el espectador.
type Seat struct {
	Votes      int
	Voted      bool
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
	IsWinner   bool
	Av         Avatar   // v6
	Pos        *SeatPos // v7: posicion en el arco en mesas de 6 o mas rivales (nil = por clase CSS)
}

// SeatPos es el punto del arco de un rival en una mesa grande (v7): coseno y
// seno del angulo para pantallas anchas (D) y telefono vertical (M).
type SeatPos struct {
	DCos, DSin, MCos, MSin float64
}

// LogEntry es una linea del historial corto.
type LogEntry struct {
	RouletteResult bool
	Type           string
	Seat           int
	Seq            int64
	Text           string
}

// Table es la mesa de juego personalizada para un espectador.
type Table struct {
	RematchVotes, RematchNeeded, Waiting int
	RematchVoted, Reserved, CanReserve   bool

	Exit                string
	Expelled            bool
	VotesNeeded         int
	RaceUntil, RaceLeft int64
	RaceSeat            int
	RaceName            string
	TimedUNO            bool
	RoomCode            string
	Theme               string     // v11: diseno de la mesa (pano | aurora | nebulosa | eclipse)
	Themes              []ThemeOpt // v11: opciones del selector
	CanTheme            bool       // v11: anfitrion jugando: puede cambiar el diseno
	CanEarlyUNO         bool
	GameID              int64  // v5: id de la partida (el cliente detecta un reparto nuevo)
	Version             int64  // version del estado (games.version)
	Phase               string // engine.Phase

	Spectator bool   // v7: quien mira no juega: Me vacio, todos en Opponents, sin mano ni acciones
	Me        Seat   // el espectador
	Opponents []Seat // resto de asientos en orden de turno empezando despues de Me
	Hand      []Card // mano propia ordenada por color y valor

	Top            Card   // carta del tope del descarte
	CurrentColor   string // color activo: "red" | "yellow" | "green" | "blue"
	CurrentColorES string // "Rojo", "Amarillo", ...
	Direction      int    // +1 horario, -1 antihorario
	PendingDraw    int    // acumulado +N (0 si no hay)
	StackDepth     int    // cartas que forman el acumulado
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
	SpecialWin       bool   // v7: se puede ganar con carta especial

	// Reloj de partida (el servidor es la fuente de verdad; app.js solo
	// interpola la cuenta regresiva entre actualizaciones).
	TimerEnabled  bool
	RemainingMs   int64  // restante a ServerNowMs (ya descontada la pausa)
	PausedUntilMs int64  // unix ms; mientras ServerNowMs < PausedUntilMs el reloj esta congelado
	ServerNowMs   int64  // unix ms del servidor al renderizar
	Paused        bool   // ServerNowMs < PausedUntilMs
	ClockText     string // "mm:ss" a ServerNowMs (para render sin JS)
	ClockLow      bool   // RemainingMs <= 60000

	// Temporizador de turno (v5). TurnLeftMs es lo que le queda al Actor a
	// ServerNowMs (0..TurnMs); app.js lo interpola con TurnDeadlineMs.
	TurnTimerOn    bool
	TurnMs         int64
	TurnLeftMs     int64
	TurnDeadlineMs int64
	TurnSecText    string // segundos restantes (render sin JS)

	// Animacion del ultimo robo multiple (solo si sigue en curso al renderizar).
	DrawAnim *DrawAnim
	Reveal   *Reveal // ventana de la ultima ruleta (unos segundos despues)

	// Metadatos de animacion v3 (el cliente anima comparando el board
	// anterior con el nuevo; esto le dice origen y destino).
	Anim Anim

	// Aviso destacado para toda la sala (castigo fuera de turno, eliminacion,
	// fin por tiempo): texto del ultimo evento si es de ese tipo y reciente.
	Alert     string
	AlertKind string // "out_of_turn" | "eliminated" | "time_up" | "turn_timeout"

	// Acciones disponibles para el espectador (calculadas en el servidor).
	MyTurn      bool // soy el actor en PhasePlay
	CanDraw     bool
	DrawLabel   string // "Robar" o "Robar +N"
	CanPass     bool
	CanCallLast bool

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
	WinnerSeats   []Seat
	IWon          bool
	IAmEliminated bool
	IsHost        bool // puede iniciar revancha
}

// Reveal es la ventana de la ultima ruleta de color: las cartas en el
// orden en que salieron, con la ultima marcada. Las caras (Cards) solo van
// a la victima; los demas ven cuantas fueron y en cual salio el color.
type Reveal struct {
	Key       string // "asiento-ms": cada ruleta se muestra una sola vez
	Seat      int
	Name      string
	IsMe      bool
	Color     string // color elegido: "red" | "yellow" | "green" | "blue"
	ColorName string
	Count     int
	Items     []RevealItem
	IDs       string // IDs en orden separados por espacio (solo la victima)
	Found     bool   // la ultima carta es del color elegido
	Mercy     bool   // llego al limite y quedo eliminada
	WaitMs    int64  // ms hasta que termina la animacion del robo
}

// RevealItem es una carta de la ruleta: N es su orden (1 = la primera que
// salio). Card es nil para quien no es la victima (se ve el dorso).
type RevealItem struct {
	N    int
	Card *Card
	Last bool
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
	Rule7Swap        bool   // v4
	Rule0Rotate      bool   // v4
	TurnSeconds      int    // v5: segundos por turno (0 = sin limite)
	TurnLabel        string // v5: "30 s" | "Sin limite"
	MercyLimit       int    // 30 o 0
	ModeOptions      []Option
	TimerOptions     []Option
	TurnOptions      []Option // v5
	SpecialWin       bool     // v7: regla opcional ganar con carta especial
	MaxPlayers       int      // v7: capacidad de la sala
	PlayersOptions   []Option // v7: capacidades elegibles (2..12)
}

// ColorOption es un boton del selector de color.
type ColorOption struct {
	Value string // "red"
	Label string // "Rojo"
}

// LobbyPlayer es un jugador en la sala de espera.
type LobbyPlayer struct {
	Seat   int
	Name   string
	IsBot  bool
	IsHost bool
	IsMe   bool
	Av     Avatar // v6
}

// Lobby es la sala de espera.
type Lobby struct {
	RoomCode   string
	Theme      string     // v11: diseno de la mesa
	Themes     []ThemeOpt // v11: opciones del selector
	CanTheme   bool       // v11: anfitrion: puede cambiar el diseno
	Players    []LobbyPlayer
	IsHost     bool
	CanStart   bool // host y al menos MinPlayers
	CanAddBot  bool // host y hay lugar
	MinPlayers int
	MaxPlayers int
	Config     RoomConfig
	CanConfig  bool // host: puede cambiar la configuracion (POST /r/{code}/config)
	Spectator  bool // v7: quien mira no es miembro de la sala
	CanJoin    bool // v7: espectador y hay lugar: puede unirse
}

// Home es la pantalla inicial (crear o unirse a sala).
type Home struct {
	Help  Help // v6: panel de ayuda
	Error string
	Name  string // nombre recordado
	Code  string // codigo prellenado (p.ej. /?code=ABCDE)
	// Opciones para crear sala (con la default seleccionada).
	ModeOptions      []Option
	TimerOptions     []Option
	TurnOptions      []Option // v5: tiempo por turno (default 30 s)
	OutOfTurnPenalty bool     // default true
	Rule7Swap        bool     // v4: default false
	Rule0Rotate      bool     // v4: default false
	SpecialWin       bool     // v7: default false
	PlayersOptions   []Option // v7: capacidad de la sala (default 6)
	// v8: tarjetas grandes de "Elige tu modo" (mismo orden que ModeOptions).
	ModeCards []ModeCard
	// Avatar a elegir al unirse (prellenado con el ultimo usado).
	Avatar AvatarPicker
	// Invite describe la sala del enlace de invitacion (nil sin codigo o
	// si la sala no existe).
	Invite *Invite
}

// Invite resume la sala a la que invitan: quien la creo, el modo y
// quienes ya estan.
type Invite struct {
	NextGame  int64
	Reserved  bool
	Host      string
	ModeLabel string
	Players   []InvitePlayer
	Count     int
	Max       int
	Watch     bool // llena o en juego: se entra a mirar
}

// InvitePlayer es un jugador ya sentado en la sala invitada.
type InvitePlayer struct {
	Name  string
	Seat  int
	Av    Avatar
	IsBot bool
}

// ModeCard es una tarjeta del selector de modo del inicio (v8): radio
// name="mode" con titulo, bajada y un abanico de cartas de muestra.
type ModeCard struct {
	Value    string
	Title    string
	Sub      string
	Selected bool
	Art      []Card
}

// Board es el contenido intercambiable de la sala: exactamente uno de Lobby
// o Table es no nulo. Es el dato de la plantilla "board", que se usa en la
// pagina completa, en cada evento SSE y en las respuestas de los POST.
// ThemeOpt es un diseno de mesa del selector del anfitrion (v11).
type ThemeOpt struct {
	Value    string
	Label    string
	Selected bool
}

type Board struct {
	RoomCode string
	Lobby    *Lobby
	Table    *Table
}

// EmojiGroup es una pestana del selector de emojis del chat (v13).
type EmojiGroup struct {
	Key    string   // id de la seccion: "faces", "hands", "game"
	Label  string   // nombre accesible de la pestana
	Emojis []string // emojis del grupo; el primero es el icono de la pestana
}

// RoomPage es la pagina completa de una sala.
type RoomPage struct {
	RoomCode  string
	MyName    string
	Board     Board
	Emojis    []EmojiGroup // v13: selector de emojis del chat, por grupos
	Quick     []string     // v5: reacciones rapidas (se envian con un toque)
	Spectator bool         // v7: mira la sala sin ser miembro (chat solo lectura)
	Help      Help         // v6: panel de ayuda (que hace cada carta)
	Avatar    AvatarPicker // v6: selector del avatar propio
}

// ChatMessage es un mensaje del chat tal como lo ve un jugador (v5). Text
// es texto plano: la plantilla lo escapa.
type ChatMessage struct {
	ID     int64
	Seat   int
	Name   string
	Text   string
	IsMe   bool
	AtMs   int64  // unix ms (app.js lo muestra en hora local)
	AtText string // "HH:MM" UTC, para render sin JS
	Emoji  bool   // el mensaje es solo emojis: se muestra grande
	Av     Avatar // v6: avatar actual del autor
}

// ChatBatch es el dato de la plantilla "chatmsgs" (lista de <li>).
type ChatBatch struct {
	Messages []ChatMessage
}
