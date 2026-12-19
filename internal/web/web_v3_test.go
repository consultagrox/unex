package web

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"avalancha/internal/engine"
)

// ---------- v3: metadatos de animacion y mazo de 176 ----------

var (
	reAnimMeta = regexp.MustCompile(`<div id="anim-meta" hidden([^>]*)>`)
	reAttr     = regexp.MustCompile(`\s(data-[a-z-]+)="([^"]*)"`)
	// Todo atributo cuyo nombre termina en "card" y lleva un ID numerico
	// (data-card, data-play-card, data-oot-card, data-top-card).
	reAnyCardAttr = regexp.MustCompile(`\s(data-[a-z-]*card)="(\d+)"`)
)

// animMeta devuelve los atributos data-* de #anim-meta.
func animMeta(t *testing.T, html string) map[string]string {
	t.Helper()
	m := reAnimMeta.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("no hay #anim-meta en el board")
	}
	out := map[string]string{}
	for _, a := range reAttr.FindAllStringSubmatch(m[1], -1) {
		out[a[1]] = a[2]
	}
	return out
}

// expectMeta verifica pares atributo=valor de #anim-meta.
func expectMeta(t *testing.T, who string, meta map[string]string, kv ...string) {
	t.Helper()
	for i := 0; i+1 < len(kv); i += 2 {
		if got, ok := meta[kv[i]]; !ok || got != kv[i+1] {
			t.Fatalf("%s: %s=%q (presente %v), quiero %q; meta %v", who, kv[i], got, ok, kv[i+1], meta)
		}
	}
}

// expectNoForeignIDs verifica que ningun atributo de carta ni hx-vals del
// board de seat revele una carta de mano ajena. Los IDs permitidos son los
// de la mano propia y el tope (publico); 0 significa "sin carta".
func expectNoForeignIDs(t *testing.T, e *env, code string, seat int, html string) {
	t.Helper()
	_, _, g := e.state(code)
	others := map[int]bool{}
	for i, p := range g.Players {
		if i == seat {
			continue
		}
		for _, c := range p.Hand {
			others[c.ID] = true
		}
	}
	for _, m := range reAnyCardAttr.FindAllStringSubmatch(html, -1) {
		id, _ := strconv.Atoi(m[2])
		if others[id] {
			t.Fatalf("asiento %d: %s=%d es una carta de mano ajena", seat, m[1], id)
		}
		if m[1] == "data-top-card" && id != g.Top().ID {
			t.Fatalf("asiento %d: data-top-card=%d no es el tope %d", seat, id, g.Top().ID)
		}
	}
	for _, id := range idsIn(reValsCard, html) {
		if others[id] {
			t.Fatalf("asiento %d: hx-vals con carta ajena %d", seat, id)
		}
	}
}

// prepareSimpleTurn deja a Alice (asiento 0) en su turno con un 3 del color
// actual como primera carta y sin robo pendiente. Devuelve el ID de esa carta.
func prepareSimpleTurn(e *env, code string) int {
	e.t.Helper()
	var id int
	e.mutate(code, func(g *engine.Game) {
		g.Phase = engine.PhasePlay
		g.Turn = 0
		g.PendingDraw = 0
		g.DrewThisTurn = false
		c := &g.Players[0].Hand[0]
		c.Kind, c.Color, c.Number = engine.KindNumber, g.CurrentColor, 3
		id = c.ID
	})
	return id
}

func TestAnimMetaPlayAndDraw(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "timer": {"0"}})
	b.join("Bob", code)
	r := a.post("/r/"+code+"/start", nil)
	expectBoard(t, r)
	_, game, _ := e.state(code)
	expectMeta(t, "inicio", animMeta(t, r.body),
		"data-version", strconv.FormatInt(game.Version, 10),
		"data-play-fresh", "false", "data-play-seat", "-1", "data-play-card", "0",
		"data-oot-seat", "-1", "data-oot-card", "0", "data-draw-seat", "-1", "data-draw-count", "0")
	// Anclas de trayectoria.
	for _, want := range []string{`id="deck"`, `id="discard-top"`, `data-top-card="`, `class="opp`, `data-keep="hand" data-seat="0"`} {
		if !strings.Contains(r.body, want) {
			t.Fatalf("board de Alice sin %q", want)
		}
	}
	if !regexp.MustCompile(`<li class="opp[^"]*" data-seat="1">`).MatchString(r.body) {
		t.Fatalf("el chip de Bob no lleva data-seat=1")
	}

	// (a) Alice juega: Bob ve la jugada fresca desde el asiento 0.
	card := prepareSimpleTurn(e, code)
	r = a.post("/r/"+code+"/play", url.Values{"card": {strconv.Itoa(card)}})
	expectBoard(t, r)
	_, game, g := e.state(code)
	if g.Top().ID != card {
		t.Fatalf("tope %d, quiero %d", g.Top().ID, card)
	}
	ver := strconv.FormatInt(game.Version, 10)
	expectMeta(t, "Alice tras jugar", animMeta(t, r.body),
		"data-version", ver, "data-play-fresh", "true", "data-play-seat", "0", "data-play-me", "true",
		"data-play-card", strconv.Itoa(card), "data-play-extra", "0")
	html := b.get("/r/" + code).body
	expectMeta(t, "Bob tras jugar Alice", animMeta(t, html),
		"data-version", ver, "data-play-fresh", "true", "data-play-seat", "0", "data-play-me", "false",
		"data-play-card", strconv.Itoa(card), "data-oot-seat", "-1")
	if !strings.Contains(html, `id="discard-top" data-top-card="`+strconv.Itoa(card)+`"`) {
		t.Fatalf("el tope de Bob no es la carta jugada")
	}
	expectNoForeignIDs(t, e, code, 1, html)

	// (b) Bob roba: ya no hay jugada fresca.
	if g.Actor() != 1 {
		t.Fatalf("actor %d tras el 3", g.Actor())
	}
	r = b.post("/r/"+code+"/draw", nil)
	expectBoard(t, r)
	expectMeta(t, "Bob tras robar", animMeta(t, r.body), "data-play-fresh", "false", "data-play-seat", "-1", "data-play-card", "0")
	html = a.get("/r/" + code).body
	expectMeta(t, "Alice tras robar Bob", animMeta(t, html), "data-play-fresh", "false", "data-play-seat", "-1")
	expectNoForeignIDs(t, e, code, 0, html)
	expectNoForeignIDs(t, e, code, 1, r.body)
}

func TestAnimMetaOutOfTurn(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "timer": {"0"}}) // castigo activo por defecto
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	_, _, g := e.state(code)
	if g.Actor() != 0 {
		t.Fatalf("actor inicial %d", g.Actor())
	}
	card := g.Players[1].Hand[0].ID

	// (c) Bob tira fuera de turno: solo el ve el ID de la carta devuelta.
	r := b.post("/r/"+code+"/play", url.Values{"card": {strconv.Itoa(card)}})
	expectBoard(t, r)
	expectMeta(t, "Bob castigado", animMeta(t, r.body),
		"data-oot-seat", "1", "data-oot-me", "true", "data-oot-card", strconv.Itoa(card),
		"data-play-fresh", "false", "data-play-seat", "-1")
	expectNoForeignIDs(t, e, code, 1, r.body)

	html := a.get("/r/" + code).body
	expectMeta(t, "Alice ve el castigo", animMeta(t, html),
		"data-oot-seat", "1", "data-oot-me", "false", "data-oot-card", "0")
	// (d) la carta de Bob no aparece en ningun atributo del board de Alice.
	for _, m := range reAnyCardAttr.FindAllStringSubmatch(html, -1) {
		if m[2] == strconv.Itoa(card) {
			t.Fatalf("la carta de Bob aparece en %s del board de Alice", m[1])
		}
	}
	expectNoForeignIDs(t, e, code, 0, html)

	// La siguiente accion valida (ya terminada la animacion del +2 del
	// castigo) limpia el castigo.
	e.mutate(code, func(g *engine.Game) { g.Clock.PausedUntilMs = 0 })
	r = a.post("/r/"+code+"/draw", nil)
	expectBoard(t, r)
	expectMeta(t, "Alice tras robar", animMeta(t, r.body), "data-oot-seat", "-1", "data-oot-card", "0")
}

// TestBuildAnimUnit cubre los casos que el flujo HTTP no fuerza: carta
// jugada que ya no es el tope, Descartar todo y castigo ajeno.
func TestBuildAnimUnit(t *testing.T) {
	g := &engine.Game{
		Players: []engine.Player{
			{Seat: 0, Name: "A", Hand: []engine.Card{{ID: 4, Kind: engine.KindNumber, Color: engine.Red, Number: 10}}},
			{Seat: 1, Name: "B", Hand: []engine.Card{{ID: 7, Kind: engine.KindReverseDraw8}}},
		},
		Discard:     []engine.Card{{ID: 1, Kind: engine.KindNumber, Color: engine.Red, Number: 2}, {ID: 9, Kind: engine.KindDiscardAll, Color: engine.Red}},
		LastPlay:    &engine.PlayInfo{Seat: 1, CardID: 9, ExtraIDs: []int{1, 3}},
		LastPenalty: &engine.PenaltyInfo{Seat: 0, CardID: 4},
		Clock:       engine.Clock{PausedUntilMs: 12345},
	}
	a := buildAnim(g, 8, 0)
	if a.Version != 8 || a.PlaySeat != 1 || a.PlayIsMe || a.PlayCardID != 9 || a.PlayExtra != 2 || !a.PlayFresh ||
		a.OOTSeat != 0 || !a.OOTIsMe || a.OOTCardID != 4 || a.PausedUntilMs != 12345 {
		t.Fatalf("vista A: %+v", a)
	}
	a = buildAnim(g, 8, 1)
	if !a.PlayIsMe || a.OOTSeat != 0 || a.OOTIsMe || a.OOTCardID != 0 {
		t.Fatalf("vista B: %+v", a)
	}
	// Si la carta jugada ya no es el tope, no se expone su ID.
	g.LastPlay.CardID = 7
	if a = buildAnim(g, 8, 0); a.PlayCardID != 0 || !a.PlayFresh || a.PlaySeat != 1 {
		t.Fatalf("carta fuera del tope: %+v", a)
	}
	g.LastPlay, g.LastPenalty = nil, nil
	if a = buildAnim(g, 9, 0); a.PlaySeat != -1 || a.PlayFresh || a.OOTSeat != -1 || a.PlayCardID != 0 {
		t.Fatalf("sin metadatos: %+v", a)
	}

	// Orden de mano con 10 y Reversa +8 (comodines al final).
	g.Players[0].Hand = []engine.Card{
		{ID: 20, Kind: engine.KindDraw10},
		{ID: 21, Kind: engine.KindReverseDraw8},
		{ID: 22, Kind: engine.KindNumber, Color: engine.Red, Number: 10},
		{ID: 23, Kind: engine.KindDraw6},
		{ID: 24, Kind: engine.KindNumber, Color: engine.Red, Number: 9},
		{ID: 25, Kind: engine.KindReverseDraw4},
	}
	g.Phase = engine.PhasePlay
	g.RouletteSeat, g.Winner = engine.NoSeat, engine.NoSeat
	tb, err := buildTable("ABCDE", 9, g, 0, true, nil, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var order []int
	labels := map[int]string{}
	for _, c := range tb.Hand {
		order = append(order, c.ID)
		labels[c.ID] = c.Label
	}
	if want := []int{24, 22, 25, 23, 21, 20}; !equalInts(order, want) {
		t.Fatalf("orden de mano %v, quiero %v", order, want)
	}
	if labels[22] != "10" || tb.Hand[4].Kind != "reverse_draw8" || tb.Hand[4].Color != "wild" {
		t.Fatalf("cartas v3: %+v", tb.Hand)
	}
}

// TestNoMercyDeck176 verifica por HTTP que una partida no_mercy reparte el
// mazo de 176 cartas y que la mesa renderiza #anim-meta.
func TestNoMercyDeck176(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"no_mercy"}, "timer": {"0"}})
	b.join("Bob", code)
	r := a.post("/r/"+code+"/start", nil)
	expectBoard(t, r)
	animMeta(t, r.body)
	_, _, g := e.state(code)
	total := len(g.DrawPile) + len(g.Discard)
	seen := map[int]bool{}
	tens, rev8 := 0, 0
	all := append(append([]engine.Card{}, g.DrawPile...), g.Discard...)
	for _, p := range g.Players {
		total += len(p.Hand)
		all = append(all, p.Hand...)
	}
	for _, c := range all {
		if seen[c.ID] {
			t.Fatalf("ID repetido %d", c.ID)
		}
		seen[c.ID] = true
		if c.Kind == engine.KindNumber && c.Number == 10 {
			tens++
		}
		if c.Kind == engine.KindReverseDraw8 {
			rev8++
		}
	}
	if total != 176 || tens != 8 || rev8 != 4 {
		t.Fatalf("mazo no_mercy: %d cartas, %d dieces, %d reversa +8", total, tens, rev8)
	}
}
