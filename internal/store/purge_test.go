package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Purge borra las salas sin actividad (sala ni partida) desde antes del
// corte, con sus jugadores, partidas y eventos, y las sesiones viejas que ya
// no tienen asiento. Lo reciente queda intacto.
func TestPurgeIdle(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	old := time.Now().Add(-10 * 24 * time.Hour).UnixMilli()

	vieja, _ := newRoom(t, s, "VIEJA")
	if _, err := s.StartGame(ctx, vieja.ID, []byte(`{"n":0}`), evs("start"), ModeNoMercy, ClockState{}); err != nil {
		t.Fatal(err)
	}
	conJuego, _ := newRoom(t, s, "JUEGO") // sala vieja con partida reciente: se queda
	if _, err := s.StartGame(ctx, conJuego.ID, []byte(`{"n":0}`), nil, ModeNoMercy, ClockState{}); err != nil {
		t.Fatal(err)
	}
	newRoom(t, s, "NUEVA")
	mustSession(t, s, "suelta")   // vieja y sin asiento: se borra
	mustSession(t, s, "reciente") // nueva y sin asiento: se queda

	for _, q := range []string{
		`UPDATE rooms SET created_at = ?, updated_at = ? WHERE code IN ('VIEJA', 'JUEGO')`,
		`UPDATE games SET created_at = ?, updated_at = ? WHERE room_id = (SELECT id FROM rooms WHERE code = 'VIEJA')`,
		`UPDATE sessions SET created_at = max(?, ?) WHERE token_hash IN ('suelta', 'host-VIEJA', 'host-JUEGO')`,
	} {
		if _, err := s.db.ExecContext(ctx, q, old, old); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.Purge(ctx, time.Now().Add(-7*24*time.Hour))
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if got.Rooms != 1 || got.Sessions != 2 {
		t.Fatalf("Purge = %+v, quiero 1 sala y 2 sesiones (suelta y host de VIEJA)", got)
	}
	if _, err := s.GetRoomByCode(ctx, "VIEJA"); !errors.Is(err, ErrNotFound) {
		t.Errorf("VIEJA sigue: %v", err)
	}
	for _, code := range []string{"JUEGO", "NUEVA"} {
		if _, err := s.GetRoomByCode(ctx, code); err != nil {
			t.Errorf("%s borrada: %v", code, err)
		}
	}
	var n int
	_ = s.db.QueryRowContext(ctx, `SELECT count(*) FROM games WHERE room_id = ?`, vieja.ID).Scan(&n)
	if n != 0 {
		t.Errorf("quedan %d partidas de VIEJA", n)
	}
	_ = s.db.QueryRowContext(ctx, `SELECT count(*) FROM game_events`).Scan(&n)
	if n != 0 {
		t.Errorf("quedan %d eventos de VIEJA", n)
	}
	if _, err := s.GetSessionByTokenHash(ctx, "suelta"); !errors.Is(err, ErrNotFound) {
		t.Errorf("sesion suelta sigue: %v", err)
	}
	for _, h := range []string{"reciente", "host-JUEGO", "host-NUEVA"} {
		if _, err := s.GetSessionByTokenHash(ctx, h); err != nil {
			t.Errorf("sesion %s borrada: %v", h, err)
		}
	}
}
