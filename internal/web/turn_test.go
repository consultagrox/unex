package web

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"avalancha/internal/engine"
)

var reTurnDeadline = regexp.MustCompile(`data-turn-deadline="(\d+)"`)

// El formulario acepta los limites de la lista; otro valor se rechaza.
func TestTurnLimitConfig(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Ana"}, "turn": {"15"}})
	if got := e.room(code).Config.TurnSeconds; got != 15 {
		t.Fatalf("TurnSeconds = %d; quiero 15", got)
	}
	r := a.post("/r/"+code+"/config", url.Values{"turn": {"0"}})
	expectBoard(t, r)
	if got := e.room(code).Config.TurnSeconds; got != 0 {
		t.Fatalf("tras config: TurnSeconds = %d; quiero 0", got)
	}
	if !strings.Contains(r.body, "Turno <strong>Sin limite</strong>") {
		t.Errorf("la sala no muestra el limite por turno")
	}
	if r := a.post("/r/"+code+"/config", url.Values{"turn": {"20"}}); strings.Contains(r.body, `class="lobby`) && e.room(code).Config.TurnSeconds == 20 {
		t.Fatal("se acepto un limite fuera de la lista")
	}
	if got := e.room(code).Config.TurnSeconds; got != 0 {
		t.Fatalf("valor invalido cambio la config a %d", got)
	}
	home := a.get("/").body
	if !strings.Contains(home, `name="turn" value="30" checked`) {
		t.Error("el formulario de inicio no marca 30 s por defecto")
	}
}

// Vencido el plazo, el vigilante hace robar y pasar al del turno; la mesa
// lo cuenta a cada jugador.
func TestTurnTimeoutByWatcher(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"classic"}, "timer": {"0"}, "turn": {"15"}})
	b.join("Bob", code)
	r := a.post("/r/"+code+"/start", nil)
	expectBoard(t, r)
	_, _, g := e.state(code)
	actor := g.Actor()
	if g.TurnLimitMs != 15000 || g.TurnDeadlineMs != fc.ms()+15000 {
		t.Fatalf("limite %d plazo %d (ahora %d)", g.TurnLimitMs, g.TurnDeadlineMs, fc.ms())
	}
	if !strings.Contains(r.body, "15 s por turno") {
		t.Error("la cabecera de la mesa no muestra el limite por turno")
	}
	if got := attrInt(t, reTurnDeadline, r.body); got != g.TurnDeadlineMs {
		t.Fatalf("la mesa muestra el plazo %d; quiero %d", got, g.TurnDeadlineMs)
	}
	before := len(g.Players[actor].Hand)

	fc.Advance(10 * time.Second)
	if n := e.srv.checkClocks(context.Background()); n != 0 {
		t.Fatalf("el vigilante actuo %d veces antes del plazo", n)
	}

	fc.Advance(6 * time.Second)
	if n := e.srv.checkClocks(context.Background()); n != 1 {
		t.Fatalf("el vigilante actuo %d veces; quiero 1", n)
	}
	_, _, g = e.state(code)
	if g.Actor() == actor || len(g.Players[actor].Hand) != before+1 {
		t.Fatalf("tras vencer: actor %d (antes %d), mano %d (antes %d)", g.Actor(), actor, len(g.Players[actor].Hand), before)
	}
	if g.LastNotice == nil || g.LastNotice.Kind != engine.NoticeTimeout {
		t.Fatalf("aviso %+v; quiero timeout", g.LastNotice)
	}
	if n := e.srv.checkClocks(context.Background()); n != 0 {
		t.Fatalf("segunda pasada actuo %d veces", n)
	}

	mine, other := a, b
	if actor == 1 {
		mine, other = b, a
	}
	if html := mine.get("/r/" + code).body; !strings.Contains(html, "Se acabo tu tiempo: robaste 1") {
		t.Error("el que vencio no ve su aviso")
	}
	name := g.Players[actor].Name
	if html := other.get("/r/" + code).body; !strings.Contains(html, name+" se quedo sin tiempo: roba 1") {
		t.Error("el rival no ve el aviso de tiempo agotado")
	}
}
