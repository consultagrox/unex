package engine

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"
)

// cb fabrica cartas de prueba con IDs unicos.
type cb struct{ id int }

func newCB() *cb { return &cb{id: 1000} }

func (b *cb) next() int { b.id++; return b.id }

func (b *cb) num(c Color, n int) Card {
	return Card{ID: b.next(), Kind: KindNumber, Color: c, Number: n}
}

func (b *cb) act(k Kind, c Color) Card { return Card{ID: b.next(), Kind: k, Color: c} }

func (b *cb) wild(k Kind) Card { return Card{ID: b.next(), Kind: k} }

// many crea n cartas numero del color y numero dados.
func (b *cb) many(n int, c Color, num int) []Card {
	out := make([]Card, n)
	for i := range out {
		out[i] = b.num(c, num)
	}
	return out
}

var testNames = []string{"Ana", "Beto", "Caro", "Dani", "Eva", "Fede", "Gina", "Hugo", "Ines", "Juan", "Kiko", "Luz"}

// mkGame arma un Game controlado: manos dadas, tope dado (el descarte es
// solo el tope) y mazo dado (el tope del mazo es el ultimo elemento).
func mkGame(hands [][]Card, top Card, draw []Card) *Game {
	g := &Game{
		Players:      make([]Player, len(hands)),
		DrawPile:     append([]Card{}, draw...),
		Discard:      []Card{top},
		CurrentColor: top.Color,
		Turn:         0,
		Direction:    1,
		Phase:        PhasePlay,
		RouletteSeat: NoSeat,
		Winner:       NoSeat,
		NextCardID:   DeckSize + 1,
	}
	if !top.Color.Valid() {
		g.CurrentColor = Red
	}
	for i, h := range hands {
		g.Players[i] = Player{Seat: i, Name: testNames[i], Hand: append([]Card{}, h...)}
	}
	return g
}

func newRNG() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

// mustApply aplica la accion y falla el test si hay error.
func mustApply(t *testing.T, g *Game, seat int, a Action) []Event {
	t.Helper()
	evs, err := g.Apply(seat, a, newRNG())
	if err != nil {
		t.Fatalf("Apply(%d, %+v) error inesperado: %v", seat, a, err)
	}
	return evs
}

// mustFail aplica la accion, exige el error dado y que el estado no cambie.
func mustFail(t *testing.T, g *Game, seat int, a Action, want error) {
	t.Helper()
	before := toJSON(t, g)
	_, err := g.Apply(seat, a, newRNG())
	if err != want {
		t.Fatalf("Apply(%d, %+v) = %v, se esperaba %v", seat, a, err, want)
	}
	if after := toJSON(t, g); after != before {
		t.Fatalf("Apply con error modifico el estado:\nantes:   %s\ndespues: %s", before, after)
	}
}

func toJSON(t *testing.T, g *Game) string {
	t.Helper()
	b, err := json.Marshal(g)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(b)
}

func play(id int) Action { return Action{Type: ActPlay, CardID: id} }

func ids(cards []Card) map[int]bool {
	m := map[int]bool{}
	for _, c := range cards {
		m[c.ID] = true
	}
	return m
}

func sameIDs(a, b []Card) bool {
	if len(a) != len(b) {
		return false
	}
	ma := ids(a)
	for _, c := range b {
		if !ma[c.ID] {
			return false
		}
	}
	return true
}

func hasEvent(evs []Event, typ EventType, substr string) bool {
	for _, e := range evs {
		if e.Type == typ && strings.Contains(e.Text, substr) {
			return true
		}
	}
	return false
}

// totalCards cuenta manos + mazo + descarte.
func totalCards(g *Game) int {
	n := len(g.DrawPile) + len(g.Discard)
	for _, p := range g.Players {
		n += len(p.Hand)
	}
	return n
}
