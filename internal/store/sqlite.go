package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// SQLiteStore implementa Store sobre SQLite (modernc.org/sqlite, sin CGO).
// Usa una sola conexion: las transacciones de escritura quedan serializadas
// por el pool de database/sql y nunca compiten por el lock de SQLite.
type SQLiteStore struct {
	db *sql.DB
}

var _ Store = (*SQLiteStore)(nil)

// Open abre o crea la BD en path, aplica los PRAGMA (WAL, busy_timeout,
// foreign_keys, synchronous) y ejecuta las migraciones embebidas pendientes.
// path ":memory:" abre una BD en memoria (sin WAL) util para tests.
func Open(path string) (*SQLiteStore, error) {
	return openUpTo(path, 0)
}

// openUpTo abre la BD aplicando solo las migraciones con version <= maxVersion
// (0 = todas). Los tests lo usan para crear una BD de una version anterior.
func openUpTo(path string, maxVersion int) (*SQLiteStore, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("store: ruta de base de datos vacia")
	}
	if strings.ContainsRune(path, '?') {
		return nil, errors.New("store: la ruta de base de datos no puede contener '?'")
	}
	db, err := sql.Open("sqlite", buildDSN(path))
	if err != nil {
		return nil, fmt.Errorf("store: abrir bd: %w", err)
	}
	// Un unico escritor (y lector): con :memory: ademas es imprescindible para
	// que todas las consultas vean la misma BD.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)

	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: conectar bd: %w", err)
	}
	s := &SQLiteStore{db: db}
	if err := s.migrate(ctx, maxVersion); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// buildDSN arma el DSN de modernc con los PRAGMA por conexion.
//
// Se usa la ruta tal cual (sin prefijo "file:") para que modernc separe los
// parametros y abra el archivo como nombre plano: asi funcionan rutas de
// Windows con barra invertida, espacios o '%' sin escaparlas como URI.
// Los parametros son los mismos del DSN documentado en ARQUITECTURA.md.
func buildDSN(path string) string {
	const common = "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate"
	if path == ":memory:" {
		// En memoria journal_mode WAL no aplica; se omite.
		return ":memory:?" + common
	}
	return path + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&" + common
}

// Close cierra la BD.
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

// ---------------------------------------------------------------------------
// Migraciones
// ---------------------------------------------------------------------------

type migration struct {
	version int
	name    string
}

// listMigrations devuelve los archivos NNN_*.sql ordenados por numero.
func listMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("store: leer migraciones: %w", err)
	}
	var out []migration
	seen := map[int]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(e.Name(), "_")
		if !ok {
			return nil, fmt.Errorf("store: migracion sin numero: %s", e.Name())
		}
		v, err := strconv.Atoi(prefix)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("store: numero de migracion invalido: %s", e.Name())
		}
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("store: migraciones con el mismo numero: %s y %s", prev, e.Name())
		}
		seen[v] = e.Name()
		out = append(out, migration{version: v, name: e.Name()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// migrate aplica cada migracion pendiente en su propia transaccion y la
// registra en schema_migrations. Es idempotente al reabrir la BD.
// maxVersion > 0 limita las migraciones a las de version <= maxVersion.
func (s *SQLiteStore) migrate(ctx context.Context, maxVersion int) error {
	if _, err := s.db.ExecContext(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (
		    version    INTEGER PRIMARY KEY,
		    applied_at INTEGER NOT NULL
		) STRICT`); err != nil {
		return fmt.Errorf("store: crear schema_migrations: %w", err)
	}
	migs, err := listMigrations()
	if err != nil {
		return err
	}
	for _, m := range migs {
		if maxVersion > 0 && m.version > maxVersion {
			break
		}
		if err := s.applyMigration(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) applyMigration(ctx context.Context, m migration) error {
	body, err := migrationsFS.ReadFile("migrations/" + m.name)
	if err != nil {
		return fmt.Errorf("store: leer %s: %w", m.name, err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: iniciar migracion %s: %w", m.name, err)
	}
	defer tx.Rollback()

	var n int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, m.version).Scan(&n); err != nil {
		return fmt.Errorf("store: consultar migracion %s: %w", m.name, err)
	}
	if n > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return fmt.Errorf("store: aplicar migracion %s: %w", m.name, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
		m.version, nowMs()); err != nil {
		return fmt.Errorf("store: registrar migracion %s: %w", m.name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: confirmar migracion %s: %w", m.name, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Utilidades
// ---------------------------------------------------------------------------

// nowMs devuelve la hora actual en milisegundos unix UTC (formato de fechas
// en toda la BD).
func nowMs() int64 { return time.Now().UTC().UnixMilli() }

// fromMs convierte milisegundos unix a time.Time UTC.
func fromMs(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

// isUniqueViolation detecta violaciones UNIQUE / PRIMARY KEY de modernc.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return true
		}
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// notFound traduce sql.ErrNoRows a ErrNotFound.
func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// boolToInt convierte a 0/1 para columnas INTEGER booleanas.
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// validMode indica si mode es un modo de juego conocido.
func validMode(mode string) bool {
	return mode == ModeClassic || mode == ModeNoMercy
}

// validateConfig valida la configuracion de sala antes de tocar la BD (los
// CHECK de la tabla son la segunda linea de defensa).
func validateConfig(cfg RoomConfig) error {
	if !validMode(cfg.GameMode) {
		return fmt.Errorf("%w: modo %q desconocido", ErrInvalidConfig, cfg.GameMode)
	}
	if !slices.Contains(TimerOptions, cfg.MatchTimerMinutes) {
		return fmt.Errorf("%w: temporizador %d fuera de las opciones", ErrInvalidConfig, cfg.MatchTimerMinutes)
	}
	if !slices.Contains(TurnTimerOptions, cfg.TurnTimerSeconds) {
		return fmt.Errorf("%w: tiempo por turno %d fuera de las opciones", ErrInvalidConfig, cfg.TurnTimerSeconds)
	}
	if cfg.MaxPlayers < MinRoomPlayers || cfg.MaxPlayers > MaxRoomPlayers {
		return fmt.Errorf("%w: capacidad %d fuera de %d..%d", ErrInvalidConfig, cfg.MaxPlayers, MinRoomPlayers, MaxRoomPlayers)
	}
	return nil
}

// clockArgs devuelve los valores de las columnas del reloj
// (remaining_ms, clock_ref_ms, paused_until). Sin reloj remaining_ms es NULL.
func clockArgs(c ClockState) (any, int64, int64, error) {
	if c.RefMs < 0 || c.PausedUntilMs < 0 {
		return nil, 0, 0, errors.New("store: reloj con tiempos negativos")
	}
	var remaining any
	if c.Enabled {
		remaining = c.RemainingMs
	}
	return remaining, c.RefMs, c.PausedUntilMs, nil
}

// nullableSession devuelve NULL para 0 (bots).
func nullableSession(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

// ---------------------------------------------------------------------------
// Sesiones
// ---------------------------------------------------------------------------

// CreateSession registra una sesion nueva. Hash duplicado -> ErrConflict.
func (s *SQLiteStore) CreateSession(ctx context.Context, tokenHash string) (Session, error) {
	if tokenHash == "" {
		return Session{}, errors.New("store: hash de token vacio")
	}
	now := nowMs()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, created_at) VALUES (?, ?)`, tokenHash, now)
	if err != nil {
		if isUniqueViolation(err) {
			return Session{}, ErrConflict
		}
		return Session{}, fmt.Errorf("store: crear sesion: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Session{}, fmt.Errorf("store: id de sesion: %w", err)
	}
	return Session{ID: id, TokenHash: tokenHash, CreatedAt: fromMs(now)}, nil
}

// GetSessionByTokenHash busca una sesion por hash. ErrNotFound si no existe.
func (s *SQLiteStore) GetSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error) {
	var sess Session
	var created int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, token_hash, created_at FROM sessions WHERE token_hash = ?`, tokenHash).
		Scan(&sess.ID, &sess.TokenHash, &created)
	if err != nil {
		return Session{}, notFound(err)
	}
	sess.CreatedAt = fromMs(created)
	return sess, nil
}

// ---------------------------------------------------------------------------
// Salas y jugadores
// ---------------------------------------------------------------------------

const roomCols = `id, code, status, COALESCE(host_player_id, 0),
	game_mode, match_timer_minutes, out_of_turn_penalty, rule_7_swap, rule_0_rotate,
	turn_timer_seconds, special_win, max_players, table_theme, created_at, updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRoom(r rowScanner) (Room, error) {
	var room Room
	var penalty, rule7, rule0, special int
	var created, updated int64
	if err := r.Scan(&room.ID, &room.Code, &room.Status, &room.HostPlayerID,
		&room.Config.GameMode, &room.Config.MatchTimerMinutes, &penalty,
		&rule7, &rule0, &room.Config.TurnTimerSeconds, &special, &room.Config.MaxPlayers,
		&room.Theme, &created, &updated); err != nil {
		return Room{}, err
	}
	room.Config.OutOfTurnPenalty = penalty != 0
	room.Config.Rule7Swap = rule7 != 0
	room.Config.Rule0Rotate = rule0 != 0
	room.Config.SpecialWin = special != 0
	room.CreatedAt = fromMs(created)
	room.UpdatedAt = fromMs(updated)
	return room, nil
}

const playerCols = `id, room_id, COALESCE(session_id, 0), name, is_bot, seat, created_at,
	avatar_icon, avatar_color`

func scanPlayer(r rowScanner) (Player, error) {
	var p Player
	var isBot int
	var created int64
	if err := r.Scan(&p.ID, &p.RoomID, &p.SessionID, &p.Name, &isBot, &p.Seat, &created,
		&p.AvatarIcon, &p.AvatarColor); err != nil {
		return Player{}, err
	}
	p.IsBot = isBot != 0
	p.CreatedAt = fromMs(created)
	return p, nil
}

// CreateRoom crea la sala con su configuracion, el host (Seat 0) y fija
// host_player_id en una transaccion. Codigo duplicado -> ErrConflict;
// cfg invalida -> ErrInvalidConfig.
func (s *SQLiteStore) CreateRoom(ctx context.Context, code string, hostSessionID int64, hostName string, cfg RoomConfig) (Room, Player, error) {
	if code == "" || hostName == "" || hostSessionID <= 0 {
		return Room{}, Player{}, errors.New("store: datos de sala invalidos")
	}
	if err := validateConfig(cfg); err != nil {
		return Room{}, Player{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Room{}, Player{}, fmt.Errorf("store: iniciar tx: %w", err)
	}
	defer tx.Rollback()

	now := nowMs()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO rooms (code, status, game_mode, match_timer_minutes, out_of_turn_penalty,
		                    rule_7_swap, rule_0_rotate, turn_timer_seconds, special_win, max_players,
		                    created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		code, RoomLobby, cfg.GameMode, cfg.MatchTimerMinutes, boolToInt(cfg.OutOfTurnPenalty),
		boolToInt(cfg.Rule7Swap), boolToInt(cfg.Rule0Rotate), cfg.TurnTimerSeconds,
		boolToInt(cfg.SpecialWin), cfg.MaxPlayers, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			return Room{}, Player{}, ErrConflict
		}
		return Room{}, Player{}, fmt.Errorf("store: crear sala: %w", err)
	}
	roomID, err := res.LastInsertId()
	if err != nil {
		return Room{}, Player{}, fmt.Errorf("store: id de sala: %w", err)
	}
	res, err = tx.ExecContext(ctx,
		`INSERT INTO players (room_id, session_id, name, is_bot, seat, created_at)
		 VALUES (?, ?, ?, 0, 0, ?)`,
		roomID, hostSessionID, hostName, now)
	if err != nil {
		return Room{}, Player{}, fmt.Errorf("store: crear host: %w", err)
	}
	playerID, err := res.LastInsertId()
	if err != nil {
		return Room{}, Player{}, fmt.Errorf("store: id de host: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE rooms SET host_player_id = ? WHERE id = ?`, playerID, roomID); err != nil {
		return Room{}, Player{}, fmt.Errorf("store: asignar host: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Room{}, Player{}, fmt.Errorf("store: confirmar sala: %w", err)
	}
	room := Room{
		ID: roomID, Code: code, Status: RoomLobby, HostPlayerID: playerID, Config: cfg, Theme: Themes[0],
		CreatedAt: fromMs(now), UpdatedAt: fromMs(now),
	}
	host := Player{
		ID: playerID, RoomID: roomID, SessionID: hostSessionID, Name: hostName,
		IsBot: false, Seat: 0, CreatedAt: fromMs(now),
	}
	return room, host, nil
}

// UpdateRoomConfig cambia la configuracion de la sala en una transaccion.
// Solo con la sala en lobby o finished (si no, ErrRoomStarted); cfg invalida
// -> ErrInvalidConfig; sala inexistente -> ErrNotFound.
func (s *SQLiteStore) UpdateRoomConfig(ctx context.Context, roomID int64, cfg RoomConfig) (Room, error) {
	if roomID <= 0 {
		return Room{}, ErrNotFound
	}
	if err := validateConfig(cfg); err != nil {
		return Room{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Room{}, fmt.Errorf("store: iniciar tx: %w", err)
	}
	defer tx.Rollback()

	var status string
	if err := tx.QueryRowContext(ctx,
		`SELECT status FROM rooms WHERE id = ?`, roomID).Scan(&status); err != nil {
		return Room{}, notFound(err)
	}
	if status != RoomLobby && status != RoomFinished {
		return Room{}, ErrRoomStarted
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE rooms SET game_mode = ?, match_timer_minutes = ?, out_of_turn_penalty = ?,
		                  rule_7_swap = ?, rule_0_rotate = ?, turn_timer_seconds = ?,
		                  special_win = ?, max_players = ?, updated_at = ?
		 WHERE id = ?`,
		cfg.GameMode, cfg.MatchTimerMinutes, boolToInt(cfg.OutOfTurnPenalty),
		boolToInt(cfg.Rule7Swap), boolToInt(cfg.Rule0Rotate), cfg.TurnTimerSeconds,
		boolToInt(cfg.SpecialWin), cfg.MaxPlayers, nowMs(), roomID); err != nil {
		return Room{}, fmt.Errorf("store: actualizar configuracion: %w", err)
	}
	room, err := scanRoom(tx.QueryRowContext(ctx,
		`SELECT `+roomCols+` FROM rooms WHERE id = ?`, roomID))
	if err != nil {
		return Room{}, fmt.Errorf("store: leer sala: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Room{}, fmt.Errorf("store: confirmar configuracion: %w", err)
	}
	return room, nil
}

// SetRoomTheme cambia el diseno de la mesa (v11).
func (s *SQLiteStore) SetRoomTheme(ctx context.Context, roomID int64, theme string) (Room, error) {
	if roomID <= 0 {
		return Room{}, ErrNotFound
	}
	if !ValidTheme(theme) {
		return Room{}, ErrInvalidConfig
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE rooms SET table_theme = ?, updated_at = ? WHERE id = ?`, theme, nowMs(), roomID)
	if err != nil {
		return Room{}, fmt.Errorf("store: cambiar diseno de mesa: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Room{}, ErrNotFound
	}
	room, err := scanRoom(s.db.QueryRowContext(ctx,
		`SELECT `+roomCols+` FROM rooms WHERE id = ?`, roomID))
	if err != nil {
		return Room{}, notFound(err)
	}
	return room, nil
}

// GetRoomByCode busca una sala por codigo exacto. ErrNotFound si no existe.
func (s *SQLiteStore) GetRoomByCode(ctx context.Context, code string) (Room, error) {
	room, err := scanRoom(s.db.QueryRowContext(ctx,
		`SELECT `+roomCols+` FROM rooms WHERE code = ?`, code))
	if err != nil {
		return Room{}, notFound(err)
	}
	return room, nil
}

// AddPlayer agrega un humano o un bot al siguiente asiento libre.
func (s *SQLiteStore) AddPlayer(ctx context.Context, roomID int64, sessionID int64, name string, isBot bool, maxPlayers int) (Player, error) {
	if roomID <= 0 || name == "" || maxPlayers <= 0 {
		return Player{}, errors.New("store: datos de jugador invalidos")
	}
	if isBot {
		sessionID = 0
	} else if sessionID <= 0 {
		return Player{}, errors.New("store: un jugador humano requiere sesion")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Player{}, fmt.Errorf("store: iniciar tx: %w", err)
	}
	defer tx.Rollback()

	var status string
	if err := tx.QueryRowContext(ctx,
		`SELECT status FROM rooms WHERE id = ?`, roomID).Scan(&status); err != nil {
		return Player{}, notFound(err)
	}
	if status != RoomLobby {
		return Player{}, ErrRoomStarted
	}

	if sessionID > 0 {
		var n int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM players WHERE room_id = ? AND session_id = ?`,
			roomID, sessionID).Scan(&n); err != nil {
			return Player{}, fmt.Errorf("store: verificar sesion: %w", err)
		}
		if n > 0 {
			return Player{}, ErrConflict
		}
	}

	var count, nextSeat int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(MAX(seat) + 1, 0) FROM players WHERE room_id = ?`,
		roomID).Scan(&count, &nextSeat); err != nil {
		return Player{}, fmt.Errorf("store: contar jugadores: %w", err)
	}
	if count >= maxPlayers {
		return Player{}, ErrRoomFull
	}

	// La columna name es COLLATE NOCASE: la comparacion ignora mayusculas.
	var taken int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM players WHERE room_id = ? AND name = ?`,
		roomID, name).Scan(&taken); err != nil {
		return Player{}, fmt.Errorf("store: verificar nombre: %w", err)
	}
	if taken > 0 {
		return Player{}, ErrNameTaken
	}

	now := nowMs()
	botFlag := 0
	if isBot {
		botFlag = 1
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO players (room_id, session_id, name, is_bot, seat, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		roomID, nullableSession(sessionID), name, botFlag, nextSeat, now)
	if err != nil {
		if isUniqueViolation(err) {
			if strings.Contains(err.Error(), "players.name") {
				return Player{}, ErrNameTaken
			}
			return Player{}, ErrConflict
		}
		return Player{}, fmt.Errorf("store: agregar jugador: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Player{}, fmt.Errorf("store: id de jugador: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE rooms SET updated_at = ? WHERE id = ?`, now, roomID); err != nil {
		return Player{}, fmt.Errorf("store: actualizar sala: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Player{}, fmt.Errorf("store: confirmar jugador: %w", err)
	}
	return Player{
		ID: id, RoomID: roomID, SessionID: sessionID, Name: name,
		IsBot: isBot, Seat: nextSeat, CreatedAt: fromMs(now),
	}, nil
}

// ListPlayers devuelve los jugadores de la sala ordenados por Seat.
func (s *SQLiteStore) ListPlayers(ctx context.Context, roomID int64) ([]Player, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+playerCols+` FROM players WHERE room_id = ? ORDER BY seat ASC`, roomID)
	if err != nil {
		return nil, fmt.Errorf("store: listar jugadores: %w", err)
	}
	defer rows.Close()
	var out []Player
	for rows.Next() {
		p, err := scanPlayer(rows)
		if err != nil {
			return nil, fmt.Errorf("store: leer jugador: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: listar jugadores: %w", err)
	}
	return out, nil
}

// GetPlayerBySession devuelve el asiento de una sesion en la sala.
func (s *SQLiteStore) GetPlayerBySession(ctx context.Context, roomID int64, sessionID int64) (Player, error) {
	if sessionID <= 0 {
		return Player{}, ErrNotFound
	}
	p, err := scanPlayer(s.db.QueryRowContext(ctx,
		`SELECT `+playerCols+` FROM players WHERE room_id = ? AND session_id = ?`,
		roomID, sessionID))
	if err != nil {
		return Player{}, notFound(err)
	}
	return p, nil
}

// SetPlayerAvatar cambia el avatar de un jugador de la sala.
func (s *SQLiteStore) SetPlayerAvatar(ctx context.Context, roomID, playerID int64, icon, color string) error {
	if len(icon) > 16 || len(color) > 16 {
		return errors.New("store: avatar invalido")
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE players SET avatar_icon = ?, avatar_color = ? WHERE id = ? AND room_id = ?`,
		icon, color, playerID, roomID)
	if err != nil {
		return fmt.Errorf("store: cambiar avatar: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("store: cambiar avatar: %w", err)
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Partidas
// ---------------------------------------------------------------------------

const gameCols = `id, room_id, state_json, version, status, winner,
	game_mode, remaining_ms, clock_ref_ms, paused_until, created_at, updated_at`

func scanGame(r rowScanner) (Game, error) {
	var g Game
	var remaining sql.NullInt64
	var created, updated int64
	if err := r.Scan(&g.ID, &g.RoomID, &g.State, &g.Version, &g.Status, &g.Winner,
		&g.GameMode, &remaining, &g.Clock.RefMs, &g.Clock.PausedUntilMs,
		&created, &updated); err != nil {
		return Game{}, err
	}
	g.Clock.Enabled = remaining.Valid
	g.Clock.RemainingMs = remaining.Int64
	g.CreatedAt = fromMs(created)
	g.UpdatedAt = fromMs(updated)
	return g, nil
}

// insertEvents inserta eventos con seq consecutivo a partir de firstSeq.
func insertEvents(ctx context.Context, tx *sql.Tx, gameID int64, firstSeq int64, events []NewEvent, now int64) error {
	if len(events) == 0 {
		return nil
	}
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO game_events (game_id, seq, type, seat, text, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("store: preparar eventos: %w", err)
	}
	defer stmt.Close()
	for i, ev := range events {
		seat := ev.Seat
		if seat < -1 {
			seat = -1
		}
		if _, err := stmt.ExecContext(ctx,
			gameID, firstSeq+int64(i), ev.Type, seat, ev.Text, now); err != nil {
			if isUniqueViolation(err) {
				return ErrConflict
			}
			return fmt.Errorf("store: insertar evento: %w", err)
		}
	}
	return nil
}

// StartGame inserta una partida (version 1) con su modo, reloj y eventos
// iniciales y pone la sala en playing. Si ya hay una partida en curso ->
// ErrConflict; modo desconocido -> ErrInvalidConfig.
func (s *SQLiteStore) StartGame(ctx context.Context, roomID int64, state []byte, events []NewEvent, gameMode string, clock ClockState) (Game, error) {
	return s.startGame(ctx, roomID, -1, state, events, gameMode, clock)
}

// StartGameAfter valida la ronda anterior dentro de la misma transaccion que crea la nueva.
func (s *SQLiteStore) StartGameAfter(ctx context.Context, roomID, previousID int64, state []byte, events []NewEvent, gameMode string, clock ClockState) (Game, error) {
	if previousID < 0 {
		return Game{}, ErrConflict
	}
	return s.startGame(ctx, roomID, previousID, state, events, gameMode, clock)
}

func (s *SQLiteStore) startGame(ctx context.Context, roomID, previousID int64, state []byte, events []NewEvent, gameMode string, clock ClockState) (Game, error) {
	if roomID <= 0 || len(state) == 0 {
		return Game{}, errors.New("store: datos de partida invalidos")
	}
	if !validMode(gameMode) {
		return Game{}, fmt.Errorf("%w: modo %q desconocido", ErrInvalidConfig, gameMode)
	}
	remaining, refMs, pausedUntil, err := clockArgs(clock)
	if err != nil {
		return Game{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Game{}, fmt.Errorf("store: iniciar tx: %w", err)
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM rooms WHERE id = ?`, roomID).Scan(&exists); err != nil {
		return Game{}, fmt.Errorf("store: verificar sala: %w", err)
	}
	if exists == 0 {
		return Game{}, ErrNotFound
	}
	if previousID >= 0 {
		var currentID int64
		var status string
		err := tx.QueryRowContext(ctx, `SELECT id, status FROM games WHERE room_id = ? ORDER BY id DESC LIMIT 1`, roomID).Scan(&currentID, &status)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Game{}, fmt.Errorf("store: verificar ronda anterior: %w", err)
		}
		if (previousID == 0 && err == nil) || (previousID > 0 && (err != nil || currentID != previousID || status != GameFinished)) {
			return Game{}, ErrConflict
		}
	}
	var playing int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM games WHERE room_id = ? AND status = ?`,
		roomID, GamePlaying).Scan(&playing); err != nil {
		return Game{}, fmt.Errorf("store: verificar partida: %w", err)
	}
	if playing > 0 {
		return Game{}, ErrConflict
	}

	now := nowMs()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO games (room_id, state_json, version, status, winner,
		                    game_mode, remaining_ms, clock_ref_ms, paused_until,
		                    created_at, updated_at)
		 VALUES (?, ?, 1, ?, -1, ?, ?, ?, ?, ?, ?)`,
		roomID, state, GamePlaying, gameMode, remaining, refMs, pausedUntil, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			return Game{}, ErrConflict
		}
		return Game{}, fmt.Errorf("store: crear partida: %w", err)
	}
	gameID, err := res.LastInsertId()
	if err != nil {
		return Game{}, fmt.Errorf("store: id de partida: %w", err)
	}
	if err := insertEvents(ctx, tx, gameID, 1, events, now); err != nil {
		return Game{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE rooms SET status = ?, updated_at = ? WHERE id = ?`,
		RoomPlaying, now, roomID); err != nil {
		return Game{}, fmt.Errorf("store: actualizar sala: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Game{}, fmt.Errorf("store: confirmar partida: %w", err)
	}
	st := make([]byte, len(state))
	copy(st, state)
	return Game{
		ID: gameID, RoomID: roomID, State: st, Version: 1, Status: GamePlaying,
		Winner: -1, GameMode: gameMode, Clock: normClock(clock),
		CreatedAt: fromMs(now), UpdatedAt: fromMs(now),
	}, nil
}

// GetCurrentGame devuelve la partida mas reciente de la sala.
func (s *SQLiteStore) GetCurrentGame(ctx context.Context, roomID int64) (Game, error) {
	g, err := scanGame(s.db.QueryRowContext(ctx,
		`SELECT `+gameCols+` FROM games WHERE room_id = ? ORDER BY id DESC LIMIT 1`, roomID))
	if err != nil {
		return Game{}, notFound(err)
	}
	return g, nil
}

// UpdateGame aplica fn al estado actual dentro de una transaccion de
// escritura (BEGIN IMMEDIATE via _txlock). fn se llama siempre, incluso si la
// partida ya termino (el engine decide). Si fn falla se revierte todo y se
// devuelve su error tal cual.
func (s *SQLiteStore) UpdateGame(ctx context.Context, gameID int64, fn MutateFunc) (Game, error) {
	return s.UpdateGameAtVersion(ctx, gameID, 0, fn)
}

// UpdateGameAtVersion rechaza un estado obsoleto dentro de la transaccion. Cero omite la comprobacion.
func (s *SQLiteStore) UpdateGameAtVersion(ctx context.Context, gameID, expectedVersion int64, fn MutateFunc) (Game, error) {
	if fn == nil {
		return Game{}, errors.New("store: funcion de mutacion nula")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Game{}, fmt.Errorf("store: iniciar tx: %w", err)
	}
	defer tx.Rollback()

	g, err := scanGame(tx.QueryRowContext(ctx,
		`SELECT `+gameCols+` FROM games WHERE id = ?`, gameID))
	if err != nil {
		return Game{}, notFound(err)
	}

	if expectedVersion > 0 && g.Version != expectedVersion {
		return Game{}, ErrConflict
	}

	result, err := fn(g.State)
	if err != nil {
		return Game{}, err
	}
	newState := result.State
	if len(newState) == 0 {
		return Game{}, errors.New("store: la mutacion devolvio un estado vacio")
	}
	remaining, refMs, pausedUntil, err := clockArgs(result.Clock)
	if err != nil {
		return Game{}, err
	}

	now := nowMs()
	status := g.Status
	finished := result.Finished
	if finished {
		status = GameFinished
		winner := result.Winner
		if winner < -1 {
			winner = -1
		}
		g.Winner = winner
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE games SET state_json = ?, version = version + 1, status = ?, winner = ?,
		                  remaining_ms = ?, clock_ref_ms = ?, paused_until = ?, updated_at = ?
		 WHERE id = ? AND version = ?`,
		newState, status, g.Winner, remaining, refMs, pausedUntil, now, gameID, g.Version)
	if err != nil {
		return Game{}, fmt.Errorf("store: guardar partida: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return Game{}, fmt.Errorf("store: guardar partida: %w", err)
	} else if n != 1 {
		return Game{}, ErrConflict
	}

	var maxSeq int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(seq), 0) FROM game_events WHERE game_id = ?`, gameID).Scan(&maxSeq); err != nil {
		return Game{}, fmt.Errorf("store: leer seq: %w", err)
	}
	if err := insertEvents(ctx, tx, gameID, maxSeq+1, result.Events, now); err != nil {
		return Game{}, err
	}

	if finished {
		if _, err := tx.ExecContext(ctx,
			`UPDATE rooms SET status = ?, updated_at = ? WHERE id = ?`,
			RoomFinished, now, g.RoomID); err != nil {
			return Game{}, fmt.Errorf("store: actualizar sala: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return Game{}, fmt.Errorf("store: confirmar partida: %w", err)
	}

	st := make([]byte, len(newState))
	copy(st, newState)
	g.State = st
	g.Version++
	g.Status = status
	g.Clock = normClock(result.Clock)
	g.UpdatedAt = fromMs(now)
	return g, nil
}

// normClock deja el reloj como se leeria de la BD: sin reloj RemainingMs = 0.
func normClock(c ClockState) ClockState {
	if !c.Enabled {
		c.RemainingMs = 0
	}
	return c
}

// ListTimedGames devuelve las partidas en curso con reloj activo, ordenadas
// por id. El WHERE repite literalmente el del indice parcial ix_games_timed
// (con parametros SQLite no podria demostrar que el indice aplica).
func (s *SQLiteStore) ListTimedGames(ctx context.Context) ([]Game, error) {
	return s.listGames(ctx,
		`SELECT `+gameCols+` FROM games
		  WHERE status = 'playing' AND remaining_ms IS NOT NULL
		  ORDER BY id ASC`)
}

// ListPlayingGames devuelve todas las partidas en curso ordenadas por id
// (usa el indice parcial ux_games_room_playing).
func (s *SQLiteStore) ListPlayingGames(ctx context.Context) ([]Game, error) {
	return s.listGames(ctx,
		`SELECT `+gameCols+` FROM games WHERE status = 'playing' ORDER BY id ASC`)
}

// listGames ejecuta una consulta de partidas sin parametros.
func (s *SQLiteStore) listGames(ctx context.Context, query string) ([]Game, error) {
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("store: listar partidas con reloj: %w", err)
	}
	defer rows.Close()
	var out []Game
	for rows.Next() {
		g, err := scanGame(rows)
		if err != nil {
			return nil, fmt.Errorf("store: leer partida: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: listar partidas con reloj: %w", err)
	}
	return out, nil
}

// ListRecentEvents devuelve los ultimos limit eventos en orden ascendente de
// Seq. limit <= 0 devuelve todos.
func (s *SQLiteStore) ListRecentEvents(ctx context.Context, gameID int64, limit int) ([]GameEvent, error) {
	if limit <= 0 {
		limit = -1 // en SQLite LIMIT -1 significa sin limite
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, game_id, seq, type, seat, text, created_at FROM (
		     SELECT id, game_id, seq, type, seat, text, created_at
		       FROM game_events WHERE game_id = ? ORDER BY seq DESC LIMIT ?
		 ) ORDER BY seq ASC`, gameID, limit)
	if err != nil {
		return nil, fmt.Errorf("store: listar eventos: %w", err)
	}
	defer rows.Close()
	var out []GameEvent
	for rows.Next() {
		var ev GameEvent
		var created int64
		if err := rows.Scan(&ev.ID, &ev.GameID, &ev.Seq, &ev.Type, &ev.Seat, &ev.Text, &created); err != nil {
			return nil, fmt.Errorf("store: leer evento: %w", err)
		}
		ev.CreatedAt = fromMs(created)
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: listar eventos: %w", err)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Chat (v5)
// ---------------------------------------------------------------------------

// AddChatMessage guarda un mensaje con el asiento y el nombre actuales del
// jugador. El jugador debe pertenecer a la sala (si no, ErrNotFound).
func (s *SQLiteStore) AddChatMessage(ctx context.Context, roomID, playerID int64, text string) (ChatMessage, error) {
	n := utf8.RuneCountInString(text)
	if roomID <= 0 || playerID <= 0 || n == 0 || n > MaxChatText || !utf8.ValidString(text) {
		return ChatMessage{}, errors.New("store: mensaje de chat invalido")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ChatMessage{}, fmt.Errorf("store: iniciar tx: %w", err)
	}
	defer tx.Rollback()
	m := ChatMessage{RoomID: roomID, PlayerID: playerID, Text: text}
	if err := tx.QueryRowContext(ctx,
		`SELECT seat, name FROM players WHERE id = ? AND room_id = ?`, playerID, roomID).
		Scan(&m.Seat, &m.Name); err != nil {
		return ChatMessage{}, notFound(err)
	}
	now := nowMs()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO chat_messages (room_id, player_id, seat, name, text, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`, roomID, playerID, m.Seat, m.Name, text, now)
	if err != nil {
		return ChatMessage{}, fmt.Errorf("store: guardar mensaje: %w", err)
	}
	if m.ID, err = res.LastInsertId(); err != nil {
		return ChatMessage{}, fmt.Errorf("store: id de mensaje: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ChatMessage{}, fmt.Errorf("store: confirmar mensaje: %w", err)
	}
	m.CreatedAt = fromMs(now)
	return m, nil
}

// ListChatMessages devuelve los mensajes con ID > afterID en orden
// ascendente; con mas de limit, los ultimos limit (limit <= 0: todos).
func (s *SQLiteStore) ListChatMessages(ctx context.Context, roomID, afterID int64, limit int) ([]ChatMessage, error) {
	if limit <= 0 {
		limit = -1
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, room_id, player_id, seat, name, text, created_at FROM (
		     SELECT id, room_id, player_id, seat, name, text, created_at
		       FROM chat_messages WHERE room_id = ? AND id > ? ORDER BY id DESC LIMIT ?
		 ) ORDER BY id ASC`, roomID, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("store: listar chat: %w", err)
	}
	defer rows.Close()
	var out []ChatMessage
	for rows.Next() {
		var m ChatMessage
		var created int64
		if err := rows.Scan(&m.ID, &m.RoomID, &m.PlayerID, &m.Seat, &m.Name, &m.Text, &created); err != nil {
			return nil, fmt.Errorf("store: leer mensaje: %w", err)
		}
		m.CreatedAt = fromMs(created)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: listar chat: %w", err)
	}
	return out, nil
}
