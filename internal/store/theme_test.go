package store

import (
	"context"
	"errors"
	"testing"
)

// v11: diseno de mesa por sala.
func TestSetRoomTheme(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "TEMA")
	if room.Theme != "pano" {
		t.Fatalf("tema por defecto = %q", room.Theme)
	}
	for _, th := range Themes {
		got, err := s.SetRoomTheme(ctx, room.ID, th)
		if err != nil || got.Theme != th {
			t.Fatalf("SetRoomTheme(%q) = %q, %v", th, got.Theme, err)
		}
	}
	if r, _ := s.GetRoomByCode(ctx, "TEMA"); r.Theme != "eclipse" {
		t.Fatalf("tema guardado = %q", r.Theme)
	}
	if _, err := s.SetRoomTheme(ctx, room.ID, "lava"); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("tema invalido: %v", err)
	}
	if _, err := s.SetRoomTheme(ctx, 999999, "aurora"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("sala inexistente: %v", err)
	}
	// El CHECK de SQL tambien rechaza valores desconocidos.
	if _, err := s.db.ExecContext(ctx, `UPDATE rooms SET table_theme = 'lava' WHERE id = ?`, room.ID); err == nil {
		t.Fatal("el CHECK de table_theme no rechazo 'lava'")
	}
}
