package engine

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// mkClassic arma un Game controlado en modo classic.
func mkClassic(hands [][]Card, top Card, draw []Card) *Game {
	g := mkGame(hands, top, draw)
	g.Mode = ModeClassic
	return g
}

// withClock activa el reloj con el restante y la referencia dados.
func withClock(g *Game, rem, ref int64) *Game {
	g.Clock = Clock{Enabled: true, RemainingMs: rem, RefMs: ref}
	return g
}

// ---------- Mazo y cartas ----------

func TestDeckClassicComposicion(t *testing.T) {
	d := NewDeck(ModeClassic)
	if len(d) != 108 || DeckSizeFor(ModeClassic) != 108 || DeckSizeClassic != 108 {
		t.Fatalf("mazo classic con %d cartas, se esperaban 108", len(d))
	}
	seen := map[int]bool{}
	for i, c := range d {
		if c.ID < 1 || c.ID > 108 || seen[c.ID] {
			t.Fatalf("ID invalido o repetido en posicion %d: %d", i, c.ID)
		}
		seen[c.ID] = true
		if c.IsWild() != (c.Color == ColorNone) {
			t.Fatalf("carta %+v: IsWild no coincide con ausencia de color", c)
		}
	}
	type key struct {
		k Kind
		c Color
	}
	counts := map[key]int{}
	nums := map[Color]map[int]int{}
	for _, c := range d {
		counts[key{c.Kind, c.Color}]++
		if c.Kind == KindNumber {
			if nums[c.Color] == nil {
				nums[c.Color] = map[int]int{}
			}
			nums[c.Color][c.Number]++
		}
	}
	for _, col := range Colors {
		if nums[col][0] != 1 {
			t.Errorf("%s 0: %d copias, se esperaba 1", col, nums[col][0])
		}
		for n := 1; n <= 9; n++ {
			if nums[col][n] != 2 {
				t.Errorf("%s %d: %d copias, se esperaban 2", col, n, nums[col][n])
			}
		}
		want := map[Kind]int{KindNumber: 19, KindSkip: 2, KindReverse: 2, KindDraw2: 2}
		for k, w := range want {
			if got := counts[key{k, col}]; got != w {
				t.Errorf("%s %s: %d, se esperaban %d", col, k, got, w)
			}
		}
	}
	if counts[key{KindWild, ColorNone}] != 4 || counts[key{KindWildDraw4, ColorNone}] != 4 {
		t.Errorf("comodines classic: %d wild, %d wild_draw4", counts[key{KindWild, ColorNone}], counts[key{KindWildDraw4, ColorNone}])
	}
	// Ninguna carta exclusiva de no_mercy.
	for _, c := range d {
		switch c.Kind {
		case KindNumber, KindSkip, KindReverse, KindDraw2, KindWild, KindWildDraw4:
		default:
			t.Fatalf("carta exclusiva de no_mercy en el mazo classic: %+v", c)
		}
	}
	// Y el mazo no_mercy no tiene cartas de classic.
	for _, c := range NewDeck(ModeNoMercy) {
		if c.Kind == KindWild || c.Kind == KindWildDraw4 {
			t.Fatalf("carta de classic en el mazo no_mercy: %+v", c)
		}
	}
	if len(NewDeck("")) != 176 || DeckSizeFor("") != 176 || DeckSizeFor(ModeNoMercy) != 176 {
		t.Fatal("modo vacio debe usar el mazo no_mercy")
	}
}

func TestCartaPuntosYNombresV2(t *testing.T) {
	cases := []struct {
		c      Card
		pts    int
		draw   int
		label  string
		name   string
		isWild bool
	}{
		{Card{Kind: KindNumber, Color: Red, Number: 0}, 0, 0, "0", "Rojo 0", false},
		{Card{Kind: KindNumber, Color: Red, Number: 9}, 9, 0, "9", "Rojo 9", false},
		{Card{Kind: KindSkip, Color: Red}, 20, 0, "SALTO", "Rojo Salto", false},
		{Card{Kind: KindReverse, Color: Red}, 20, 0, "REVERSA", "Rojo Reversa", false},
		{Card{Kind: KindDraw2, Color: Red}, 20, 2, "+2", "Rojo +2", false},
		{Card{Kind: KindDraw4, Color: Red}, 20, 4, "+4", "Rojo +4", false},
		{Card{Kind: KindSkipAll, Color: Red}, 20, 0, "TODOS", "Rojo Salta a todos", false},
		{Card{Kind: KindDiscardAll, Color: Red}, 20, 0, "DESCARTE", "Rojo Descartar todo", false},
		{Card{Kind: KindWild}, 50, 0, "COMODIN", "Comodin", true},
		{Card{Kind: KindWildDraw4}, 50, 4, "+4", "Comodin +4", true},
		{Card{Kind: KindReverseDraw4}, 50, 4, "R+4", "Comodin Reversa +4", true},
		{Card{Kind: KindDraw6}, 50, 6, "+6", "Comodin +6", true},
		{Card{Kind: KindReverseDraw8}, 50, 8, "R+8", "Comodin Reversa +8", true},
		{Card{Kind: KindNumber, Color: Red, Number: 10}, 10, 0, "10", "Rojo 10", false},
		{Card{Kind: KindDraw10}, 50, 10, "+10", "Comodin +10", true},
		{Card{Kind: KindColorRoulette}, 50, 0, "RULETA", "Comodin Ruleta de color", true},
		{Card{Kind: "rara"}, 0, 0, "?", "Sin color Desconocida", false},
	}
	for _, tc := range cases {
		c := tc.c
		if c.Points() != tc.pts || c.DrawValue() != tc.draw || c.Label() != tc.label || c.Name() != tc.name || c.IsWild() != tc.isWild {
			t.Errorf("%+v: pts=%d draw=%d label=%q name=%q wild=%v", c, c.Points(), c.DrawValue(), c.Label(), c.Name(), c.IsWild())
		}
	}
}

func TestNewGameOpciones(t *testing.T) {
	g, evs, err := NewGame(botInits(3), Options{Mode: ModeClassic, OutOfTurnPenalty: true, TimerMinutes: 15, NowMs: 5000}, newRNG())
	if err != nil {
		t.Fatal(err)
	}
	if g.Mode != ModeClassic || g.GameMode() != ModeClassic || g.MercyLimit() != 0 || !g.OutOfTurnPenalty {
		t.Fatalf("modo/opciones: %s %v", g.Mode, g.OutOfTurnPenalty)
	}
	if g.Clock != (Clock{Enabled: true, RemainingMs: 15 * 60000, RefMs: 5000}) {
		t.Fatalf("reloj inicial: %+v", g.Clock)
	}
	if g.RemainingMs(5000) != 900000 || g.Paused(5000) {
		t.Fatalf("RemainingMs inicial %d", g.RemainingMs(5000))
	}
	if totalCards(g) != 108 || g.NextCardID != 109 {
		t.Fatalf("classic: %d cartas, next_id %d", totalCards(g), g.NextCardID)
	}
	if !hasEvent(evs, EvStart, "modo Clasico") || g.Top().Kind != KindNumber {
		t.Fatalf("inicio: %+v", evs)
	}
	checkUniqueIDs(t, g)

	g, evs, err = NewGame(botInits(2), Options{Mode: ModeNoMercy, TimerMinutes: 0, NowMs: 7}, newRNG())
	if err != nil || g.Clock.Enabled || g.RemainingMs(100) != -1 || g.MercyLimit() != 30 || g.OutOfTurnPenalty {
		t.Fatalf("no_mercy sin reloj: %v %+v", err, g.Clock)
	}
	if !hasEvent(evs, EvStart, "modo Extremo") {
		t.Fatalf("inicio: %+v", evs)
	}
	if _, _, err := NewGame(botInits(2), Options{Mode: "turbo"}, newRNG()); err != ErrInvalidMode {
		t.Fatalf("modo invalido: %v", err)
	}
	if _, _, err := NewGame(botInits(2), Options{TimerMinutes: -5}, newRNG()); err != nil {
		t.Fatal(err)
	}
}

// ---------- Modo classic ----------

func TestClassicStackLibre(t *testing.T) {
	b := newCB()
	d2a, wd4, d2b := b.act(KindDraw2, Red), b.wild(KindWildDraw4), b.act(KindDraw2, Blue)
	g := mkClassic([][]Card{
		{d2a, b.num(Red, 1)},
		{wd4, b.num(Red, 2)},
		{d2b, b.num(Red, 3)},
	}, b.num(Red, 5), b.many(20, Green, 9))
	mustApply(t, g, 0, play(d2a.ID))
	if g.PendingDraw != 2 || g.StackMin != 0 {
		t.Fatalf("+2: pending=%d min=%d", g.PendingDraw, g.StackMin)
	}
	// +4 comodin sobre +2: legal, pasa por choose_color.
	mustApply(t, g, 1, play(wd4.ID))
	if g.Phase != PhaseChooseColor || g.Actor() != 1 || g.PendingDraw != 6 || g.StackMin != 0 {
		t.Fatalf("+4 sobre +2: phase=%s actor=%d pending=%d", g.Phase, g.Actor(), g.PendingDraw)
	}
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Yellow})
	// +2 sobre +4: legal en classic aunque el color no coincida.
	if !g.CanPlay(2, d2b) || g.CanPlay(2, g.Players[2].Hand[1]) {
		t.Fatal("classic: +2 sobre +4 debe ser legal y un numero no")
	}
	mustFail(t, g, 2, play(g.Players[2].Hand[1].ID), ErrIllegalMove)
	mustApply(t, g, 2, play(d2b.ID))
	if g.PendingDraw != 8 || g.Turn != 0 || g.CurrentColor != Blue {
		t.Fatalf("+2 sobre +4: pending=%d turn=%d color=%s", g.PendingDraw, g.Turn, g.CurrentColor)
	}
	// Aceptar el acumulado: roba todo y pierde el turno.
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if len(g.Players[0].Hand) != 9 || g.Turn != 1 || g.PendingDraw != 0 || g.StackMin != 0 {
		t.Fatalf("aceptar: hand=%d turn=%d pending=%d", len(g.Players[0].Hand), g.Turn, g.PendingDraw)
	}
	if !hasEvent(evs, EvStackTaken, "Ana se lleva +8 y pierde el turno") {
		t.Fatalf("eventos: %+v", evs)
	}
}

func TestClassicMasCuatroSobreMasDosConBot(t *testing.T) {
	b := newCB()
	wd4, d2 := b.wild(KindWildDraw4), b.act(KindDraw2, Green)
	g := mkClassic([][]Card{{wd4, d2, b.num(Red, 1)}, {b.num(Red, 2)}}, b.wild(KindWildDraw4), b.many(5, Green, 9))
	g.PendingDraw = 4
	g.Players[0].IsBot = true
	// El bot apila la carta de robo legal de menor valor: el +2 sobre el +4.
	if _, a, ok := BotNext(g, newRNG()); !ok || a.Type != ActPlay || a.CardID != d2.ID {
		t.Fatalf("bot classic con acumulado: %+v", a)
	}
	if p := g.PlayableIDs(0); len(p) != 2 || !p[wd4.ID] || !p[d2.ID] {
		t.Fatalf("PlayableIDs: %v", p)
	}
}

func TestClassicSinPiedad(t *testing.T) {
	b := newCB()
	g := mkClassic([][]Card{b.many(40, Blue, 3), {b.num(Red, 1)}, {b.num(Red, 2)}}, b.act(KindDraw2, Red), b.many(20, Green, 9))
	g.PendingDraw = 10
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if g.Players[0].Eliminated || len(g.Players[0].Hand) != 50 || g.Turn != 1 {
		t.Fatalf("classic no elimina: elim=%v hand=%d", g.Players[0].Eliminated, len(g.Players[0].Hand))
	}
	if hasEvent(evs, EvEliminated, "") {
		t.Fatalf("no debia haber eliminacion: %+v", evs)
	}
	if g.MercyLimit() != 0 {
		t.Fatal("MercyLimit classic debe ser 0")
	}
	// Acusacion con muchas cartas tampoco elimina.
	g.Players[2].Hand = b.many(45, Blue, 4)
	g.Players[1].Hand = []Card{b.num(Red, 7)}
	g.Players[1].Vulnerable = true
	mustApply(t, g, 2, Action{Type: ActAccuse, Target: 1})
	if g.Players[1].Eliminated || len(g.Players[1].Hand) != 3 {
		t.Fatal("acusacion en classic")
	}
}

func TestClassicSieteYCeroSinEfecto(t *testing.T) {
	b := newCB()
	r7, r0 := b.num(Red, 7), b.num(Red, 0)
	ana := []Card{r7, b.num(Blue, 1), b.num(Blue, 2)}
	beto := []Card{b.num(Green, 1), b.num(Green, 2)}
	caro := []Card{r0, b.num(Yellow, 1), b.num(Yellow, 2)}
	g := mkClassic([][]Card{ana, beto, caro}, b.num(Red, 5), nil)
	evs := mustApply(t, g, 0, play(r7.ID))
	if g.Phase != PhasePlay || g.Turn != 1 || hasEvent(evs, EvSwap, "") {
		t.Fatalf("7 en classic: phase=%s turn=%d", g.Phase, g.Turn)
	}
	g.Turn = 2
	evs = mustApply(t, g, 2, play(r0.ID))
	if hasEvent(evs, EvRotate, "") || g.Turn != 0 {
		t.Fatalf("0 en classic: turn=%d evs=%+v", g.Turn, evs)
	}
	if !sameIDs(g.Players[0].Hand, ana[1:]) || !sameIDs(g.Players[1].Hand, beto) || !sameIDs(g.Players[2].Hand, caro[1:]) {
		t.Fatal("el 0 no debe rotar manos en classic")
	}
}

func TestClassicRoboUnaCarta(t *testing.T) {
	b := newCB()
	r3 := b.num(Red, 3)
	// Tope del mazo = ultimo: una carta no jugable.
	g := mkClassic([][]Card{{b.num(Blue, 1), r3}, {b.num(Green, 1)}, {b.num(Green, 2)}}, b.num(Yellow, 5), []Card{b.num(Yellow, 2), b.num(Green, 8)})
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if len(g.Players[0].Hand) != 3 || !g.DrewThisTurn || g.Turn != 0 || len(g.DrawPile) != 1 {
		t.Fatalf("robo de una: hand=%d drew=%v turn=%d", len(g.Players[0].Hand), g.DrewThisTurn, g.Turn)
	}
	if !hasEvent(evs, EvDraw, "Ana robo 1 carta") {
		t.Fatalf("eventos: %+v", evs)
	}
	if g.LastDraw != nil || g.Clock.PausedUntilMs != 0 {
		t.Fatal("robar 1 carta no debe pausar")
	}
	mustFail(t, g, 0, Action{Type: ActDraw}, ErrWrongPhase)
	mustFail(t, g, 0, play(r3.ID), ErrIllegalMove)
	mustApply(t, g, 0, Action{Type: ActPass})
	if g.Turn != 1 || g.DrewThisTurn {
		t.Fatalf("pasar: turn=%d", g.Turn)
	}
	// Tras robar puede jugar cualquier carta legal de la mano (no solo la robada).
	b2 := newCB()
	y1 := b2.num(Yellow, 1)
	g = mkClassic([][]Card{{y1, b2.num(Blue, 1)}, {b2.num(Green, 1)}}, b2.num(Yellow, 5), []Card{b2.num(Yellow, 8)})
	mustApply(t, g, 0, Action{Type: ActDraw})
	mustApply(t, g, 0, play(y1.ID))
	if g.Turn != 1 {
		t.Fatalf("turn=%d", g.Turn)
	}
	// Sin cartas para robar: pasa el turno.
	g = mkClassic([][]Card{{b2.num(Blue, 1)}, {b2.num(Green, 1)}}, b2.num(Yellow, 5), nil)
	evs = mustApply(t, g, 0, Action{Type: ActDraw})
	if g.Turn != 1 || g.DrewThisTurn || !hasEvent(evs, EvPass, "no pudo robar") {
		t.Fatalf("sin cartas: turn=%d evs=%+v", g.Turn, evs)
	}
}

func TestClassicComodinYReversa(t *testing.T) {
	b := newCB()
	w, rv := b.wild(KindWild), b.act(KindReverse, Blue)
	g := mkClassic([][]Card{{w, rv, b.num(Red, 1)}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(w.ID))
	if g.Phase != PhaseChooseColor || g.Actor() != 0 || g.PendingDraw != 0 {
		t.Fatalf("comodin: phase=%s", g.Phase)
	}
	mustApply(t, g, 0, Action{Type: ActChooseColor, Color: Blue})
	if g.Turn != 1 || g.CurrentColor != Blue {
		t.Fatalf("turn=%d color=%s", g.Turn, g.CurrentColor)
	}
	g.Turn = 0
	mustApply(t, g, 0, play(rv.ID))
	if g.Turn != 0 || g.Direction != -1 {
		t.Fatalf("reversa con 2 vivos = salto: turn=%d", g.Turn)
	}
	// Ultima carta comodin: no se puede jugar (no se gana con una especial).
	g.Players[0].Hand = []Card{b.wild(KindWildDraw4)}
	mustFail(t, g, 0, play(g.Players[0].Hand[0].ID), ErrIllegalMove)
	// Con un numero como ultima carta si se gana.
	last := b.num(Blue, 4)
	g.Players[0].Hand = []Card{last}
	mustApply(t, g, 0, play(last.ID))
	if g.Phase != PhaseFinished || g.Winner != 0 || g.EndReason != EndEmptyHand || !reflect.DeepEqual(g.Winners, []int{0}) {
		t.Fatalf("fin: phase=%s winner=%d end=%s winners=%v", g.Phase, g.Winner, g.EndReason, g.Winners)
	}
}

// ---------- Modo no_mercy ----------

func TestNoMercyPiedadTreinta(t *testing.T) {
	b := newCB()
	// 28 + 1 = 29: no elimina (robo obligatorio que encuentra jugable).
	g := mkGame([][]Card{b.many(28, Blue, 3), {b.num(Red, 1)}, {b.num(Red, 2)}}, b.num(Red, 5), []Card{b.num(Red, 4)})
	g.Mode = ModeNoMercy
	mustApply(t, g, 0, Action{Type: ActDraw})
	if g.Players[0].Eliminated || len(g.Players[0].Hand) != 29 || !g.DrewThisTurn {
		t.Fatalf("29 cartas no debe eliminar: elim=%v hand=%d", g.Players[0].Eliminated, len(g.Players[0].Hand))
	}
	// 29 + 1 = 30: elimina.
	g = mkGame([][]Card{b.many(29, Blue, 3), {b.num(Red, 1)}, {b.num(Red, 2)}}, b.num(Red, 5), []Card{b.num(Red, 4)})
	g.Mode = ModeNoMercy
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if !g.Players[0].Eliminated || !hasEvent(evs, EvEliminated, "(30 cartas)") {
		t.Fatalf("30 cartas debe eliminar: %+v", evs)
	}
	if g.MercyLimit() != MercyLimitNoMercy {
		t.Fatal("MercyLimit no_mercy")
	}
}

func TestNoMercyStackEstricto(t *testing.T) {
	b := newCB()
	d2, d4 := b.act(KindDraw2, Red), b.act(KindDraw4, Red)
	g := mkGame([][]Card{{d2, d4}, {b.num(Red, 2)}}, b.act(KindDraw4, Blue), nil)
	g.Mode = ModeNoMercy
	g.PendingDraw, g.StackMin = 4, 4
	mustFail(t, g, 0, play(d2.ID), ErrIllegalMove)
	mustApply(t, g, 0, play(d4.ID))
	if g.PendingDraw != 8 || g.StackMin != 4 {
		t.Fatalf("pending=%d min=%d", g.PendingDraw, g.StackMin)
	}
}

func TestNoMercyRuletaLlegaATreinta(t *testing.T) {
	b := newCB()
	cr := b.wild(KindColorRoulette)
	// Beto tiene 27; el mazo solo tiene verdes y elige amarillo: al revelar
	// la tercera llega a 30 y queda eliminado (se corta la ruleta).
	g := mkGame([][]Card{{cr, b.num(Red, 1)}, b.many(27, Blue, 3), {b.num(Red, 2)}}, b.num(Red, 5), b.many(10, Green, 9))
	g.Mode = ModeNoMercy
	mustApply(t, g, 0, play(cr.ID))
	evs := mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Yellow})
	if !g.Players[1].Eliminated || !hasEvent(evs, EvRoulette, "revela 3 cartas") || !hasEvent(evs, EvEliminated, "(30 cartas)") {
		t.Fatalf("ruleta a 30: elim=%v evs=%+v", g.Players[1].Eliminated, evs)
	}
	if g.Turn != 2 || g.Phase != PhasePlay || len(g.DrawPile) != 7+30 {
		t.Fatalf("turn=%d phase=%s draw=%d", g.Turn, g.Phase, len(g.DrawPile))
	}
	// La animacion se pausa por las 3 cartas reveladas y la eliminacion.
	if g.LastDraw == nil || g.LastDraw.Seat != 1 || g.LastDraw.Count != 3 || g.LastDraw.UntilMs != 3*350 || g.Clock.PausedUntilMs != 3*350+ElimPauseMs {
		t.Fatalf("LastDraw: %+v pausa=%d", g.LastDraw, g.Clock.PausedUntilMs)
	}
}

func TestEstadoViejoSinModo(t *testing.T) {
	var g Game
	if err := json.Unmarshal([]byte(`{"players":[{"seat":0,"name":"Ana","hand":[]},{"seat":1,"name":"Beto","hand":[]}],"draw":[],"discard":[],"color":"red","turn":0,"dir":1,"phase":"play","roulette":-1,"winner":-1,"next_id":165}`), &g); err != nil {
		t.Fatal(err)
	}
	if g.Mode != "" || g.GameMode() != ModeNoMercy || g.MercyLimit() != 30 || g.OutOfTurnPenalty || g.Clock.Enabled || g.RemainingMs(1) != -1 {
		t.Fatalf("estado viejo: mode=%q GameMode=%s", g.Mode, g.GameMode())
	}
}

// ---------- Castigo por precoz ----------

func TestPrecozCastigo(t *testing.T) {
	b := newCB()
	bc := b.num(Green, 1) // ilegal o legal da igual: nunca se juega
	g := mkGame([][]Card{{b.num(Red, 1), b.num(Red, 2)}, {bc, b.num(Blue, 4)}, {b.num(Red, 3)}}, b.num(Red, 5), b.many(10, Yellow, 9))
	g.OutOfTurnPenalty = true
	g.Players[1].CalledLast = true
	before := g.Clone()
	evs, err := g.Apply(1, play(bc.ID), newRNG())
	if err != nil {
		t.Fatalf("castigo debe devolver nil: %v", err)
	}
	p := g.Players[1]
	if len(p.Hand) != 4 || g.handIndex(1, bc.ID) < 0 || p.CalledLast {
		t.Fatalf("carta devuelta y +2: hand=%d", len(p.Hand))
	}
	if len(evs) != 1 || evs[0].Type != EvOutOfTurn || evs[0].Seat != 1 || evs[0].Text != "Beto tiro fuera de turno! Carta devuelta y +2 cartas de castigo" {
		t.Fatalf("evento: %+v", evs)
	}
	if g.Turn != before.Turn || g.Phase != before.Phase || g.Top().ID != before.Top().ID || len(g.Discard) != 1 ||
		g.CurrentColor != before.CurrentColor || g.Direction != before.Direction || g.DrewThisTurn != before.DrewThisTurn {
		t.Fatal("el castigo no debe cambiar el estado del turno")
	}
	if len(g.DrawPile) != 8 || totalCards(g) != totalCards(before) {
		t.Fatalf("mazo=%d", len(g.DrawPile))
	}
	if g.LastDraw == nil || *g.LastDraw != (DrawInfo{Seat: 1, Count: 2, StartMs: 0, UntilMs: 700}) {
		t.Fatalf("LastDraw: %+v", g.LastDraw)
	}
	// Tambien en fases especiales: el que jugo la ruleta, mientras la victima elige.
	cr := b.wild(KindColorRoulette)
	g = mkGame([][]Card{{cr, b.num(Red, 1), b.num(Red, 2)}, {b.num(Blue, 1)}, {b.num(Red, 3)}}, b.num(Red, 5), b.many(10, Yellow, 9))
	g.OutOfTurnPenalty = true
	mustApply(t, g, 0, play(cr.ID))
	evs = mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	if !hasEvent(evs, EvOutOfTurn, "Ana tiro fuera de turno!") || g.Phase != PhaseRoulette || g.Actor() != 1 || len(g.Players[0].Hand) != 4 {
		t.Fatalf("precoz en ruleta: phase=%s evs=%+v", g.Phase, evs)
	}
	// El actor en choose_color no es "fuera de turno": fase equivocada.
	w := b.wild(KindDraw6)
	g = mkGame([][]Card{{w, b.num(Red, 1)}, {b.num(Blue, 1)}}, b.num(Red, 5), nil)
	g.OutOfTurnPenalty = true
	mustApply(t, g, 0, play(w.ID))
	mustFail(t, g, 0, play(g.Players[0].Hand[0].ID), ErrWrongPhase)
}

func TestPrecozEliminaEnNoMercy(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Red, 1)}, b.many(28, Blue, 3), {b.num(Red, 3)}}, b.num(Red, 5), b.many(10, Yellow, 9))
	g.Mode = ModeNoMercy
	g.OutOfTurnPenalty = true
	evs := mustApply(t, g, 1, play(g.Players[1].Hand[0].ID))
	if !g.Players[1].Eliminated || len(g.Players[1].Hand) != 0 {
		t.Fatal("con 28 + 2 debe quedar eliminado")
	}
	if !hasEvent(evs, EvOutOfTurn, "Beto tiro fuera de turno! Carta devuelta y +2 cartas de castigo") || !hasEvent(evs, EvEliminated, "Beto quedo ELIMINADO por la regla de Piedad (30 cartas)") {
		t.Fatalf("eventos: %+v", evs)
	}
	if g.Turn != 0 || g.Phase != PhasePlay || g.AliveCount() != 2 || totalCards(g) != 1+28+1+1+10 {
		t.Fatalf("turno no cambia: turn=%d phase=%s", g.Turn, g.Phase)
	}
	// Con 2 jugadores el otro gana.
	g = mkGame([][]Card{{b.num(Red, 1)}, b.many(28, Blue, 3)}, b.num(Red, 5), b.many(10, Yellow, 9))
	g.OutOfTurnPenalty = true
	evs = mustApply(t, g, 1, play(g.Players[1].Hand[0].ID))
	if g.Phase != PhaseFinished || g.Winner != 0 || g.EndReason != EndLastAlive || !reflect.DeepEqual(g.Winners, []int{0}) || !hasEvent(evs, EvWin, "Ana gana la partida") {
		t.Fatalf("fin: phase=%s winner=%d end=%s evs=%+v", g.Phase, g.Winner, g.EndReason, evs)
	}
}

func TestPrecozClassicNoElimina(t *testing.T) {
	b := newCB()
	g := mkClassic([][]Card{{b.num(Red, 1)}, b.many(40, Blue, 3)}, b.num(Red, 5), b.many(10, Yellow, 9))
	g.OutOfTurnPenalty = true
	mustApply(t, g, 1, play(g.Players[1].Hand[0].ID))
	if g.Players[1].Eliminated || len(g.Players[1].Hand) != 42 || g.Phase != PhasePlay {
		t.Fatalf("classic: elim=%v hand=%d", g.Players[1].Eliminated, len(g.Players[1].Hand))
	}
}

func TestPrecozErrores(t *testing.T) {
	b := newCB()
	ana, beto := b.num(Red, 1), b.num(Green, 1)
	g := mkGame([][]Card{{ana, b.num(Red, 2)}, {beto, b.num(Blue, 4)}, {}}, b.num(Red, 5), b.many(10, Yellow, 9))
	g.Players[2].Eliminated = true
	// Opcion apagada: no es tu turno, sin mutar.
	mustFail(t, g, 1, play(beto.ID), ErrNotYourTurn)
	// Carta ajena: siempre ErrCardNotOwned.
	mustFail(t, g, 1, play(ana.ID), ErrCardNotOwned)
	g.OutOfTurnPenalty = true
	mustFail(t, g, 1, play(ana.ID), ErrCardNotOwned)
	mustFail(t, g, 1, play(99999), ErrCardNotOwned)
	// Eliminado y desconocido.
	mustFail(t, g, 2, play(beto.ID), ErrEliminated)
	mustFail(t, g, 9, play(beto.ID), ErrUnknownSeat)
	// Otras acciones de turno fuera de turno siguen siendo ErrNotYourTurn.
	mustFail(t, g, 1, Action{Type: ActDraw}, ErrNotYourTurn)
	// Partida terminada.
	g.Phase, g.Winner = PhaseFinished, 0
	mustFail(t, g, 1, play(beto.ID), ErrGameOver)
	// Los bots nunca tiran fuera de turno.
	g = mkGame([][]Card{{b.num(Red, 1), b.num(Red, 2), b.num(Red, 3)}, {b.num(Red, 4), b.num(Red, 6), b.num(Red, 7)}}, b.num(Red, 5), nil)
	g.OutOfTurnPenalty = true
	g.Players[1].IsBot = true
	if _, _, ok := BotNext(g, newRNG()); ok {
		t.Fatal("el bot no debe actuar fuera de turno")
	}
}

// ---------- Reloj ----------

func TestTickDescuenta(t *testing.T) {
	b := newCB()
	g := withClock(mkGame([][]Card{{b.num(Red, 1)}, {b.num(Red, 2)}}, b.num(Red, 5), nil), 60000, 1000)
	if evs := g.Tick(6000); evs != nil || g.Clock.RemainingMs != 55000 || g.Clock.RefMs != 6000 {
		t.Fatalf("tick: %+v", g.Clock)
	}
	// now menor que RefMs: no suma tiempo ni retrocede la referencia.
	g.Tick(3000)
	if g.Clock.RemainingMs != 55000 || g.Clock.RefMs != 6000 {
		t.Fatalf("tick hacia atras: %+v", g.Clock)
	}
	// Durante la pausa no descuenta.
	g.Clock.PausedUntilMs = 10000
	if !g.Paused(8000) || g.Paused(10000) {
		t.Fatal("Paused incorrecto")
	}
	g.Tick(8000)
	if g.Clock.RemainingMs != 55000 || g.Clock.RefMs != 8000 {
		t.Fatalf("tick en pausa: %+v", g.Clock)
	}
	// Pausa parcial: solo descuenta lo que queda fuera (12000 - 10000).
	if g.RemainingMs(12000) != 53000 {
		t.Fatalf("RemainingMs parcial %d", g.RemainingMs(12000))
	}
	g.Tick(12000)
	if g.Clock.RemainingMs != 53000 || g.Clock.RefMs != 12000 {
		t.Fatalf("tick parcial: %+v", g.Clock)
	}
	// RemainingMs no muta y nunca es negativo.
	before := toJSON(t, g)
	if g.RemainingMs(20000) != 45000 || g.RemainingMs(1<<50) != 0 || g.RemainingMs(0) != 53000 {
		t.Fatal("RemainingMs")
	}
	if toJSON(t, g) != before {
		t.Fatal("RemainingMs muto el estado")
	}
}

func TestTickSinRelojYTerminada(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Red, 1)}, {b.num(Red, 2)}}, b.num(Red, 5), nil)
	if evs := g.Tick(1 << 50); evs != nil || g.Clock.Enabled || g.Clock.RemainingMs != 0 || g.Phase != PhasePlay || g.RemainingMs(1<<50) != -1 {
		t.Fatalf("sin reloj: %+v", g.Clock)
	}
	// Sin reloj solo avanza la referencia (para las pausas de animacion).
	if g.Clock.RefMs != 1<<50 {
		t.Fatalf("RefMs %d", g.Clock.RefMs)
	}
	// Partida terminada: no hace nada.
	g = withClock(mkGame([][]Card{{b.num(Red, 1)}, {b.num(Red, 2)}}, b.num(Red, 5), nil), 5000, 1000)
	g.Phase, g.Winner = PhaseFinished, 1
	before := toJSON(t, g)
	if evs := g.Tick(100000); evs != nil || toJSON(t, g) != before || g.RemainingMs(100000) != 5000 {
		t.Fatal("Tick en partida terminada no debe hacer nada")
	}
}

func TestPausaPorRobo(t *testing.T) {
	b := newCB()
	// Acumulado de +8: 8 * 350 = 2800 ms.
	g := withClock(mkGame([][]Card{{b.num(Blue, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.act(KindDraw4, Red), b.many(40, Green, 9)), 60000, 1000)
	g.PendingDraw, g.StackMin = 8, 4
	mustApply(t, g, 0, Action{Type: ActDraw})
	if g.Clock.PausedUntilMs != 3800 || g.LastDraw == nil || *g.LastDraw != (DrawInfo{Seat: 0, Count: 8, StartMs: 1000, UntilMs: 3800}) {
		t.Fatalf("pausa +8: %+v %+v", g.Clock, g.LastDraw)
	}
	if !g.Paused(3000) || g.RemainingMs(3800) != 60000 || g.RemainingMs(4800) != 59000 {
		t.Fatal("el reloj debia estar congelado durante la animacion")
	}
	// Pausa encadenada: la siguiente empieza donde termina la anterior.
	g.Tick(2000)
	g.PendingDraw, g.StackMin = 4, 4
	mustApply(t, g, 1, Action{Type: ActDraw})
	if g.Clock.PausedUntilMs != 3800+1400 || *g.LastDraw != (DrawInfo{Seat: 1, Count: 4, StartMs: 3800, UntilMs: 5200}) {
		t.Fatalf("pausa encadenada: %+v %+v", g.Clock, g.LastDraw)
	}
	if g.Clock.RemainingMs != 60000 {
		t.Fatalf("no debia descontar dentro de la pausa: %d", g.Clock.RemainingMs)
	}
	// Tras la pausa, una nueva empieza en RefMs.
	g.Tick(9000)
	if g.Clock.RemainingMs != 60000-3800 {
		t.Fatalf("descuento tras pausa: %d", g.Clock.RemainingMs)
	}
	// Tope: +20 -> 6000 ms.
	g.PendingDraw, g.StackMin = 20, 10
	mustApply(t, g, 2, Action{Type: ActDraw})
	if g.Clock.PausedUntilMs != 9000+MaxDrawPauseMs || g.LastDraw.Count != 20 || g.LastDraw.StartMs != 9000 {
		t.Fatalf("tope de pausa: %+v %+v", g.Clock, g.LastDraw)
	}
	// Acciones sin robo multiple no tocan la pausa ni LastDraw.
	last := *g.LastDraw
	g.Players[0].Hand = []Card{b.num(Red, 3), b.num(Red, 4)}
	g.Turn = 0
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	if g.Clock.PausedUntilMs != 15000 || *g.LastDraw != last {
		t.Fatal("jugar una carta no debe pausar")
	}
	// Sin reloj la pausa igual se calcula (la animacion existe).
	g2 := mkGame([][]Card{{b.num(Blue, 1)}, {b.num(Blue, 2)}}, b.act(KindDraw2, Red), b.many(10, Green, 9))
	g2.PendingDraw, g2.StackMin = 2, 2
	mustApply(t, g2, 0, Action{Type: ActDraw})
	if g2.Clock.PausedUntilMs != 700 || g2.LastDraw == nil || g2.LastDraw.Count != 2 || g2.Clock.Enabled {
		t.Fatalf("sin reloj: %+v %+v", g2.Clock, g2.LastDraw)
	}
}

func TestPausaRoboObligatorioYAcusacion(t *testing.T) {
	b := newCB()
	// no_mercy: robo hasta jugable de 3 cartas -> 1050 ms.
	g := withClock(mkGame([][]Card{{b.num(Blue, 1)}, {b.num(Green, 1), b.num(Green, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), []Card{b.num(Red, 3), b.num(Green, 7), b.num(Yellow, 8)}), 60000, 500)
	mustApply(t, g, 0, Action{Type: ActDraw})
	if g.Clock.PausedUntilMs != 500+1050 || g.LastDraw.Count != 3 {
		t.Fatalf("robo obligatorio: %+v %+v", g.Clock, g.LastDraw)
	}
	// Acusacion: 2 cartas a la victima.
	g.Players[2].Hand = []Card{b.num(Blue, 3)}
	g.Players[2].Vulnerable = true
	g.DrawPile = b.many(5, Yellow, 9)
	mustApply(t, g, 1, Action{Type: ActAccuse, Target: 2})
	if *g.LastDraw != (DrawInfo{Seat: 2, Count: 2, StartMs: 1550, UntilMs: 2250}) {
		t.Fatalf("acusacion: %+v", g.LastDraw)
	}
}

func TestFinPorTiempoGanadorUnico(t *testing.T) {
	b := newCB()
	g := withClock(mkGame([][]Card{
		{b.num(Red, 1), b.num(Red, 2), b.num(Red, 3)},
		{b.num(Red, 9), b.wild(KindDraw10)},
		{b.num(Red, 4), b.num(Red, 5), b.num(Red, 6)},
		{},
	}, b.num(Red, 5), nil), 10000, 1000)
	g.Players[3].Eliminated = true
	g.PendingDraw, g.StackMin = 4, 4
	if evs := g.Tick(5000); evs != nil || g.Phase == PhaseFinished {
		t.Fatal("todavia queda tiempo")
	}
	evs := g.Tick(12000)
	if g.Phase != PhaseFinished || g.Winner != 1 || !reflect.DeepEqual(g.Winners, []int{1}) || g.EndReason != EndTimeUp {
		t.Fatalf("fin por tiempo: phase=%s winner=%d winners=%v end=%s", g.Phase, g.Winner, g.Winners, g.EndReason)
	}
	if len(evs) != 2 || evs[0] != (Event{Type: EvTimeUp, Seat: NoSeat, Text: "Se acabo el tiempo"}) || evs[1] != (Event{Type: EvWin, Seat: 1, Text: "Beto gana por tiempo"}) {
		t.Fatalf("eventos: %+v", evs)
	}
	if g.Clock.RemainingMs != 0 || g.RemainingMs(99999) != 0 || g.PendingDraw != 0 || g.StackMin != 0 || g.Actor() != NoSeat {
		t.Fatalf("estado final: %+v", g.Clock)
	}
	mustFail(t, g, 1, Action{Type: ActDraw}, ErrGameOver)
	if g.Tick(50000) != nil {
		t.Fatal("Tick tras el fin no debe emitir")
	}
}

func TestFinPorTiempoDesempatePorPuntos(t *testing.T) {
	b := newCB()
	// Ana y Caro con 2 cartas; Ana suma 9+50, Caro 9+20: gana Caro.
	// Beto (eliminado) con 0 cartas no cuenta.
	g := withClock(mkGame([][]Card{
		{b.num(Red, 9), b.wild(KindDraw6)},
		{},
		{b.num(Red, 9), b.act(KindSkip, Blue)},
		{b.num(Red, 1), b.num(Red, 2), b.num(Red, 3)},
	}, b.num(Red, 5), nil), 1000, 0)
	g.Players[1].Eliminated = true
	evs := g.Tick(1000)
	if g.Winner != 2 || !reflect.DeepEqual(g.Winners, []int{2}) || !hasEvent(evs, EvWin, "Caro gana por tiempo") {
		t.Fatalf("desempate por puntos: winner=%d winners=%v evs=%+v", g.Winner, g.Winners, evs)
	}
}

func TestFinPorTiempoEmpate(t *testing.T) {
	b := newCB()
	g := withClock(mkGame([][]Card{
		{b.num(Red, 9), b.act(KindSkip, Red)},
		{b.num(Blue, 9), b.act(KindReverse, Green)},
		{b.num(Red, 1), b.num(Red, 2), b.num(Red, 3)},
		{b.num(Green, 9), b.act(KindDraw2, Yellow)},
	}, b.num(Red, 5), nil), 500, 0)
	g.Clock.PausedUntilMs = 2000
	if evs := g.Tick(2400); evs != nil {
		t.Fatal("con la pausa todavia quedan 100 ms")
	}
	evs := g.Tick(2600)
	if g.Winner != 0 || !reflect.DeepEqual(g.Winners, []int{0, 1, 3}) || g.EndReason != EndTimeUp {
		t.Fatalf("empate: winner=%d winners=%v", g.Winner, g.Winners)
	}
	if !hasEvent(evs, EvWin, "Ana, Beto y Dani empatan la partida") {
		t.Fatalf("eventos: %+v", evs)
	}
	g = withClock(mkGame([][]Card{{b.num(Red, 4)}, {b.num(Blue, 4)}}, b.num(Red, 5), nil), 500, 0)
	if evs := g.Tick(600); !hasEvent(evs, EvWin, "Ana y Beto empatan la partida") || len(g.Winners) != 2 {
		t.Fatalf("empate de 2: %+v", evs)
	}
}

func TestFinalesNormalesRazon(t *testing.T) {
	b := newCB()
	r1 := b.num(Red, 1)
	g := mkGame([][]Card{{r1}, {b.num(Red, 2)}}, b.num(Red, 5), nil)
	g.Players[0].CalledLast = true
	evs := mustApply(t, g, 0, play(r1.ID))
	if g.EndReason != EndEmptyHand || !reflect.DeepEqual(g.Winners, []int{0}) || !hasEvent(evs, EvWin, "Ana gana la partida") {
		t.Fatalf("mano vacia: end=%s winners=%v", g.EndReason, g.Winners)
	}
	g = mkGame([][]Card{b.many(29, Blue, 3), {b.num(Red, 1), b.num(Red, 2)}}, b.num(Red, 5), []Card{b.num(Green, 4)})
	mustApply(t, g, 0, Action{Type: ActDraw})
	if g.EndReason != EndLastAlive || !reflect.DeepEqual(g.Winners, []int{1}) {
		t.Fatalf("ultimo vivo: end=%s winners=%v", g.EndReason, g.Winners)
	}
}

// ---------- JSON y Clone ----------

func TestJSONRoundTripV2(t *testing.T) {
	for _, mode := range []Mode{ModeClassic, ModeNoMercy} {
		rng := rand.New(rand.NewPCG(77, 78))
		now := int64(1_700_000_000_000)
		g, _, err := NewGame(botInits(4), Options{Mode: mode, OutOfTurnPenalty: true, TimerMinutes: 10, NowMs: now}, rng)
		if err != nil {
			t.Fatal(err)
		}
		// Avanzar hasta tener una pausa registrada (o 300 acciones).
		for i := 0; i < 300 && g.Phase != PhaseFinished && g.LastDraw == nil; i++ {
			now += 1500
			g.Tick(now)
			seat, a, _ := BotNext(g, rng)
			if _, err := g.Apply(seat, a, rng); err != nil {
				t.Fatal(err)
			}
		}
		if g.LastDraw == nil || g.Phase == PhaseFinished {
			t.Fatalf("%s: la semilla no produjo un robo multiple", mode)
		}
		data, err := json.Marshal(g)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{`"mode":"` + string(mode) + `"`, `"oot":true`, `"clock":{"on":true`, `"last_draw":{"seat":`} {
			if !strings.Contains(string(data), k) {
				t.Fatalf("%s: falta %s en %s", mode, k, data)
			}
		}
		var back Game
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatal(err)
		}
		if data2, _ := json.Marshal(&back); string(data) != string(data2) {
			t.Fatalf("%s: round-trip distinto", mode)
		}
		if back.GameMode() != mode || back.Clock != g.Clock || !reflect.DeepEqual(back.LastDraw, g.LastDraw) || back.RemainingMs(now+5000) != g.RemainingMs(now+5000) {
			t.Fatalf("%s: campos v2 perdidos", mode)
		}
		// Estado viejo: sin "mode" se lee como no_mercy.
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		delete(m, "mode")
		old, _ := json.Marshal(m)
		var og Game
		if err := json.Unmarshal(old, &og); err != nil {
			t.Fatal(err)
		}
		if og.Mode != "" || og.GameMode() != ModeNoMercy {
			t.Fatalf("estado sin mode: %q", og.GameMode())
		}
	}
}

func TestCloneProfundoV2(t *testing.T) {
	g := &Game{LastDraw: &DrawInfo{Seat: 1, Count: 3}, Winners: []int{0, 2}}
	c := g.Clone()
	c.LastDraw.Count = 9
	c.Winners[0] = 5
	if g.LastDraw.Count != 3 || g.Winners[0] != 0 {
		t.Fatal("Clone comparte LastDraw o Winners")
	}
	if (&Game{}).Clone().LastDraw != nil {
		t.Fatal("LastDraw nil debe seguir nil")
	}
}
