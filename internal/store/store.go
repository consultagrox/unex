// Package store es la capa de persistencia SQLite (driver modernc.org/sqlite).
//
// CONTRATO COMPARTIDO (definido por el arquitecto). La capa web depende de
// la interfaz Store y de estos modelos; el subagente db-architect implementa
// SQLiteStore en otros archivos del paquete.
//
// El store NO conoce las reglas del juego: guarda el estado de la partida como
// JSON opaco (games.state_json) y ofrece UpdateGame para aplicar una mutacion
// dentro de una transaccion atomica.
package store

import (
	"context"
	"errors"
	"time"
)

// Estados de sala.
const (
	RoomLobby    = "lobby"
	RoomPlaying  = "playing"
	RoomFinished = "finished"
)

// Modos de juego (mismos valores que engine.Mode; el store no importa engine).
const (
	ModeClassic  = "classic"
	ModeNoMercy  = "no_mercy"
	DefaultMode  = ModeNoMercy
	DefaultTimer = 15 // minutos
)

// TimerOptions son los unicos valores validos de MatchTimerMinutes (0 = sin limite).
var TimerOptions = []int{0, 5, 10, 15, 20}

// TurnTimerOptions son los unicos valores validos de TurnTimerSeconds (0 =
// sin limite por turno).
var TurnTimerOptions = []int{0, 15, 30, 60}

// DefaultTurnTimer es el tiempo por turno de una sala nueva (segundos).
const DefaultTurnTimer = 30

// MaxChatText es el largo maximo de un mensaje de chat, en caracteres.
const MaxChatText = 200

// RoomConfig es la configuracion de sala elegida por el host.
type RoomConfig struct {
	GameMode          string // ModeClassic | ModeNoMercy
	MatchTimerMinutes int    // uno de TimerOptions
	OutOfTurnPenalty  bool   // castigo por tirar fuera de turno
	Rule7Swap         bool   // v4: regla opcional 7 intercambia mano (default false)
	Rule0Rotate       bool   // v4: regla opcional 0 rota manos (default false)
	TurnTimerSeconds  int    // v5: uno de TurnTimerOptions (0 = sin limite por turno)
	SpecialWin        bool   // v7: regla opcional ganar con carta especial (default false)
	MaxPlayers        int    // v7: capacidad de la sala, MinRoomPlayers..MaxRoomPlayers
}

// Capacidad de sala (v7).
const (
	MinRoomPlayers     = 2
	MaxRoomPlayers     = 12
	DefaultRoomPlayers = 6
)

// DefaultRoomConfig devuelve la configuracion por defecto.
func DefaultRoomConfig() RoomConfig {
	return RoomConfig{GameMode: DefaultMode, MatchTimerMinutes: DefaultTimer, OutOfTurnPenalty: true, TurnTimerSeconds: DefaultTurnTimer, MaxPlayers: DefaultRoomPlayers}
}

// ClockState es el espejo en columnas del reloj de partida (la verdad vive en
// el estado del engine; estas columnas permiten consultar sin decodificar JSON).
type ClockState struct {
	Enabled       bool  // false -> remaining_ms NULL
	RemainingMs   int64 // restante al instante RefMs
	RefMs         int64 // unix ms del ultimo asentamiento
	PausedUntilMs int64 // unix ms; 0 si no hay pausa
}

// Estados de partida.
const (
	GamePlaying  = "playing"
	GameFinished = "finished"
)

// Errores del store. Siempre comparables con errors.Is.
var (
	ErrNotFound      = errors.New("store: no encontrado")
	ErrConflict      = errors.New("store: conflicto (duplicado o version desactualizada)")
	ErrRoomFull      = errors.New("store: sala llena")
	ErrNameTaken     = errors.New("store: nombre ya usado en la sala")
	ErrRoomStarted   = errors.New("store: la partida ya empezo")
	ErrInvalidConfig = errors.New("store: configuracion de sala invalida")
)

// Session es un navegador identificado por cookie HttpOnly.
// Solo se guarda el hash SHA-256 (hex) del token, nunca el token en claro.
type Session struct {
	ID        int64
	TokenHash string
	CreatedAt time.Time
}

// Room es una sala con codigo corto.
type Room struct {
	ID           int64
	Code         string // 4-6 caracteres A-Z/2-9, unico
	Status       string // RoomLobby | RoomPlaying | RoomFinished
	HostPlayerID int64
	Config       RoomConfig
	Theme        string // v11: diseno de la mesa (uno de Themes)
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Themes son los disenos de mesa (v11); el primero es el de por defecto.
var Themes = []string{"pano", "aurora", "nebulosa", "eclipse"}

// ValidTheme dice si t es un diseno de mesa conocido.
func ValidTheme(t string) bool {
	for _, v := range Themes {
		if v == t {
			return true
		}
	}
	return false
}

// Player es un asiento en una sala. SessionID es 0 para bots.
// Seat es 0..n-1 en orden de llegada y coincide con engine.Player.Seat.
type Player struct {
	ID        int64
	RoomID    int64
	SessionID int64
	Name      string
	IsBot     bool
	Seat      int
	CreatedAt time.Time
	// v6: avatar (claves de la lista de la web; vacio = por defecto).
	AvatarIcon  string
	AvatarColor string
}

// Game es una partida de una sala. State es el JSON opaco del engine.
type Game struct {
	ID        int64
	RoomID    int64
	State     []byte
	Version   int64 // se incrementa en cada UpdateGame
	Status    string
	Winner    int    // asiento ganador, -1 si no hay
	GameMode  string // copia del modo de la sala al iniciar
	Clock     ClockState
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewEvent es un evento a insertar (Seq lo asigna el store).
type NewEvent struct {
	Type string
	Seat int
	Text string
}

// GameEvent es un evento persistido del historial.
type GameEvent struct {
	ID        int64
	GameID    int64
	Seq       int64 // 1..N por partida, sin huecos
	Type      string
	Seat      int
	Text      string
	CreatedAt time.Time
}

// ChatMessage es un mensaje del chat de una sala (v5).
type ChatMessage struct {
	ID        int64 // creciente por BD: el cliente deduplica por ID
	RoomID    int64
	PlayerID  int64
	Seat      int
	Name      string
	Text      string
	CreatedAt time.Time
}

// MutateResult es lo que devuelve una MutateFunc exitosa.
type MutateResult struct {
	State    []byte // nuevo estado (no vacio)
	Events   []NewEvent
	Finished bool
	Winner   int        // asiento o -1
	Clock    ClockState // se guarda en las columnas del reloj
}

// MutateFunc recibe el estado actual y devuelve el resultado. Si devuelve
// error la transaccion se revierte y UpdateGame devuelve ese mismo error sin
// envolver de forma que errors.Is siga funcionando.
type MutateFunc func(state []byte) (MutateResult, error)

// Store es la interfaz de persistencia que usa la capa web.
type Store interface {
	// Sesiones.
	CreateSession(ctx context.Context, tokenHash string) (Session, error)
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error)

	// Salas y jugadores.
	// CreateRoom crea la sala y su primer jugador (host, Seat 0) en una sola
	// transaccion. Codigo duplicado -> ErrConflict (la web reintenta otro codigo).
	// cfg invalida (modo desconocido, timer fuera de TimerOptions) -> ErrInvalidConfig.
	CreateRoom(ctx context.Context, code string, hostSessionID int64, hostName string, cfg RoomConfig) (Room, Player, error)
	// UpdateRoomConfig cambia la configuracion; solo con la sala en lobby o
	// finished (si no, ErrRoomStarted). cfg invalida -> ErrInvalidConfig.
	UpdateRoomConfig(ctx context.Context, roomID int64, cfg RoomConfig) (Room, error)
	GetRoomByCode(ctx context.Context, code string) (Room, error)
	// SetRoomTheme cambia el diseno de la mesa en cualquier estado de la
	// sala (v11). Tema desconocido -> ErrInvalidConfig.
	SetRoomTheme(ctx context.Context, roomID int64, theme string) (Room, error)
	// AddPlayer agrega humano (sessionID > 0) o bot (sessionID == 0, isBot) con
	// el siguiente Seat libre, en transaccion. Errores: ErrRoomFull (maxPlayers),
	// ErrNameTaken, ErrRoomStarted (sala no esta en lobby), ErrConflict si esa
	// sesion ya tiene asiento.
	AddPlayer(ctx context.Context, roomID int64, sessionID int64, name string, isBot bool, maxPlayers int) (Player, error)
	ListPlayers(ctx context.Context, roomID int64) ([]Player, error) // ordenado por Seat
	GetPlayerBySession(ctx context.Context, roomID int64, sessionID int64) (Player, error)
	// SetPlayerAvatar cambia el avatar de un jugador de la sala (claves de
	// a lo sumo 16 caracteres ASCII; la web valida contra su lista).
	// Jugador inexistente o de otra sala -> ErrNotFound.
	SetPlayerAvatar(ctx context.Context, roomID, playerID int64, icon, color string) error

	// Partidas.
	// StartGame inserta una partida nueva con su estado inicial y eventos, y
	// pone la sala en RoomPlaying, todo en una transaccion. Si ya hay una
	// partida en curso -> ErrConflict.
	// gameMode y clock se guardan en las columnas de games.
	StartGame(ctx context.Context, roomID int64, state []byte, events []NewEvent, gameMode string, clock ClockState) (Game, error)
	// DecideRound inicia la primera ronda o registra un voto para la siguiente.
	DecideRound(ctx context.Context, roomID int64, vote RoundVote, deal DealFunc) (bool, error)
	ReserveSeat(ctx context.Context, gameID int64, p Player, cancel bool) error
	RoundStatus(ctx context.Context, gameID, sessionID, playerID int64) (RoundStatus, error)
	// GetCurrentGame devuelve la partida mas reciente de la sala (en curso o
	// terminada). ErrNotFound si nunca hubo.
	GetCurrentGame(ctx context.Context, roomID int64) (Game, error)
	// UpdateGame, en UNA transaccion de escritura (BEGIN IMMEDIATE): lee el
	// estado y version actuales, llama fn, guarda el nuevo estado con
	// version+1, inserta los eventos con Seq consecutivo y, si finished,
	// marca la partida terminada (winner) y la sala RoomFinished.
	UpdateGame(ctx context.Context, gameID int64, fn MutateFunc) (Game, error)
	UpdateGameAtVersion(ctx context.Context, gameID, expectedVersion int64, fn MutateFunc) (Game, error)
	// ListTimedGames devuelve las partidas en curso (status playing) con reloj
	// activo (remaining_ms no NULL), para el vigilante de tiempo de la web.
	ListTimedGames(ctx context.Context) ([]Game, error)
	// ListPlayingGames devuelve todas las partidas en curso (v5: el vigilante
	// revisa ademas el temporizador de turno, que vive en el estado JSON).
	ListPlayingGames(ctx context.Context) ([]Game, error)
	// ListRecentEvents devuelve los ultimos limit eventos en orden ascendente de Seq.
	ListRecentEvents(ctx context.Context, gameID int64, limit int) ([]GameEvent, error)

	// Chat (v5).
	// AddChatMessage guarda un mensaje del jugador (texto ya validado por la
	// web: 1..MaxChatText caracteres). Jugador inexistente o de otra sala ->
	// ErrNotFound.
	AddChatMessage(ctx context.Context, roomID, playerID int64, text string) (ChatMessage, error)
	// ListChatMessages devuelve, en orden ascendente de ID, los mensajes de la
	// sala con ID > afterID; si hay mas de limit, los ultimos limit.
	ListChatMessages(ctx context.Context, roomID, afterID int64, limit int) ([]ChatMessage, error)

	Close() error
}

// Constructor obligatorio (lo implementa db-architect):
//
//   func Open(path string) (*SQLiteStore, error)
//       Abre/crea la BD en modo WAL, busy_timeout, foreign_keys=ON,
//       ejecuta las migraciones embebidas (migrations/*.sql) y devuelve un
//       *SQLiteStore que implementa Store. path ":memory:" debe funcionar
//       para tests. Incluir: var _ Store = (*SQLiteStore)(nil)
