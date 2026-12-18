package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestChatMessages(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, host := newRoom(t, s, "CHAT")
	other, otherHost := newRoom(t, s, "OTRA")

	empty, err := s.ListChatMessages(ctx, room.ID, 0, 50)
	if err != nil || len(empty) != 0 {
		t.Fatalf("chat vacio = %v %+v", err, empty)
	}
	texts := []string{"hola", "gg \U0001F602\U0001F525", strings.Repeat("\u00f1", MaxChatText)}
	var ids []int64
	for _, txt := range texts {
		m, err := s.AddChatMessage(ctx, room.ID, host.ID, txt)
		if err != nil {
			t.Fatalf("AddChatMessage(%q): %v", txt, err)
		}
		if m.Name != "Host" || m.Seat != 0 || m.Text != txt || m.ID <= 0 {
			t.Fatalf("mensaje = %+v", m)
		}
		ids = append(ids, m.ID)
	}
	if _, err := s.AddChatMessage(ctx, other.ID, otherHost.ID, "en otra sala"); err != nil {
		t.Fatal(err)
	}

	all, err := s.ListChatMessages(ctx, room.ID, 0, 50)
	if err != nil || len(all) != 3 {
		t.Fatalf("ListChatMessages = %v %d", err, len(all))
	}
	for i, m := range all {
		if m.ID != ids[i] || m.Text != texts[i] {
			t.Fatalf("mensaje %d = %+v", i, m)
		}
	}
	last2, _ := s.ListChatMessages(ctx, room.ID, 0, 2)
	if len(last2) != 2 || last2[0].ID != ids[1] || last2[1].ID != ids[2] {
		t.Fatalf("ultimos 2 = %+v", last2)
	}
	after, _ := s.ListChatMessages(ctx, room.ID, ids[1], 50)
	if len(after) != 1 || after[0].ID != ids[2] {
		t.Fatalf("despues de %d = %+v", ids[1], after)
	}

	// Validaciones.
	if _, err := s.AddChatMessage(ctx, room.ID, otherHost.ID, "intruso"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("jugador de otra sala: %v", err)
	}
	for _, bad := range []string{"", strings.Repeat("a", MaxChatText+1), "\xff"} {
		if _, err := s.AddChatMessage(ctx, room.ID, host.ID, bad); err == nil {
			t.Fatalf("texto invalido %q aceptado", bad)
		}
	}
}

func TestTurnTimerConfig(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "TURN")
	if room.Config.TurnTimerSeconds != DefaultTurnTimer {
		t.Fatalf("turno por defecto = %d", room.Config.TurnTimerSeconds)
	}
	for _, v := range TurnTimerOptions {
		cfg := room.Config
		cfg.TurnTimerSeconds = v
		got, err := s.UpdateRoomConfig(ctx, room.ID, cfg)
		if err != nil || got.Config.TurnTimerSeconds != v {
			t.Fatalf("UpdateRoomConfig(%d) = %v %+v", v, err, got.Config)
		}
	}
	cfg := room.Config
	cfg.TurnTimerSeconds = 45
	if _, err := s.UpdateRoomConfig(ctx, room.ID, cfg); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("turno 45: %v", err)
	}
}

func TestListPlayingGames(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	a, _ := newRoom(t, s, "PLAA")
	b, _ := newRoom(t, s, "PLAB")
	ga, err := s.StartGame(ctx, a.ID, []byte(`{}`), nil, ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartGame(ctx, b.ID, []byte(`{}`), nil, ModeClassic, ClockState{Enabled: true, RemainingMs: 1000}); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListPlayingGames(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListPlayingGames = %v %d", err, len(list))
	}
	if _, err := s.UpdateGame(ctx, ga.ID, func([]byte) (MutateResult, error) {
		return MutateResult{State: []byte(`{}`), Finished: true, Winner: 0}, nil
	}); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListPlayingGames(ctx)
	if len(list) != 1 || list[0].RoomID != b.ID {
		t.Fatalf("tras terminar una: %+v", list)
	}
}

func TestSetPlayerAvatar(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, host := newRoom(t, s, "AVAT")
	other, _ := newRoom(t, s, "OTRA")

	if host.AvatarIcon != "" || host.AvatarColor != "" {
		t.Fatalf("avatar inicial %+v", host)
	}
	if err := s.SetPlayerAvatar(ctx, room.ID, host.ID, "fox", "teal"); err != nil {
		t.Fatal(err)
	}
	ps, err := s.ListPlayers(ctx, room.ID)
	if err != nil || len(ps) != 1 || ps[0].AvatarIcon != "fox" || ps[0].AvatarColor != "teal" {
		t.Fatalf("ListPlayers = %v %+v", err, ps)
	}
	p, err := s.GetPlayerBySession(ctx, room.ID, host.SessionID)
	if err != nil || p.AvatarIcon != "fox" {
		t.Fatalf("GetPlayerBySession = %v %+v", err, p)
	}
	// Volver al avatar por defecto.
	if err := s.SetPlayerAvatar(ctx, room.ID, host.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	// Jugador de otra sala o inexistente.
	if err := s.SetPlayerAvatar(ctx, other.ID, host.ID, "fox", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("otra sala: %v", err)
	}
	if err := s.SetPlayerAvatar(ctx, room.ID, 9999, "fox", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("inexistente: %v", err)
	}
	if err := s.SetPlayerAvatar(ctx, room.ID, host.ID, strings.Repeat("x", 17), ""); err == nil {
		t.Fatalf("clave larga aceptada")
	}
}

func TestSpecialWinAndCapacityConfig(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	room, _ := newRoom(t, s, "CAPA")
	if room.Config.SpecialWin || room.Config.MaxPlayers != DefaultRoomPlayers {
		t.Fatalf("defaults %+v", room.Config)
	}
	cfg := DefaultRoomConfig()
	cfg.SpecialWin = true
	cfg.MaxPlayers = MaxRoomPlayers
	got, err := s.UpdateRoomConfig(ctx, room.ID, cfg)
	if err != nil || got.Config != cfg {
		t.Fatalf("UpdateRoomConfig = %v %+v", err, got.Config)
	}
	// Con capacidad 12 entran 12 jugadores y el 13 no.
	for i := 1; i < MaxRoomPlayers; i++ {
		if _, err := s.AddPlayer(ctx, room.ID, 0, "Bot"+string(rune('A'+i)), true, cfg.MaxPlayers); err != nil {
			t.Fatalf("jugador %d: %v", i, err)
		}
	}
	if _, err := s.AddPlayer(ctx, room.ID, 0, "Extra", true, cfg.MaxPlayers); !errors.Is(err, ErrRoomFull) {
		t.Fatalf("13: %v", err)
	}
	cfg.MaxPlayers = 13
	if _, err := s.UpdateRoomConfig(ctx, room.ID, cfg); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("capacidad 13: %v", err)
	}
}
