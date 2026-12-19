package web

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

func rematchForm(gameID int64) url.Values {
	return url.Values{"game": {strconv.FormatInt(gameID, 10)}}
}

func TestRematchSameRoomAndFreshRound(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b, c := e.newClient(), e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Ana"}, "mode": {"classic"}, "timer": {"5"}, "rule7": {"1"}, "rules_present": {"1"}})
	b.join("Beto", code)
	c.join("Caro", code)
	p := "/r/" + code
	expectBoard(t, a.post(p+"/start", nil))
	originalRoom, original, originalState := e.state(code)
	vote := url.Values{"game": {strconv.FormatInt(original.ID, 10)}, "target": {"2"}}
	expectBoard(t, a.post(p+"/vote", vote))
	expectBoard(t, b.post(p+"/vote", vote))
	if !strings.Contains(c.get(p).body, "data-expelled") {
		t.Fatal("expulsion no visible")
	}
	expectFlash(t, a.post(p+"/rematch", rematchForm(original.ID)), msgNotFinished)
	finish := func() {
		t.Helper()
		fc.Advance(6 * time.Minute)
		e.srv.checkClocks(t.Context())
		room, game, g := e.state(code)
		if room.Status != store.RoomFinished || game.Status != store.GameFinished || g.Phase != engine.PhaseFinished {
			t.Fatalf("partida no terminada: %s / %s / %s", room.Status, game.Status, g.Phase)
		}
	}
	finish()
	if r := c.post(p+"/rematch", rematchForm(original.ID)); r.status != 403 {
		t.Fatal("expulsado pudo votar")
	}
	expectBoard(t, b.post(p+"/rematch", rematchForm(original.ID)))
	expectFlash(t, a.post(p+"/rematch", nil), msgConflict)
	expectBoard(t, a.post(p+"/rematch", rematchForm(original.ID)))
	room, fresh, state := e.state(code)
	if room.ID != originalRoom.ID || room.Code != originalRoom.Code || fresh.ID == original.ID || fresh.Version != 1 || room.Config != originalRoom.Config {
		t.Fatalf("esperaba misma sala y reglas con partida nueva: sala %s id %d v%d", room.Code, fresh.ID, fresh.Version)
	}
	if state.Phase != engine.PhasePlay || state.PendingDraw != 0 || state.Race.Until != 0 || len(state.Players) != len(originalState.Players) {
		t.Fatal("la nueva ronda no arranco limpia")
	}
	for i, player := range state.Players {
		if player.Name != originalState.Players[i].Name || player.Eliminated || player.Exit != "" || player.VoteCount() != 0 || len(player.Hand) != 7 {
			t.Fatalf("asiento %d no fue restablecido", i)
		}
	}
	events, err := e.st.ListRecentEvents(context.Background(), fresh.ID, 20)
	if err != nil || len(events) == 0 {
		t.Fatalf("faltan eventos nuevos: %v", err)
	}
	for _, event := range events {
		if event.Type == "vote" || event.GameID != fresh.ID {
			t.Fatal("historial de otra ronda")
		}
	}
	expectFlash(t, a.post(p+"/rematch", rematchForm(original.ID)), msgNotFinished)
	finish()
	expectFlash(t, a.post(p+"/rematch", rematchForm(original.ID)), msgConflict)
	_, current, _ := e.state(code)
	if current.ID != fresh.ID {
		t.Fatal("un boton antiguo inicio otra ronda")
	}
	expectBoard(t, b.post(p+"/rematch", rematchForm(fresh.ID)))
	expectBoard(t, a.post(p+"/rematch", rematchForm(fresh.ID)))
}
