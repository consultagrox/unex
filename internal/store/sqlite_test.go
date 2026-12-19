package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// openTemp abre un store en un archivo temporal y lo cierra al terminar.
func openTemp(t *testing.T) (*SQLiteStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func mustSession(t *testing.T, s *SQLiteStore, hash string) Session {
	t.Helper()
	sess, err := s.CreateSession(context.Background(), hash)
	if err != nil {
		t.Fatalf("CreateSession(%s): %v", hash, err)
	}
	return sess
}

// newRoom crea una sala con un host nuevo.
func newRoom(t *testing.T, s *SQLiteStore, code string) (Room, Player) {
	t.Helper()
	host := mustSession(t, s, "host-"+code)
	room, p, err := s.CreateRoom(context.Background(), code, host.ID, "Host", DefaultRoomConfig())
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	return room, p
}

func evs(types ...string) []NewEvent {
	out := make([]NewEvent, len(types))
	for i, ty := range types {
		out[i] = NewEvent{Type: ty, Seat: i % 2, Text: "ev " + ty}
	}
	return out
}

func TestMigrationsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	s1, err := Open(path)
	if err != nil {
		t.Fatalf("Open 1: %v", err)
	}
	ctx := context.Background()
	mustSession(t, s1, "abc")
	if err := s1.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := Open(path)
	if err != nil {
		t.Fatalf("Open 2: %v", err)
	}
	defer s2.Close()
	var n int
	if err := s2.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	migs, _ := listMigrations()
	if n != len(migs) || n == 0 {
		t.Fatalf("schema_migrations = %d, se esperaban %d", n, len(migs))
	}
	if _, err := s2.GetSessionByTokenHash(ctx, "abc"); err != nil {
		t.Fatalf("los datos no sobrevivieron al reabrir: %v", err)
	}
}

func TestPragmas(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	var mode string
	if err := s.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if strings.ToLower(mode) != "wal" {
		t.Fatalf("journal_mode = %q, se esperaba wal", mode)
	}
	var fk, busy int
	if err := s.db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys = %d", fk)
	}
	if err := s.db.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busy); err != nil {
		t.Fatal(err)
	}
	if busy != 5000 {
		t.Fatalf("busy_timeout = %d", busy)
	}
}

func TestOpenMemory(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open memory: %v", err)
	}
	defer s.Close()
	room, _ := newRoom(t, s, "MEMO")
	got, err := s.GetRoomByCode(context.Background(), "MEMO")
	if err != nil || got.ID != room.ID {
		t.Fatalf("GetRoomByCode en memoria: %v %+v", err, got)
	}
}

func TestSessions(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	sess := mustSession(t, s, "hash1")
	if sess.ID <= 0 || sess.CreatedAt.IsZero() {
		t.Fatalf("sesion invalida: %+v", sess)
	}
	got, err := s.GetSessionByTokenHash(ctx, "hash1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != sess.ID || got.TokenHash != "hash1" || !got.CreatedAt.Equal(sess.CreatedAt) {
		t.Fatalf("got %+v want %+v", got, sess)
	}
	if _, err := s.GetSessionByTokenHash(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("esperaba ErrNotFound, got %v", err)
	}
	if _, err := s.CreateSession(ctx, "hash1"); !errors.Is(err, ErrConflict) {
		t.Fatalf("hash duplicado: esperaba ErrConflict, got %v", err)
	}
}

func TestCreateRoom(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, host := newRoom(t, s, "ABCD")
	if room.Status != RoomLobby || room.HostPlayerID != host.ID || host.Seat != 0 || host.IsBot {
		t.Fatalf("sala/host invalidos: %+v %+v", room, host)
	}
	got, err := s.GetRoomByCode(ctx, "ABCD")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != room.ID || got.HostPlayerID != host.ID {
		t.Fatalf("GetRoomByCode: %+v", got)
	}
	other := mustSession(t, s, "other")
	if _, _, err := s.CreateRoom(ctx, "ABCD", other.ID, "Otro", DefaultRoomConfig()); !errors.Is(err, ErrConflict) {
		t.Fatalf("codigo duplicado: esperaba ErrConflict, got %v", err)
	}
	// La transaccion fallida no debe dejar jugadores huerfanos.
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM players`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("players = %d, se esperaba 1", n)
	}
	if _, err := s.GetRoomByCode(ctx, "ZZZZ"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("esperaba ErrNotFound, got %v", err)
	}
}

func TestAddPlayer(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, host := newRoom(t, s, "ROOM1")
	const max = 4

	a := mustSession(t, s, "a")
	pa, err := s.AddPlayer(ctx, room.ID, a.ID, "Ana", false, max)
	if err != nil {
		t.Fatal(err)
	}
	bot, err := s.AddPlayer(ctx, room.ID, 0, "Bot 1", true, max)
	if err != nil {
		t.Fatal(err)
	}
	if pa.Seat != 1 || bot.Seat != 2 || !bot.IsBot || bot.SessionID != 0 {
		t.Fatalf("seats/bot invalidos: %+v %+v", pa, bot)
	}

	// Misma sesion dos veces -> ErrConflict.
	if _, err := s.AddPlayer(ctx, room.ID, a.ID, "Ana2", false, max); !errors.Is(err, ErrConflict) {
		t.Fatalf("sesion repetida: esperaba ErrConflict, got %v", err)
	}
	// Nombre repetido sin distinguir mayusculas -> ErrNameTaken.
	b := mustSession(t, s, "b")
	if _, err := s.AddPlayer(ctx, room.ID, b.ID, "aNA", false, max); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("nombre repetido: esperaba ErrNameTaken, got %v", err)
	}
	if _, err := s.AddPlayer(ctx, room.ID, 0, "BOT 1", true, max); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("bot repetido: esperaba ErrNameTaken, got %v", err)
	}
	// Dos bots en la sala (session NULL) no chocan con el indice parcial.
	pb, err := s.AddPlayer(ctx, room.ID, b.ID, "Beto", false, max)
	if err != nil {
		t.Fatal(err)
	}
	if pb.Seat != 3 {
		t.Fatalf("seat = %d, se esperaba 3", pb.Seat)
	}
	// Sala llena.
	if _, err := s.AddPlayer(ctx, room.ID, 0, "Bot 2", true, max); !errors.Is(err, ErrRoomFull) {
		t.Fatalf("esperaba ErrRoomFull, got %v", err)
	}

	list, err := s.ListPlayers(ctx, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 4 {
		t.Fatalf("ListPlayers = %d", len(list))
	}
	for i, p := range list {
		if p.Seat != i {
			t.Fatalf("orden por seat roto: %+v", list)
		}
	}
	if list[0].ID != host.ID || list[2].SessionID != 0 || !list[2].IsBot {
		t.Fatalf("ListPlayers contenido: %+v", list)
	}

	got, err := s.GetPlayerBySession(ctx, room.ID, a.ID)
	if err != nil || got.ID != pa.ID {
		t.Fatalf("GetPlayerBySession: %v %+v", err, got)
	}
	if _, err := s.GetPlayerBySession(ctx, room.ID, 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("esperaba ErrNotFound, got %v", err)
	}
	if _, err := s.GetPlayerBySession(ctx, room.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("sesion 0: esperaba ErrNotFound, got %v", err)
	}
	if _, err := s.AddPlayer(ctx, 9999, b.ID, "X", false, max); !errors.Is(err, ErrNotFound) {
		t.Fatalf("sala inexistente: esperaba ErrNotFound, got %v", err)
	}

	// Una misma sesion puede estar en otra sala.
	room2, _ := newRoom(t, s, "ROOM2")
	if _, err := s.AddPlayer(ctx, room2.ID, a.ID, "Ana", false, max); err != nil {
		t.Fatalf("misma sesion en otra sala: %v", err)
	}
}

func TestAddPlayerRoomStarted(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "STRT")
	if _, err := s.AddPlayer(ctx, room.ID, 0, "Bot", true, 6); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), nil, ModeNoMercy, ClockState{}); err != nil {
		t.Fatal(err)
	}
	c := mustSession(t, s, "late")
	if _, err := s.AddPlayer(ctx, room.ID, c.ID, "Tarde", false, 6); !errors.Is(err, ErrRoomStarted) {
		t.Fatalf("esperaba ErrRoomStarted, got %v", err)
	}
}

func TestStartGameAndGetCurrent(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "GAME")

	if _, err := s.GetCurrentGame(ctx, room.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("sin partida: esperaba ErrNotFound, got %v", err)
	}
	g, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), evs("start", "deal"), ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	if g.Version != 1 || g.Status != GamePlaying || g.Winner != -1 {
		t.Fatalf("partida invalida: %+v", g)
	}
	cur, err := s.GetCurrentGame(ctx, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cur.ID != g.ID || string(cur.State) != `{"n":0}` || cur.Version != 1 {
		t.Fatalf("GetCurrentGame: %+v", cur)
	}
	r, _ := s.GetRoomByCode(ctx, "GAME")
	if r.Status != RoomPlaying {
		t.Fatalf("sala status = %s", r.Status)
	}
	if _, err := s.StartGame(ctx, room.ID, []byte(`{}`), nil, ModeNoMercy, ClockState{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("segunda partida: esperaba ErrConflict, got %v", err)
	}
	list, err := s.ListRecentEvents(ctx, g.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Seq != 1 || list[1].Seq != 2 || list[0].Type != "start" {
		t.Fatalf("eventos iniciales: %+v", list)
	}
}

// incFn incrementa el contador "n" del JSON y emite un evento.
func incFn(state []byte) (MutateResult, error) {
	var st struct {
		N int `json:"n"`
	}
	if err := json.Unmarshal(state, &st); err != nil {
		return MutateResult{}, err
	}
	st.N++
	out, err := json.Marshal(st)
	if err != nil {
		return MutateResult{}, err
	}
	return MutateResult{
		State:  out,
		Events: []NewEvent{{Type: "inc", Seat: -1, Text: fmt.Sprintf("n=%d", st.N)}},
		Winner: -1,
	}, nil
}

func TestUpdateGame(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "UPDT")
	g, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), evs("start"), ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}

	// Mutacion con varios eventos.
	g2, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: []byte(`{"n":10}`), Events: evs("a", "b", "c"), Winner: -1}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if g2.Version != 2 || string(g2.State) != `{"n":10}` || g2.Status != GamePlaying {
		t.Fatalf("UpdateGame: %+v", g2)
	}
	g3, err := s.UpdateGame(ctx, g.ID, incFn)
	if err != nil {
		t.Fatal(err)
	}
	if g3.Version != 3 || string(g3.State) != `{"n":11}` {
		t.Fatalf("UpdateGame 2: %+v", g3)
	}
	list, err := s.ListRecentEvents(ctx, g.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 5 {
		t.Fatalf("eventos = %d, se esperaban 5", len(list))
	}
	for i, ev := range list {
		if ev.Seq != int64(i+1) || ev.GameID != g.ID {
			t.Fatalf("seq con huecos: %+v", list)
		}
	}
	if list[4].Type != "inc" || list[4].Seat != -1 || list[4].Text != "n=11" {
		t.Fatalf("ultimo evento: %+v", list[4])
	}

	if _, err := s.UpdateGame(ctx, 9999, incFn); !errors.Is(err, ErrNotFound) {
		t.Fatalf("partida inexistente: esperaba ErrNotFound, got %v", err)
	}
}

type ruleError struct{ msg string }

func (e *ruleError) Error() string { return e.msg }

var errNotYourTurn = errors.New("engine: no es tu turno")

func TestUpdateGameFnErrorRollsBack(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "ROLL")
	g, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), evs("start"), ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: []byte(`{"n":99}`), Events: evs("x"), Finished: true}, fmt.Errorf("jugada: %w", errNotYourTurn)
	})
	if !errors.Is(err, errNotYourTurn) {
		t.Fatalf("errors.Is fallo, got %v", err)
	}
	var re *ruleError
	_, err = s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{Winner: -1}, &ruleError{msg: "carta ilegal"}
	})
	if !errors.As(err, &re) || re.msg != "carta ilegal" {
		t.Fatalf("errors.As fallo, got %v", err)
	}

	cur, err := s.GetCurrentGame(ctx, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cur.Version != 1 || string(cur.State) != `{"n":0}` || cur.Status != GamePlaying {
		t.Fatalf("el estado cambio tras error: %+v", cur)
	}
	list, _ := s.ListRecentEvents(ctx, g.ID, 0)
	if len(list) != 1 {
		t.Fatalf("eventos cambiaron tras error: %+v", list)
	}
	r, _ := s.GetRoomByCode(ctx, "ROLL")
	if r.Status != RoomPlaying {
		t.Fatalf("sala cambio tras error: %s", r.Status)
	}
	// El store sigue usable tras el rollback.
	if _, err := s.UpdateGame(ctx, g.ID, incFn); err != nil {
		t.Fatalf("UpdateGame tras rollback: %v", err)
	}
}

func TestUpdateGameFinished(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "FINI")
	g, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), nil, ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	g2, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: []byte(`{"n":1}`), Events: evs("win"), Finished: true, Winner: 2}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if g2.Status != GameFinished || g2.Winner != 2 || g2.Version != 2 {
		t.Fatalf("partida terminada: %+v", g2)
	}
	cur, _ := s.GetCurrentGame(ctx, room.ID)
	if cur.Status != GameFinished || cur.Winner != 2 {
		t.Fatalf("GetCurrentGame: %+v", cur)
	}
	r, _ := s.GetRoomByCode(ctx, "FINI")
	if r.Status != RoomFinished {
		t.Fatalf("sala status = %s", r.Status)
	}
	// Revancha: se puede iniciar otra partida y pasa a ser la actual.
	g3, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), evs("start"), ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatalf("revancha: %v", err)
	}
	cur, _ = s.GetCurrentGame(ctx, room.ID)
	if cur.ID != g3.ID || cur.Status != GamePlaying {
		t.Fatalf("revancha no es la actual: %+v", cur)
	}
	r, _ = s.GetRoomByCode(ctx, "FINI")
	if r.Status != RoomPlaying {
		t.Fatalf("sala tras revancha = %s", r.Status)
	}
	ev3, _ := s.ListRecentEvents(ctx, g3.ID, 0)
	if len(ev3) != 1 || ev3[0].Seq != 1 {
		t.Fatalf("seq de la revancha debe empezar en 1: %+v", ev3)
	}
}

func TestListRecentEventsLimit(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "LIMT")
	g, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), nil, ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if _, err := s.UpdateGame(ctx, g.ID, incFn); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.ListRecentEvents(ctx, g.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("len = %d", len(list))
	}
	want := []int64{8, 9, 10}
	for i, ev := range list {
		if ev.Seq != want[i] {
			t.Fatalf("orden/limit incorrecto: %+v", list)
		}
	}
	if list[2].Text != "n=10" {
		t.Fatalf("texto: %q", list[2].Text)
	}
	empty, err := s.ListRecentEvents(ctx, 9999, 5)
	if err != nil || len(empty) != 0 {
		t.Fatalf("partida sin eventos: %v %+v", err, empty)
	}
}

func TestUpdateGameConcurrent(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "CONC")
	g, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), nil, ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	const workers = 20
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.UpdateGame(ctx, g.ID, incFn); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("UpdateGame concurrente: %v", err)
	}
	cur, err := s.GetCurrentGame(ctx, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(cur.State) != fmt.Sprintf(`{"n":%d}`, workers) {
		t.Fatalf("estado final = %s", cur.State)
	}
	if cur.Version != 1+workers {
		t.Fatalf("version = %d, se esperaba %d", cur.Version, 1+workers)
	}
	list, _ := s.ListRecentEvents(ctx, g.ID, 0)
	if len(list) != workers {
		t.Fatalf("eventos = %d", len(list))
	}
	for i, ev := range list {
		if ev.Seq != int64(i+1) {
			t.Fatalf("seq con huecos: %+v", list)
		}
	}
}

func TestSQLiteStoreOpenTwoHandles(t *testing.T) {
	// Dos procesos/handles sobre el mismo archivo: el segundo ve lo que
	// confirmo el primero (WAL + busy_timeout).
	s1, path := openTemp(t)
	ctx := context.Background()
	newRoom(t, s1, "SHRD")
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if _, err := s2.GetRoomByCode(ctx, "SHRD"); err != nil {
		t.Fatalf("segundo handle: %v", err)
	}
}

func TestUniqueViolationDetection(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "UNIQ")
	// Insercion directa que salta las verificaciones previas de AddPlayer.
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO players (room_id, session_id, name, is_bot, seat, created_at)
		 VALUES (?, NULL, ?, 1, 5, 0)`, room.ID, "host")
	if !isUniqueViolation(err) || !strings.Contains(err.Error(), "players.name") {
		t.Fatalf("nombre duplicado no detectado: %v", err)
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO players (room_id, session_id, name, is_bot, seat, created_at)
		 VALUES (?, NULL, ?, 1, 0, 0)`, room.ID, "Otro")
	if !isUniqueViolation(err) {
		t.Fatalf("seat duplicado no detectado: %v", err)
	}
	// Bot con sesion viola el CHECK (no es UNIQUE).
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO players (room_id, session_id, name, is_bot, seat, created_at)
		 VALUES (?, 1, ?, 1, 9, 0)`, room.ID, "Raro")
	if err == nil || isUniqueViolation(err) {
		t.Fatalf("CHECK de bot esperado, got %v", err)
	}
	if isUniqueViolation(nil) {
		t.Fatal("nil no es violacion")
	}
}

// ---------------------------------------------------------------------------
// v2: configuracion de sala, modo y reloj
// ---------------------------------------------------------------------------

func TestCreateRoomConfig(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	room, _ := newRoom(t, s, "DEFC")
	if room.Config != DefaultRoomConfig() {
		t.Fatalf("config devuelta = %+v", room.Config)
	}
	got, err := s.GetRoomByCode(ctx, "DEFC")
	if err != nil {
		t.Fatal(err)
	}
	want := RoomConfig{GameMode: ModeNoMercy, MatchTimerMinutes: 15, OutOfTurnPenalty: true, TurnSeconds: 30}
	if got.Config != want {
		t.Fatalf("config por defecto leida = %+v, se esperaba %+v", got.Config, want)
	}

	sess := mustSession(t, s, "cfg")
	custom := RoomConfig{GameMode: ModeClassic, MatchTimerMinutes: 0, OutOfTurnPenalty: false, TurnSeconds: 15}
	room2, _, err := s.CreateRoom(ctx, "CUST", sess.ID, "Ana", custom)
	if err != nil {
		t.Fatal(err)
	}
	if room2.Config != custom {
		t.Fatalf("config devuelta = %+v", room2.Config)
	}
	got2, err := s.GetRoomByCode(ctx, "CUST")
	if err != nil {
		t.Fatal(err)
	}
	if got2.Config != custom {
		t.Fatalf("config leida = %+v, se esperaba %+v", got2.Config, custom)
	}
}

func TestCreateRoomInvalidConfig(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	sess := mustSession(t, s, "bad")
	bad := []RoomConfig{
		{GameMode: "raro", MatchTimerMinutes: 15, OutOfTurnPenalty: true},
		{GameMode: "", MatchTimerMinutes: 15},
		{GameMode: ModeClassic, MatchTimerMinutes: 7},
		{GameMode: ModeNoMercy, MatchTimerMinutes: -5},
		{GameMode: ModeNoMercy, MatchTimerMinutes: 15, TurnSeconds: 20},
		{GameMode: ModeNoMercy, MatchTimerMinutes: 15, TurnSeconds: -1},
	}
	for i, cfg := range bad {
		code := fmt.Sprintf("BAD%d", i)
		if _, _, err := s.CreateRoom(ctx, code, sess.ID, "Ana", cfg); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("cfg %+v: esperaba ErrInvalidConfig, got %v", cfg, err)
		}
		if _, err := s.GetRoomByCode(ctx, code); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cfg invalida creo la sala %s: %v", code, err)
		}
	}
	// Todas las opciones validas se aceptan.
	for i, v := range TimerOptions {
		cfg := RoomConfig{GameMode: ModeClassic, MatchTimerMinutes: v}
		if _, _, err := s.CreateRoom(ctx, fmt.Sprintf("OKAY%d", i), sess.ID, "Ana", cfg); err != nil {
			t.Fatalf("timer %d: %v", v, err)
		}
	}
	for i, v := range TurnOptions {
		cfg := RoomConfig{GameMode: ModeClassic, MatchTimerMinutes: 5, TurnSeconds: v}
		if _, _, err := s.CreateRoom(ctx, fmt.Sprintf("TURN%d", i), sess.ID, "Ana", cfg); err != nil {
			t.Fatalf("turno %d: %v", v, err)
		}
	}
}

// Los CHECK agregados con ALTER TABLE en la tabla STRICT rechazan valores
// fuera de dominio aunque se salte la validacion de Go.
func TestConfigChecksInSQL(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "CHEK")
	cases := []struct {
		sql  string
		args []any
	}{
		{`UPDATE rooms SET game_mode = ? WHERE id = ?`, []any{"raro", room.ID}},
		{`UPDATE rooms SET match_timer_minutes = ? WHERE id = ?`, []any{7, room.ID}},
		{`UPDATE rooms SET out_of_turn_penalty = ? WHERE id = ?`, []any{2, room.ID}},
		{`UPDATE rooms SET match_timer_minutes = ? WHERE id = ?`, []any{"quince", room.ID}},
		{`UPDATE rooms SET turn_seconds = ? WHERE id = ?`, []any{20, room.ID}},
	}
	for _, c := range cases {
		if _, err := s.db.ExecContext(ctx, c.sql, c.args...); err == nil {
			t.Fatalf("%s %v: se esperaba error de CHECK/STRICT", c.sql, c.args)
		}
	}
	g, err := s.StartGame(ctx, room.ID, []byte(`{}`), nil, ModeClassic, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	gcases := []struct {
		sql string
		arg any
	}{
		{`UPDATE games SET game_mode = ? WHERE id = ?`, "otro"},
		{`UPDATE games SET clock_ref_ms = ? WHERE id = ?`, -1},
		{`UPDATE games SET paused_until = ? WHERE id = ?`, -1},
		{`UPDATE games SET remaining_ms = ? WHERE id = ?`, "mucho"},
	}
	for _, c := range gcases {
		if _, err := s.db.ExecContext(ctx, c.sql, c.arg, g.ID); err == nil {
			t.Fatalf("%s %v: se esperaba error de CHECK/STRICT", c.sql, c.arg)
		}
	}
}

func TestUpdateRoomConfig(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "UCFG")

	cfg := RoomConfig{GameMode: ModeClassic, MatchTimerMinutes: 5, OutOfTurnPenalty: false, TurnSeconds: 60}
	r, err := s.UpdateRoomConfig(ctx, room.ID, cfg)
	if err != nil {
		t.Fatalf("lobby: %v", err)
	}
	if r.Config != cfg || r.Status != RoomLobby || r.ID != room.ID || r.Code != "UCFG" {
		t.Fatalf("sala devuelta: %+v", r)
	}
	if r.UpdatedAt.Before(room.UpdatedAt) {
		t.Fatalf("updated_at no avanzo: %v < %v", r.UpdatedAt, room.UpdatedAt)
	}
	got, _ := s.GetRoomByCode(ctx, "UCFG")
	if got.Config != cfg {
		t.Fatalf("config persistida = %+v", got.Config)
	}

	// Config invalida no cambia nada.
	if _, err := s.UpdateRoomConfig(ctx, room.ID, RoomConfig{GameMode: ModeClassic, MatchTimerMinutes: 7}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("timer 7: esperaba ErrInvalidConfig, got %v", err)
	}
	if _, err := s.UpdateRoomConfig(ctx, room.ID, RoomConfig{GameMode: "raro", MatchTimerMinutes: 5}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("modo raro: esperaba ErrInvalidConfig, got %v", err)
	}
	got, _ = s.GetRoomByCode(ctx, "UCFG")
	if got.Config != cfg {
		t.Fatalf("config cambio tras error: %+v", got.Config)
	}
	if _, err := s.UpdateRoomConfig(ctx, 9999, cfg); !errors.Is(err, ErrNotFound) {
		t.Fatalf("sala inexistente: esperaba ErrNotFound, got %v", err)
	}

	// En partida -> ErrRoomStarted.
	g, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), nil, ModeClassic, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateRoomConfig(ctx, room.ID, DefaultRoomConfig()); !errors.Is(err, ErrRoomStarted) {
		t.Fatalf("playing: esperaba ErrRoomStarted, got %v", err)
	}
	got, _ = s.GetRoomByCode(ctx, "UCFG")
	if got.Config != cfg {
		t.Fatalf("config cambio en partida: %+v", got.Config)
	}

	// Terminada -> se puede cambiar para la revancha.
	if _, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: state, Finished: true, Winner: 0}, nil
	}); err != nil {
		t.Fatal(err)
	}
	cfg2 := RoomConfig{GameMode: ModeNoMercy, MatchTimerMinutes: 20, OutOfTurnPenalty: true}
	r, err = s.UpdateRoomConfig(ctx, room.ID, cfg2)
	if err != nil {
		t.Fatalf("finished: %v", err)
	}
	if r.Config != cfg2 || r.Status != RoomFinished {
		t.Fatalf("sala devuelta: %+v", r)
	}
	// La partida terminada conserva el modo con el que se jugo.
	cur, _ := s.GetCurrentGame(ctx, room.ID)
	if cur.GameMode != ModeClassic {
		t.Fatalf("game_mode de la partida = %q", cur.GameMode)
	}
}

func TestStartGameModeAndClock(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	room, _ := newRoom(t, s, "CLK1")
	clock := ClockState{Enabled: true, RemainingMs: 15 * 60 * 1000, RefMs: 1700000000000, PausedUntilMs: 1700000000700}
	g, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), nil, ModeClassic, clock)
	if err != nil {
		t.Fatal(err)
	}
	if g.GameMode != ModeClassic || g.Clock != clock {
		t.Fatalf("partida devuelta: modo %q reloj %+v", g.GameMode, g.Clock)
	}
	cur, err := s.GetCurrentGame(ctx, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cur.GameMode != ModeClassic || cur.Clock != clock {
		t.Fatalf("partida leida: modo %q reloj %+v", cur.GameMode, cur.Clock)
	}

	// Sin reloj: remaining_ms queda NULL aunque RemainingMs traiga basura.
	room2, _ := newRoom(t, s, "CLK2")
	g2, err := s.StartGame(ctx, room2.ID, []byte(`{}`), nil, ModeNoMercy,
		ClockState{Enabled: false, RemainingMs: 123, RefMs: 5})
	if err != nil {
		t.Fatal(err)
	}
	var isNull int
	if err := s.db.QueryRowContext(ctx,
		`SELECT remaining_ms IS NULL FROM games WHERE id = ?`, g2.ID).Scan(&isNull); err != nil {
		t.Fatal(err)
	}
	if isNull != 1 {
		t.Fatal("sin reloj remaining_ms deberia ser NULL")
	}
	cur2, _ := s.GetCurrentGame(ctx, room2.ID)
	want2 := ClockState{RefMs: 5}
	if cur2.GameMode != ModeNoMercy || cur2.Clock != want2 || g2.Clock != want2 {
		t.Fatalf("sin reloj: leido %+v devuelto %+v", cur2.Clock, g2.Clock)
	}

	// Modo invalido o tiempos negativos: no se crea nada.
	room3, _ := newRoom(t, s, "CLK3")
	if _, err := s.StartGame(ctx, room3.ID, []byte(`{}`), nil, "raro", ClockState{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("modo raro: esperaba ErrInvalidConfig, got %v", err)
	}
	if _, err := s.StartGame(ctx, room3.ID, []byte(`{}`), nil, "", ClockState{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("modo vacio: esperaba ErrInvalidConfig, got %v", err)
	}
	if _, err := s.StartGame(ctx, room3.ID, []byte(`{}`), nil, ModeClassic, ClockState{Enabled: true, RefMs: -1}); err == nil {
		t.Fatal("RefMs negativo: se esperaba error")
	}
	if _, err := s.GetCurrentGame(ctx, room3.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("se creo una partida invalida: %v", err)
	}
	r3, _ := s.GetRoomByCode(ctx, "CLK3")
	if r3.Status != RoomLobby {
		t.Fatalf("sala cambio tras error: %s", r3.Status)
	}
}

func TestUpdateGameClock(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "UCLK")
	start := ClockState{Enabled: true, RemainingMs: 600000, RefMs: 1000}
	g, err := s.StartGame(ctx, room.ID, []byte(`{"n":0}`), nil, ModeNoMercy, start)
	if err != nil {
		t.Fatal(err)
	}

	// Una mutacion que descuenta tiempo y pausa por animacion de robo.
	paused := ClockState{Enabled: true, RemainingMs: 590000, RefMs: 11000, PausedUntilMs: 13100}
	g2, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: []byte(`{"n":1}`), Events: evs("draw"), Winner: -1, Clock: paused}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if g2.Clock != paused || g2.GameMode != ModeNoMercy {
		t.Fatalf("devuelto: %+v %q", g2.Clock, g2.GameMode)
	}
	cur, _ := s.GetCurrentGame(ctx, room.ID)
	if cur.Clock != paused {
		t.Fatalf("reloj persistido = %+v, se esperaba %+v", cur.Clock, paused)
	}

	// Un error de la mutacion no toca el reloj.
	if _, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: state, Clock: ClockState{Enabled: true, RemainingMs: 1}}, errNotYourTurn
	}); !errors.Is(err, errNotYourTurn) {
		t.Fatalf("esperaba errNotYourTurn, got %v", err)
	}
	// Tiempos negativos: error y rollback.
	if _, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: []byte(`{"n":9}`), Clock: ClockState{Enabled: true, PausedUntilMs: -3}}, nil
	}); err == nil {
		t.Fatal("PausedUntilMs negativo: se esperaba error")
	}
	cur, _ = s.GetCurrentGame(ctx, room.ID)
	if cur.Clock != paused || cur.Version != 2 || string(cur.State) != `{"n":1}` {
		t.Fatalf("cambio tras error: %+v", cur)
	}

	// Fin por tiempo: remaining negativo se guarda tal cual (sin CHECK de signo).
	over := ClockState{Enabled: true, RemainingMs: -250, RefMs: 700000}
	g3, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: []byte(`{"n":2}`), Events: evs("time_up", "win"), Finished: true, Winner: 1, Clock: over}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	cur, _ = s.GetCurrentGame(ctx, room.ID)
	if g3.Clock != over || cur.Clock != over || cur.Status != GameFinished || cur.Winner != 1 {
		t.Fatalf("fin por tiempo: %+v", cur)
	}

	// Desactivar el reloj deja remaining_ms en NULL.
	room2, _ := newRoom(t, s, "UCL2")
	gb, err := s.StartGame(ctx, room2.ID, []byte(`{}`), nil, ModeClassic, start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateGame(ctx, gb.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: state, Winner: -1, Clock: ClockState{RemainingMs: 99}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	cur, _ = s.GetCurrentGame(ctx, room2.ID)
	if cur.Clock != (ClockState{}) {
		t.Fatalf("reloj desactivado = %+v", cur.Clock)
	}
}

func TestListTimedGames(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	empty, err := s.ListTimedGames(ctx)
	if err != nil || len(empty) != 0 {
		t.Fatalf("sin partidas: %v %+v", err, empty)
	}

	clock := func(ms int64) ClockState { return ClockState{Enabled: true, RemainingMs: ms, RefMs: 1} }
	mk := func(code string, mode string, c ClockState) Game {
		t.Helper()
		room, _ := newRoom(t, s, code)
		if _, err := s.UpdateRoomConfig(ctx, room.ID, RoomConfig{GameMode: mode, MatchTimerMinutes: 15}); err != nil {
			t.Fatal(err)
		}
		g, err := s.StartGame(ctx, room.ID, []byte(`{"code":"`+code+`"}`), nil, mode, c)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	a := mk("TMRA", ModeNoMercy, clock(1000))
	mk("TMRB", ModeClassic, ClockState{}) // en curso sin reloj
	c := mk("TMRC", ModeClassic, clock(2000))
	d := mk("TMRD", ModeClassic, clock(3000))
	// c termina: no debe aparecer aunque conserve remaining_ms.
	if _, err := s.UpdateGame(ctx, c.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: state, Finished: true, Winner: 0, Clock: clock(0)}, nil
	}); err != nil {
		t.Fatal(err)
	}

	// e: sin reloj de partida pero con limite por turno: tambien se vigila.
	roomE, _ := newRoom(t, s, "TMRE")
	e, err := s.StartGame(ctx, roomE.ID, []byte(`{}`), nil, ModeClassic, ClockState{})
	if err != nil {
		t.Fatal(err)
	}

	list, err := s.ListTimedGames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].ID != a.ID || list[1].ID != d.ID || list[2].ID != e.ID {
		t.Fatalf("ListTimedGames = %+v", list)
	}
	if string(list[0].State) != `{"code":"TMRA"}` || list[0].GameMode != ModeNoMercy ||
		list[0].Clock != clock(1000) || list[0].Status != GamePlaying || list[0].Version != 1 {
		t.Fatalf("partida A incompleta: %+v", list[0])
	}
	if list[1].GameMode != ModeClassic || list[1].Clock != clock(3000) || list[1].RoomID != d.RoomID {
		t.Fatalf("partida D incompleta: %+v", list[1])
	}

	// La consulta usa el indice parcial.
	rows, err := s.db.QueryContext(ctx,
		`EXPLAIN QUERY PLAN SELECT `+gameCols+` FROM games
		  WHERE status = 'playing' AND remaining_ms IS NOT NULL ORDER BY id ASC`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + "\n")
	}
	if !strings.Contains(plan.String(), "ix_games_timed") {
		t.Fatalf("el plan no usa ix_games_timed:\n%s", plan.String())
	}
}

// Una BD creada con la v1 (solo 001_init.sql) migra a la v2 sin perder datos
// y con los valores por defecto en las columnas nuevas.
func TestMigrateFromV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	ctx := context.Background()

	v1, err := openUpTo(path, 1)
	if err != nil {
		t.Fatalf("abrir v1: %v", err)
	}
	var cols int
	if err := v1.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('rooms') WHERE name = 'game_mode'`).Scan(&cols); err != nil {
		t.Fatal(err)
	}
	if cols != 0 {
		t.Fatal("la BD v1 no deberia tener game_mode")
	}
	// Datos de la v1 insertados con el esquema viejo.
	stmts := []string{
		`INSERT INTO sessions (id, token_hash, created_at) VALUES (1, 'h1', 10)`,
		`INSERT INTO rooms (id, code, status, host_player_id, created_at, updated_at)
		 VALUES (1, 'OLDR', 'playing', 1, 10, 20)`,
		`INSERT INTO rooms (id, code, status, host_player_id, created_at, updated_at)
		 VALUES (2, 'OLDL', 'lobby', NULL, 10, 20)`,
		`INSERT INTO players (id, room_id, session_id, name, is_bot, seat, created_at)
		 VALUES (1, 1, 1, 'Ana', 0, 0, 10)`,
		`INSERT INTO players (id, room_id, session_id, name, is_bot, seat, created_at)
		 VALUES (2, 1, NULL, 'Bot 1', 1, 1, 10)`,
		`INSERT INTO games (id, room_id, state_json, version, status, winner, created_at, updated_at)
		 VALUES (1, 1, X'7B226E223A377D', 4, 'playing', -1, 10, 30)`,
		`INSERT INTO game_events (game_id, seq, type, seat, text, created_at)
		 VALUES (1, 1, 'start', -1, 'inicio', 10), (1, 2, 'play', 0, 'Ana juega', 11)`,
	}
	for _, q := range stmts {
		if _, err := v1.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := v1.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(path)
	if err != nil {
		t.Fatalf("migrar a v2: %v", err)
	}
	defer s.Close()

	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	migs, _ := listMigrations()
	if n != len(migs) || n < 2 {
		t.Fatalf("schema_migrations = %d, se esperaban %d", n, len(migs))
	}

	// Las tablas siguen siendo STRICT y las FK intactas.
	for _, tbl := range []string{"rooms", "games"} {
		var strict int
		if err := s.db.QueryRowContext(ctx,
			`SELECT strict FROM pragma_table_list WHERE name = ?`, tbl).Scan(&strict); err != nil {
			t.Fatal(err)
		}
		if strict != 1 {
			t.Fatalf("%s dejo de ser STRICT", tbl)
		}
	}
	fkRows, err := s.db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	if fkRows.Next() {
		t.Fatal("foreign_key_check informa violaciones")
	}
	fkRows.Close()

	room, err := s.GetRoomByCode(ctx, "OLDR")
	if err != nil {
		t.Fatal(err)
	}
	// Las salas migradas quedan sin limite por turno (004).
	legacy := DefaultRoomConfig()
	legacy.TurnSeconds = 0
	if room.Config != legacy || room.Status != RoomPlaying || room.HostPlayerID != 1 {
		t.Fatalf("sala migrada: %+v", room)
	}
	players, err := s.ListPlayers(ctx, room.ID)
	if err != nil || len(players) != 2 || players[1].Name != "Bot 1" || !players[1].IsBot {
		t.Fatalf("jugadores migrados: %v %+v", err, players)
	}
	g, err := s.GetCurrentGame(ctx, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if g.GameMode != ModeNoMercy || g.Clock != (ClockState{}) || g.Version != 4 || string(g.State) != `{"n":7}` {
		t.Fatalf("partida migrada: %+v", g)
	}
	list, _ := s.ListRecentEvents(ctx, g.ID, 0)
	if len(list) != 2 || list[1].Text != "Ana juega" {
		t.Fatalf("eventos migrados: %+v", list)
	}
	// Las partidas viejas no tienen reloj.
	timed, err := s.ListTimedGames(ctx)
	if err != nil || len(timed) != 0 {
		t.Fatalf("ListTimedGames tras migrar: %v %+v", err, timed)
	}

	// La BD migrada se usa normalmente con la API v2.
	if _, err := s.UpdateGame(ctx, g.ID, incFn); err != nil {
		t.Fatalf("UpdateGame tras migrar: %v", err)
	}
	lobby, err := s.GetRoomByCode(ctx, "OLDL")
	if err != nil {
		t.Fatal(err)
	}
	cfg := RoomConfig{GameMode: ModeClassic, MatchTimerMinutes: 10}
	if r, err := s.UpdateRoomConfig(ctx, lobby.ID, cfg); err != nil || r.Config != cfg {
		t.Fatalf("UpdateRoomConfig tras migrar: %v %+v", err, r)
	}
}

// ---------------------------------------------------------------------------
// v3: mazo no_mercy de 176 cartas y metadatos de animacion en el estado.
// El store trata state_json como BLOB opaco; estos tests fijan que no depende
// de los codigos de carta, del tamano del mazo ni de campos nuevos del JSON.
// Las estructuras son un espejo minimo del JSON del engine (sin importarlo).
// ---------------------------------------------------------------------------

type v3Card struct {
	ID     int    `json:"id"`
	Kind   string `json:"k"`
	Color  string `json:"c,omitempty"`
	Number int    `json:"n,omitempty"`
}

type v3Player struct {
	Seat int      `json:"seat"`
	Name string   `json:"name"`
	Bot  bool     `json:"bot,omitempty"`
	Hand []v3Card `json:"hand"`
}

type v3Play struct {
	Seat  int   `json:"seat"`
	Card  int   `json:"card"`
	Extra []int `json:"extra,omitempty"`
	At    int64 `json:"at"`
}

type v3OOT struct {
	Seat int   `json:"seat"`
	Card int   `json:"card"`
	At   int64 `json:"at"`
}

type v3State struct {
	Players  []v3Player `json:"players"`
	Draw     []v3Card   `json:"draw"`
	Discard  []v3Card   `json:"discard"`
	Color    string     `json:"color"`
	Turn     int        `json:"turn"`
	Dir      int        `json:"dir"`
	Phase    string     `json:"phase"`
	Winner   int        `json:"winner"`
	NextID   int        `json:"next_id"`
	Mode     string     `json:"mode,omitempty"`
	LastPlay *v3Play    `json:"last_play,omitempty"`
	LastOOT  *v3OOT     `json:"last_oot,omitempty"`
}

// v3Deck arma un mazo no_mercy con la composicion de la seccion v3 de
// ARQUITECTURA.md. withV3 = false arma el mazo v2 (sin 10 ni Reversa +8: 164).
func v3Deck(withV3 bool) []v3Card {
	colors := []string{"red", "yellow", "green", "blue"}
	var deck []v3Card
	add := func(kind, color string, number, copies int) {
		for i := 0; i < copies; i++ {
			deck = append(deck, v3Card{ID: len(deck) + 1, Kind: kind, Color: color, Number: number})
		}
	}
	maxNum := 9
	if withV3 {
		maxNum = 10
	}
	for _, c := range colors {
		for n := 0; n <= maxNum; n++ {
			add("number", c, n, 2)
		}
		add("skip", c, 0, 3)
		add("reverse", c, 0, 3)
		add("draw2", c, 0, 2)
		add("draw4", c, 0, 2)
		add("skip_all", c, 0, 2)
		add("discard_all", c, 0, 3)
	}
	add("reverse_draw4", "", 0, 8)
	add("draw6", "", 0, 4)
	if withV3 {
		add("reverse_draw8", "", 0, 4)
	}
	add("draw10", "", 0, 4)
	add("color_roulette", "", 0, 8)
	return deck
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestV3DeckSizes(t *testing.T) {
	if n := len(v3Deck(true)); n != 176 {
		t.Fatalf("mazo v3 = %d cartas, se esperaban 176", n)
	}
	if n := len(v3Deck(false)); n != 164 {
		t.Fatalf("mazo v2 = %d cartas, se esperaban 164", n)
	}
}

// TestV3StateRoundTrip: un estado con cartas nuevas (10, reverse_draw8) y
// last_play / last_oot se guarda y se lee byte a byte igual, en StartGame y
// en UpdateGame, y los tipos de evento nuevos se aceptan.
func TestV3StateRoundTrip(t *testing.T) {
	s, path := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "VTRE")

	deck := v3Deck(true)
	st := v3State{
		Players: []v3Player{
			{Seat: 0, Name: "Host", Hand: deck[:7]},
			{Seat: 1, Name: "Bot 1", Bot: true, Hand: deck[7:14]},
		},
		Draw:    deck[15:],
		Discard: deck[14:15],
		Color:   "red", Turn: 0, Dir: 1, Phase: "play", Winner: -1,
		NextID: 177, Mode: "no_mercy",
	}
	// Cartas nuevas presentes en la mano.
	st.Players[0].Hand = append(st.Players[0].Hand,
		v3Card{ID: 900, Kind: "number", Color: "blue", Number: 10},
		v3Card{ID: 901, Kind: "reverse_draw8"})
	initial := mustJSON(t, st)
	if !strings.Contains(string(initial), `"k":"number","c":"blue","n":10`) ||
		!strings.Contains(string(initial), `"k":"reverse_draw8"`) {
		t.Fatalf("el estado de prueba no contiene las cartas v3: %s", initial)
	}

	g, err := s.StartGame(ctx, room.ID, initial, evs("start", "deal"), ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	if string(g.State) != string(initial) {
		t.Fatal("StartGame devolvio un estado distinto")
	}
	cur, err := s.GetCurrentGame(ctx, room.ID)
	if err != nil || string(cur.State) != string(initial) {
		t.Fatalf("GetCurrentGame tras StartGame: %v (iguales=%v)", err, string(cur.State) == string(initial))
	}

	// Mutacion: juega la Reversa +8 y registra un castigo por precoz.
	st.Players[0].Hand = st.Players[0].Hand[:len(st.Players[0].Hand)-1]
	st.Discard = append(st.Discard, v3Card{ID: 901, Kind: "reverse_draw8"})
	st.Phase = "choose_color"
	st.LastPlay = &v3Play{Seat: 0, Card: 901, Extra: []int{3, 5}, At: 1700000000123}
	st.LastOOT = &v3OOT{Seat: 1, Card: 8, At: 1700000000456}
	next := mustJSON(t, st)
	for _, want := range []string{`"last_play":{"seat":0,"card":901,"extra":[3,5],"at":1700000000123}`,
		`"last_oot":{"seat":1,"card":8,"at":1700000000456}`} {
		if !strings.Contains(string(next), want) {
			t.Fatalf("falta %s en %s", want, next)
		}
	}
	var seen []byte
	g2, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		seen = append([]byte(nil), state...)
		return MutateResult{
			State: next,
			Events: []NewEvent{
				{Type: "play_reverse_draw8", Seat: 0, Text: "Host juega Reversa +8"},
				{Type: "oot_penalty", Seat: 1, Text: "Bot 1 juega antes de tiempo"},
			},
			Winner: -1,
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(seen) != string(initial) {
		t.Fatal("la mutacion recibio un estado distinto del guardado")
	}
	if g2.Version != 2 || string(g2.State) != string(next) {
		t.Fatalf("UpdateGame: version %d, estado igual=%v", g2.Version, string(g2.State) == string(next))
	}

	// Releer tras cerrar y reabrir el archivo.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	cur, err = s2.GetCurrentGame(ctx, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(cur.State) != string(next) || cur.Version != 2 {
		t.Fatalf("estado releido distinto (version %d)", cur.Version)
	}
	var back v3State
	if err := json.Unmarshal(cur.State, &back); err != nil {
		t.Fatal(err)
	}
	if back.LastPlay == nil || back.LastPlay.Card != 901 || back.LastOOT == nil || back.LastOOT.Seat != 1 {
		t.Fatalf("metadatos de animacion perdidos: %+v %+v", back.LastPlay, back.LastOOT)
	}
	list, err := s2.ListRecentEvents(ctx, g.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 4 || list[2].Type != "play_reverse_draw8" || list[3].Type != "oot_penalty" || list[3].Seq != 4 {
		t.Fatalf("eventos v3: %+v", list)
	}
}

// TestV2GameSurvivesV3: una partida en curso guardada antes de la v3 (mazo de
// 164, sin last_play / last_oot) sigue legible y actualizable tras reabrir.
func TestV2GameSurvivesV3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v2.db")
	ctx := context.Background()

	old, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	host := mustSession(t, old, "host-v2")
	room, _, err := old.CreateRoom(ctx, "VDOS", host.ID, "Host", DefaultRoomConfig())
	if err != nil {
		t.Fatal(err)
	}
	deck := v3Deck(false)
	st := v3State{
		Players: []v3Player{
			{Seat: 0, Name: "Host", Hand: deck[:7]},
			{Seat: 1, Name: "Bot 1", Bot: true, Hand: deck[7:14]},
		},
		Draw: deck[15:], Discard: deck[14:15],
		Color: "green", Turn: 1, Dir: -1, Phase: "play", Winner: -1, NextID: 165, Mode: "no_mercy",
	}
	v2State := mustJSON(t, st)
	if strings.Contains(string(v2State), "last_play") || strings.Contains(string(v2State), "reverse_draw8") ||
		strings.Contains(string(v2State), `"n":10`) {
		t.Fatalf("el estado v2 de prueba no deberia tener datos v3: %s", v2State)
	}
	clock := ClockState{Enabled: true, RemainingMs: 600000, RefMs: 1700000000000}
	g, err := old.StartGame(ctx, room.ID, v2State, evs("start"), ModeNoMercy, clock)
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(path)
	if err != nil {
		t.Fatalf("reabrir: %v", err)
	}
	defer s.Close()
	cur, err := s.GetCurrentGame(ctx, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cur.ID != g.ID || cur.Status != GamePlaying || cur.Version != 1 || cur.Clock != clock ||
		string(cur.State) != string(v2State) {
		t.Fatalf("partida v2 releida: %+v", cur)
	}
	var back v3State
	if err := json.Unmarshal(cur.State, &back); err != nil {
		t.Fatal(err)
	}
	total := len(back.Draw) + len(back.Discard)
	for _, p := range back.Players {
		total += len(p.Hand)
	}
	if total != 164 || back.LastPlay != nil || back.LastOOT != nil {
		t.Fatalf("estado v2 releido: %d cartas, last_play=%v last_oot=%v", total, back.LastPlay, back.LastOOT)
	}

	// Se actualiza normalmente, ahora con metadatos v3.
	back.LastPlay = &v3Play{Seat: 1, Card: deck[0].ID, At: 1700000001000}
	back.Turn = 0
	next := mustJSON(t, back)
	timed := ClockState{Enabled: true, RemainingMs: 599000, RefMs: 1700000001000, PausedUntilMs: 1700000002500}
	g2, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		if string(state) != string(v2State) {
			return MutateResult{}, errors.New("estado v2 alterado")
		}
		return MutateResult{State: next, Events: evs("play"), Winner: -1, Clock: timed}, nil
	})
	if err != nil {
		t.Fatalf("UpdateGame sobre partida v2: %v", err)
	}
	if g2.Version != 2 || string(g2.State) != string(next) || g2.Clock != timed {
		t.Fatalf("partida v2 actualizada: version %d clock %+v", g2.Version, g2.Clock)
	}
	list, err := s.ListTimedGames(ctx)
	if err != nil || len(list) != 1 || list[0].ID != g.ID || string(list[0].State) != string(next) {
		t.Fatalf("ListTimedGames tras actualizar: %v %d", err, len(list))
	}
}

// TestV3LargeState: el estado mas grande posible en v3 (176 cartas repartidas
// en 6 manos de 30 cuando hiciera falta, con mazo y descarte) no se trunca.
func TestV3LargeState(t *testing.T) {
	s, path := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "VGRA")

	deck := v3Deck(true)
	// 6 manos de 30 usan 180 cartas: con 176 se completan con IDs nuevos
	// (como el generador next_id del engine) para forzar el peor caso.
	pool := append([]v3Card(nil), deck...)
	for len(pool) < 6*30+176 {
		src := deck[len(pool)%len(deck)]
		src.ID = len(pool) + 1
		pool = append(pool, src)
	}
	st := v3State{Color: "yellow", Dir: 1, Phase: "play", Winner: -1, NextID: len(pool) + 1, Mode: "no_mercy"}
	for i := 0; i < 6; i++ {
		st.Players = append(st.Players, v3Player{Seat: i, Name: fmt.Sprintf("Jugador %d", i), Bot: i > 0,
			Hand: pool[i*30 : (i+1)*30]})
	}
	st.Discard = pool[180:200]
	st.Draw = pool[200:]
	st.LastPlay = &v3Play{Seat: 2, Card: pool[199].ID, Extra: []int{11, 12, 13, 14, 15, 16}, At: 1700000009999}
	st.LastOOT = &v3OOT{Seat: 5, Card: pool[179].ID, At: 1700000009000}
	big := mustJSON(t, st)
	if len(big) < 10000 {
		t.Fatalf("estado de prueba demasiado chico: %d bytes", len(big))
	}

	g, err := s.StartGame(ctx, room.ID, big, evs("start"), ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	// Segunda escritura con un estado aun mayor (cada mano con una carta mas).
	for i := range st.Players {
		st.Players[i].Hand = append(st.Players[i].Hand, v3Card{ID: 5000 + i, Kind: "number", Color: "red", Number: 10})
	}
	bigger := mustJSON(t, st)
	if _, err := s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		if string(state) != string(big) {
			return MutateResult{}, fmt.Errorf("estado leido truncado: %d de %d bytes", len(state), len(big))
		}
		return MutateResult{State: bigger, Winner: -1}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	cur, err := s2.GetCurrentGame(ctx, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cur.State) != len(bigger) || string(cur.State) != string(bigger) {
		t.Fatalf("estado grande truncado: %d de %d bytes", len(cur.State), len(bigger))
	}
	var stored int
	if err := s2.db.QueryRowContext(ctx, `SELECT length(state_json) FROM games WHERE id = ?`, g.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != len(bigger) {
		t.Fatalf("length(state_json) = %d, se esperaban %d", stored, len(bigger))
	}
	var back v3State
	if err := json.Unmarshal(cur.State, &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Players) != 6 || len(back.Players[5].Hand) != 31 || back.LastPlay == nil || len(back.LastPlay.Extra) != 6 {
		t.Fatalf("estado grande releido incompleto")
	}
}

// v4: reglas opcionales 7/0 al crear la sala (encendidas y apagadas).
func TestCreateRoomHouseRules(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	def := DefaultRoomConfig()
	if def.Rule7Swap || def.Rule0Rotate {
		t.Fatalf("las reglas deben venir apagadas por defecto: %+v", def)
	}
	cases := []struct {
		code string
		cfg  RoomConfig
	}{
		{"RULN", RoomConfig{GameMode: ModeNoMercy, MatchTimerMinutes: 15, OutOfTurnPenalty: true}},
		{"RULY", RoomConfig{GameMode: ModeNoMercy, MatchTimerMinutes: 15, OutOfTurnPenalty: true,
			Rule7Swap: true, Rule0Rotate: true}},
		{"RUL7", RoomConfig{GameMode: ModeClassic, MatchTimerMinutes: 0, Rule7Swap: true}},
		{"RUL0", RoomConfig{GameMode: ModeClassic, MatchTimerMinutes: 10, Rule0Rotate: true}},
	}
	for _, c := range cases {
		sess := mustSession(t, s, "rules-"+c.code)
		room, _, err := s.CreateRoom(ctx, c.code, sess.ID, "Ana", c.cfg)
		if err != nil {
			t.Fatalf("%s: %v", c.code, err)
		}
		if room.Config != c.cfg {
			t.Fatalf("%s: config devuelta = %+v", c.code, room.Config)
		}
		got, err := s.GetRoomByCode(ctx, c.code)
		if err != nil {
			t.Fatal(err)
		}
		if got.Config != c.cfg {
			t.Fatalf("%s: config leida = %+v, se esperaba %+v", c.code, got.Config, c.cfg)
		}
		var r7, r0 int
		if err := s.db.QueryRowContext(ctx,
			`SELECT rule_7_swap, rule_0_rotate FROM rooms WHERE code = ?`, c.code).Scan(&r7, &r0); err != nil {
			t.Fatal(err)
		}
		if r7 != boolToInt(c.cfg.Rule7Swap) || r0 != boolToInt(c.cfg.Rule0Rotate) {
			t.Fatalf("%s: columnas = %d/%d", c.code, r7, r0)
		}
	}
}

// v4: UpdateRoomConfig enciende y apaga las reglas opcionales.
func TestUpdateRoomConfigHouseRules(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "URUL")

	on := DefaultRoomConfig()
	on.Rule7Swap = true
	on.Rule0Rotate = true
	r, err := s.UpdateRoomConfig(ctx, room.ID, on)
	if err != nil {
		t.Fatal(err)
	}
	if r.Config != on {
		t.Fatalf("config devuelta = %+v", r.Config)
	}
	got, err := s.GetRoomByCode(ctx, "URUL")
	if err != nil || got.Config != on {
		t.Fatalf("config leida = %+v (%v)", got.Config, err)
	}

	only0 := on
	only0.Rule7Swap = false
	if _, err := s.UpdateRoomConfig(ctx, room.ID, only0); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetRoomByCode(ctx, "URUL")
	if err != nil || got.Config != only0 {
		t.Fatalf("config leida = %+v (%v), se esperaba %+v", got.Config, err, only0)
	}

	off := DefaultRoomConfig()
	if _, err := s.UpdateRoomConfig(ctx, room.ID, off); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetRoomByCode(ctx, "URUL")
	if err != nil || got.Config != off {
		t.Fatalf("config leida = %+v (%v), se esperaba %+v", got.Config, err, off)
	}
}

// v4: los CHECK de 003 rechazan valores fuera de {0,1} via SQL crudo.
func TestHouseRulesChecksInSQL(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "RCHK")
	for _, col := range []string{"rule_7_swap", "rule_0_rotate"} {
		for _, v := range []any{2, -1, "si"} {
			if _, err := s.db.ExecContext(ctx,
				`UPDATE rooms SET `+col+` = ? WHERE id = ?`, v, room.ID); err == nil {
				t.Fatalf("%s = %v: se esperaba error de CHECK/STRICT", col, v)
			}
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO rooms (code, status, `+col+`, created_at, updated_at)
			 VALUES ('RBAD', 'lobby', 2, 1, 1)`); err == nil {
			t.Fatalf("INSERT %s = 2: se esperaba error de CHECK", col)
		}
	}
	got, err := s.GetRoomByCode(ctx, "RCHK")
	if err != nil || got.Config.Rule7Swap || got.Config.Rule0Rotate {
		t.Fatalf("la sala cambio tras los rechazos: %+v (%v)", got.Config, err)
	}
}

// v4: una BD v3 (migraciones hasta 002) con salas migra a 003; las salas
// quedan con las reglas apagadas y conservan su configuracion. Reabrir es
// idempotente.
func TestMigrateToHouseRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v3.db")
	ctx := context.Background()

	old, err := openUpTo(path, 2)
	if err != nil {
		t.Fatalf("abrir v3: %v", err)
	}
	var cols int
	if err := old.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('rooms')
		  WHERE name IN ('rule_7_swap', 'rule_0_rotate')`).Scan(&cols); err != nil {
		t.Fatal(err)
	}
	if cols != 0 {
		t.Fatal("la BD v3 no deberia tener columnas de reglas opcionales")
	}
	sess := mustSession(t, old, "v3host")
	classic := RoomConfig{GameMode: ModeClassic, MatchTimerMinutes: 5, OutOfTurnPenalty: false}
	if _, err := old.db.ExecContext(ctx,
		`INSERT INTO rooms (code, status, game_mode, match_timer_minutes, out_of_turn_penalty,
		                    created_at, updated_at)
		 VALUES ('V3NM', 'lobby', 'no_mercy', 15, 1, 10, 20),
		        ('V3CL', 'finished', 'classic', 5, 0, 10, 20)`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.db.ExecContext(ctx,
		`INSERT INTO players (room_id, session_id, name, is_bot, seat, created_at)
		 SELECT id, ?, 'Ana', 0, 0, 10 FROM rooms WHERE code = 'V3NM'`, sess.ID); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	for round := 1; round <= 2; round++ {
		s, err := Open(path)
		if err != nil {
			t.Fatalf("abrir v4 (vuelta %d): %v", round, err)
		}
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		migs, _ := listMigrations()
		if n != len(migs) || n < 3 {
			t.Fatalf("vuelta %d: schema_migrations = %d, se esperaban %d", round, n, len(migs))
		}
		var strict int
		if err := s.db.QueryRowContext(ctx,
			`SELECT strict FROM pragma_table_list WHERE name = 'rooms'`).Scan(&strict); err != nil {
			t.Fatal(err)
		}
		if strict != 1 {
			t.Fatal("rooms dejo de ser STRICT")
		}
		var bad int
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM rooms WHERE rule_7_swap <> 0 OR rule_0_rotate <> 0`).Scan(&bad); err != nil {
			t.Fatal(err)
		}
		if bad != 0 {
			t.Fatalf("vuelta %d: %d salas con reglas encendidas tras migrar", round, bad)
		}
		nm, err := s.GetRoomByCode(ctx, "V3NM")
		if err != nil {
			t.Fatal(err)
		}
		legacy := DefaultRoomConfig()
		legacy.TurnSeconds = 0 // 004: las salas migradas quedan sin limite por turno
		if nm.Config != legacy {
			t.Fatalf("vuelta %d: sala no_mercy migrada = %+v", round, nm.Config)
		}
		cl, err := s.GetRoomByCode(ctx, "V3CL")
		if err != nil {
			t.Fatal(err)
		}
		if cl.Config != classic || cl.Status != RoomFinished {
			t.Fatalf("vuelta %d: sala classic migrada = %+v", round, cl)
		}
		players, err := s.ListPlayers(ctx, nm.ID)
		if err != nil || len(players) != 1 {
			t.Fatalf("vuelta %d: jugadores tras migrar = %v (%v)", round, players, err)
		}
		// Tras migrar, las salas viejas aceptan las reglas nuevas.
		if round == 1 {
			on := classic
			on.Rule0Rotate = true
			if _, err := s.UpdateRoomConfig(ctx, cl.ID, on); err != nil {
				t.Fatal(err)
			}
			got, err := s.GetRoomByCode(ctx, "V3CL")
			if err != nil || got.Config != on {
				t.Fatalf("config tras actualizar = %+v (%v)", got.Config, err)
			}
			if _, err := s.UpdateRoomConfig(ctx, cl.ID, classic); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// KeepPlayers deja en la sala solo a los indicados (revancha con quienes
// aceptaron): asientos consecutivos en el mismo orden y, si el anfitrion se
// fue, pasa al primer humano que queda. Solo con la partida terminada.
func TestKeepPlayers(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, host := newRoom(t, s, "KEEP")
	b := mustSession(t, s, "b")
	c := mustSession(t, s, "c")
	pb, _ := s.AddPlayer(ctx, room.ID, b.ID, "Bea", false, 6)
	bot, _ := s.AddPlayer(ctx, room.ID, 0, "Bot", true, 6)
	pc, _ := s.AddPlayer(ctx, room.ID, c.ID, "Caro", false, 6)
	keep := []int64{pb.ID, bot.ID, pc.ID} // el anfitrion (asiento 0) no acepto

	if _, err := s.KeepPlayers(ctx, room.ID, keep); !errors.Is(err, ErrConflict) {
		t.Fatalf("en espera: esperaba ErrConflict, got %v", err)
	}
	g, err := s.StartGame(ctx, room.ID, []byte(`{}`), nil, ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.KeepPlayers(ctx, room.ID, keep); !errors.Is(err, ErrConflict) {
		t.Fatalf("en juego: esperaba ErrConflict, got %v", err)
	}
	if _, err := s.UpdateGame(ctx, g.ID, func([]byte) (MutateResult, error) {
		return MutateResult{State: []byte(`{}`), Finished: true, Winner: 0}, nil
	}); err != nil {
		t.Fatal(err)
	}
	r, err := s.KeepPlayers(ctx, room.ID, keep)
	if err != nil {
		t.Fatal(err)
	}
	ps, _ := s.ListPlayers(ctx, room.ID)
	if len(ps) != 3 || ps[0].ID != pb.ID || ps[1].ID != bot.ID || ps[2].ID != pc.ID {
		t.Fatalf("jugadores: %+v", ps)
	}
	for i, p := range ps {
		if p.Seat != i {
			t.Fatalf("asiento %d de %s, quiero %d", p.Seat, p.Name, i)
		}
	}
	if r.HostPlayerID != pb.ID {
		t.Fatalf("anfitrion %d, quiero Bea (%d)", r.HostPlayerID, pb.ID)
	}
	if _, err := s.GetPlayerBySession(ctx, room.ID, host.SessionID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("el anfitrion sigue en la sala: %v", err)
	}
	if _, err := s.KeepPlayers(ctx, room.ID, []int64{bot.ID}); !errors.Is(err, ErrNoHumans) {
		t.Fatalf("sin humanos: esperaba ErrNoHumans, got %v", err)
	}
}
