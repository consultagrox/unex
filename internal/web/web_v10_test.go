package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"avalancha/internal/engine"
)

// ---------- v10: mesa animada (sentido de giro y zoom de quien juega) ----------

func TestTableV10Motion(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Ana"}, "mode": {"classic"}, "quick": {"bots"}})

	// Juega el anfitrion en sentido horario: anillo con clase dir-cw, el
	// asiento propio marcado y los rivales con id estable por asiento.
	e.mutate(code, func(g *engine.Game) { g.Turn = 0; g.Direction = 1 })
	html := a.get("/r/" + code).body
	for _, want := range []string{
		`id="felt-ring" class="felt-ring dir-cw"`,
		`id="me-seat" class="me-seat is-actor"`,
		`id="seat-1" class="opp slot-0"`,
		`id="seat-3" class="opp slot-2"`,
		`class="table-svg"`, `class="lift zc-0"`, `class="opp-stack"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("falta %q en la mesa", want)
		}
	}

	// Antihorario y turno de un bot: el anillo se espeja y el zoom pasa al
	// asiento del rival.
	e.mutate(code, func(g *engine.Game) { g.Turn = 2; g.Direction = -1 })
	html = a.get("/r/" + code).body
	for _, want := range []string{
		`id="felt-ring" class="felt-ring dir-ccw"`,
		`id="me-seat" class="me-seat"`,
		`id="seat-2" class="opp slot-1 is-actor"`,
		`class="lift zc-2"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("falta %q en la mesa", want)
		}
	}
	if n := strings.Count(html, "is-actor"); n != 1 {
		t.Fatalf("se esperaba un solo asiento activo, hay %d", n)
	}
	for seat := 1; seat <= 3; seat++ {
		if n := strings.Count(html, fmt.Sprintf(`id="seat-%d"`, seat)); n != 1 {
			t.Fatalf("id seat-%d aparece %d veces", seat, n)
		}
	}
}

// ULTIMA con 2 cartas solo se ofrece si hay una carta jugable.
func TestUltimaButtonNeedsPlayable(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Ana"}, "mode": {"classic"}, "quick": {"bots"}})
	setHand := func(second engine.Color) {
		e.mutate(code, func(g *engine.Game) {
			g.Turn, g.Phase, g.PendingDraw, g.DrewThisTurn = 0, engine.PhasePlay, 0, false
			top := &g.Discard[len(g.Discard)-1]
			top.Kind, top.Color, top.Number = engine.KindNumber, engine.Red, 5
			g.CurrentColor = engine.Red
			p := &g.Players[0]
			g.DrawPile = append(g.DrawPile, p.Hand[2:]...)
			p.Hand = p.Hand[:2]
			p.Hand[0].Kind, p.Hand[0].Color, p.Hand[0].Number = engine.KindNumber, engine.Blue, 1
			p.Hand[1].Kind, p.Hand[1].Color, p.Hand[1].Number = engine.KindNumber, second, 2
			p.CalledLast = false
		})
	}
	setHand(engine.Green)
	if html := a.get("/r/" + code).body; strings.Contains(html, "btn-last") {
		t.Fatal("sin carta jugable no debe aparecer ULTIMA con 2 cartas")
	}
	expectFlash(t, a.post("/r/"+code+"/call", nil), "si puedes jugar una")
	setHand(engine.Red)
	if html := a.get("/r/" + code).body; !strings.Contains(html, "btn-last") {
		t.Fatal("con una carta del color de la mesa debe aparecer ULTIMA")
	}
}
