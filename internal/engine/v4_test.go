package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

// ---------- v4: reglas opcionales 7 / 0 ----------

// mkHouse arma un Game controlado en el modo dado con las reglas opcionales dadas.
func mkHouse(mode Mode, r7, r0 bool, hands [][]Card, top Card, draw []Card) *Game {
	g := mkGame(hands, top, draw)
	g.Mode = mode
	g.House = &HouseRules{Rule7Swap: r7, Rule0Rotate: r0}
	return g
}

// sevenZeroHands devuelve manos de 3 jugadores: Ana con un 7 rojo y Caro con un 0 rojo.
func sevenZeroHands(b *cb) (r7, r0 Card, ana, beto, caro []Card) {
	r7, r0 = b.num(Red, 7), b.num(Red, 0)
	ana = []Card{r7, b.num(Blue, 1), b.num(Blue, 2)}
	beto = []Card{b.num(Green, 1), b.num(Green, 2)}
	caro = []Card{r0, b.num(Yellow, 1), b.num(Yellow, 2), b.num(Yellow, 3)}
	return
}

// checkSevenOff juega el 7 de Ana y exige que sea un numero comun.
func checkSevenOff(t *testing.T, g *Game, r7 Card, ana, beto, caro []Card, ctx string) {
	t.Helper()
	evs := mustApply(t, g, 0, play(r7.ID))
	if g.Phase != PhasePlay || g.Turn != 1 || hasEvent(evs, EvSwap, "") {
		t.Fatalf("%s: 7 sin regla: phase=%s turn=%d evs=%+v", ctx, g.Phase, g.Turn, evs)
	}
	if !sameIDs(g.Players[0].Hand, ana[1:]) || !sameIDs(g.Players[1].Hand, beto) || !sameIDs(g.Players[2].Hand, caro) {
		t.Fatalf("%s: el 7 sin regla no debe tocar las manos", ctx)
	}
	mustFail(t, g, 1, Action{Type: ActChooseSwap, Target: 2}, ErrWrongPhase)
}

// checkSevenOn juega el 7 de Ana y exige que pida objetivo e intercambie con Beto.
func checkSevenOn(t *testing.T, g *Game, r7 Card, ana, beto []Card, ctx string) {
	t.Helper()
	mustApply(t, g, 0, play(r7.ID))
	if g.Phase != PhaseChooseSwap || g.Actor() != 0 {
		t.Fatalf("%s: 7 con regla debe pedir objetivo: phase=%s", ctx, g.Phase)
	}
	mustFail(t, g, 0, Action{Type: ActChooseSwap, Target: 0}, ErrInvalidTgt)
	evs := mustApply(t, g, 0, Action{Type: ActChooseSwap, Target: 1})
	if !hasEvent(evs, EvSwap, "Ana intercambia mano con Beto") || g.Phase != PhasePlay || g.Turn != 1 {
		t.Fatalf("%s: swap: phase=%s turn=%d evs=%+v", ctx, g.Phase, g.Turn, evs)
	}
	if !sameIDs(g.Players[0].Hand, beto) || !sameIDs(g.Players[1].Hand, ana[1:]) {
		t.Fatalf("%s: el 7 debia intercambiar las manos de Ana y Beto", ctx)
	}
}

// checkZero juega el 0 de Caro (turno forzado) y exige rotacion o no segun on.
func checkZero(t *testing.T, g *Game, r0 Card, on bool, ctx string) {
	t.Helper()
	g.Phase, g.Turn, g.CurrentColor = PhasePlay, 2, Red
	before := [][]Card{
		append([]Card{}, g.Players[0].Hand...),
		append([]Card{}, g.Players[1].Hand...),
		append([]Card{}, g.Players[2].Hand...),
	}
	evs := mustApply(t, g, 2, play(r0.ID))
	if g.Turn != 0 || g.Phase != PhasePlay {
		t.Fatalf("%s: 0: turn=%d phase=%s", ctx, g.Turn, g.Phase)
	}
	caroRest := before[2][1:]
	if on {
		// Sentido +1: la mano de cada uno pasa al siguiente.
		if !hasEvent(evs, EvRotate, "Todas las manos rotan") ||
			!sameIDs(g.Players[1].Hand, before[0]) || !sameIDs(g.Players[2].Hand, before[1]) || !sameIDs(g.Players[0].Hand, caroRest) {
			t.Fatalf("%s: el 0 con regla debia rotar: evs=%+v", ctx, evs)
		}
		return
	}
	if hasEvent(evs, EvRotate, "") ||
		!sameIDs(g.Players[0].Hand, before[0]) || !sameIDs(g.Players[1].Hand, before[1]) || !sameIDs(g.Players[2].Hand, caroRest) {
		t.Fatalf("%s: el 0 sin regla no debe rotar: evs=%+v", ctx, evs)
	}
}

func TestReglasOpcionalesCombinaciones(t *testing.T) {
	for _, mode := range []Mode{ModeNoMercy, ModeClassic} {
		for _, r7 := range []bool{false, true} {
			for _, r0 := range []bool{false, true} {
				ctx := string(mode)
				b := newCB()
				s7, s0, ana, beto, caro := sevenZeroHands(b)
				g := mkHouse(mode, r7, r0, [][]Card{ana, beto, caro}, b.num(Red, 5), b.many(10, Yellow, 9))
				if g.Rule7Active() != r7 || g.Rule0Active() != r0 {
					t.Fatalf("%s: Rule7Active=%v Rule0Active=%v, se esperaba %v %v", ctx, g.Rule7Active(), g.Rule0Active(), r7, r0)
				}
				if r7 {
					checkSevenOn(t, g, s7, ana, beto, ctx)
				} else {
					checkSevenOff(t, g, s7, ana, beto, caro, ctx)
				}
				checkZero(t, g, s0, r0, ctx)
			}
		}
	}
}

func TestNewGameCopiaReglasOpcionales(t *testing.T) {
	for _, mode := range []Mode{ModeNoMercy, ModeClassic} {
		g, _, err := NewGame(botInits(3), Options{Mode: mode}, newRNG())
		if err != nil {
			t.Fatal(err)
		}
		if g.House == nil || *g.House != (HouseRules{NoSpecialWin: true}) || g.Rule7Active() || g.Rule0Active() || g.SpecialWinAllowed() {
			t.Fatalf("%s: por defecto las reglas van apagadas: %+v", mode, g.House)
		}
		g, _, _ = NewGame(botInits(3), Options{Mode: mode, Rule7Swap: true}, newRNG())
		if !g.Rule7Active() || g.Rule0Active() {
			t.Fatalf("%s: solo 7: %+v", mode, g.House)
		}
		g, _, _ = NewGame(botInits(3), Options{Mode: mode, Rule0Rotate: true}, newRNG())
		if g.Rule7Active() || !g.Rule0Active() {
			t.Fatalf("%s: solo 0: %+v", mode, g.House)
		}
	}
}

func TestEstadoViejoSinHouse(t *testing.T) {
	base := `{"players":[{"seat":0,"name":"Ana","hand":[]},{"seat":1,"name":"Beto","hand":[]}],"draw":[],"discard":[],"color":"red","turn":0,"dir":1,"phase":"play","roulette":-1,"winner":-1,"next_id":165`
	cases := []struct {
		extra string
		on    bool
	}{
		{"", true}, // sin modo: no_mercy
		{`,"mode":"no_mercy"`, true},
		{`,"mode":"classic"`, false},
	}
	for _, c := range cases {
		var g Game
		if err := json.Unmarshal([]byte(base+c.extra+"}"), &g); err != nil {
			t.Fatal(err)
		}
		if g.House != nil || g.Rule7Active() != c.on || g.Rule0Active() != c.on {
			t.Fatalf("estado viejo %q: house=%+v r7=%v r0=%v", c.extra, g.House, g.Rule7Active(), g.Rule0Active())
		}
		if data := toJSON(t, &g); strings.Contains(data, `"house"`) {
			t.Fatalf("un estado viejo no debe ganar reglas al re-serializarse: %s", data)
		}
	}
	// Legado jugable: no_mercy sin House intercambia y rota; classic no.
	b := newCB()
	s7, s0, ana, beto, caro := sevenZeroHands(b)
	g := mkGame([][]Card{ana, beto, caro}, b.num(Red, 5), nil)
	checkSevenOn(t, g, s7, ana, beto, "legado no_mercy")
	checkZero(t, g, s0, true, "legado no_mercy")
	b = newCB()
	s7, s0, ana, beto, caro = sevenZeroHands(b)
	g = mkClassic([][]Card{ana, beto, caro}, b.num(Red, 5), nil)
	checkSevenOff(t, g, s7, ana, beto, caro, "legado classic")
	checkZero(t, g, s0, false, "legado classic")
}

func TestHouseJSONYClone(t *testing.T) {
	for _, h := range []HouseRules{{}, {Rule7Swap: true}, {Rule0Rotate: true}, {Rule7Swap: true, Rule0Rotate: true}} {
		g, _, err := NewGame(botInits(2), Options{Mode: ModeClassic, Rule7Swap: h.Rule7Swap, Rule0Rotate: h.Rule0Rotate, SpecialWin: true}, newRNG())
		if err != nil {
			t.Fatal(err)
		}
		data := toJSON(t, g)
		if !strings.Contains(data, `"house":{`) {
			t.Fatalf("house debe serializarse aunque este apagado: %s", data)
		}
		var back Game
		if err := json.Unmarshal([]byte(data), &back); err != nil {
			t.Fatal(err)
		}
		if back.House == nil || *back.House != h || toJSON(t, &back) != data {
			t.Fatalf("round-trip de house %+v: %+v", h, back.House)
		}
		c := g.Clone()
		if c.House == g.House || *c.House != h {
			t.Fatal("Clone debe copiar House en profundidad")
		}
		c.House.Rule7Swap = !h.Rule7Swap
		if g.House.Rule7Swap != h.Rule7Swap {
			t.Fatal("Clone comparte House con el original")
		}
	}
	// Clone de un estado viejo conserva House nil.
	g := mkGame([][]Card{{newCB().num(Red, 1)}, {newCB().num(Red, 2)}}, newCB().num(Red, 3), nil)
	if g.Clone().House != nil {
		t.Fatal("Clone de un estado viejo debe dejar House nil")
	}
}

func TestBotSieteSinRegla(t *testing.T) {
	for _, mode := range []Mode{ModeNoMercy, ModeClassic} {
		b := newCB()
		r7 := b.num(Red, 7)
		g := mkHouse(mode, false, false, [][]Card{{r7, b.num(Blue, 1), b.num(Blue, 2)}, {b.num(Green, 1)}, {b.num(Green, 2), b.num(Green, 3)}}, b.num(Red, 5), b.many(5, Yellow, 9))
		g.Players[0].IsBot = true
		seat, a, ok := BotNext(g, newRNG())
		if !ok || seat != 0 || a != play(r7.ID) {
			t.Fatalf("%s: el bot debia jugar el 7: %d %+v", mode, seat, a)
		}
		mustApply(t, g, seat, a)
		if g.Phase != PhasePlay || g.Turn != 1 {
			t.Fatalf("%s: el 7 del bot sin regla no debe pedir objetivo: phase=%s", mode, g.Phase)
		}
		// Ahora con la regla encendida en classic el bot elige al rival con menos cartas.
		b = newCB()
		r7 = b.num(Red, 7)
		g = mkHouse(mode, true, false, [][]Card{{r7, b.num(Blue, 1), b.num(Blue, 2)}, {b.num(Green, 1), b.num(Green, 4)}, {b.num(Green, 2)}}, b.num(Red, 5), b.many(5, Yellow, 9))
		g.Players[0].IsBot = true
		seat, a, _ = BotNext(g, newRNG())
		mustApply(t, g, seat, a)
		if g.Phase != PhaseChooseSwap {
			t.Fatalf("%s: con regla debia pedir objetivo", mode)
		}
		if _, a, _ := BotNext(g, newRNG()); a.Type != ActChooseSwap || a.Target != 2 {
			t.Fatalf("%s: swap del bot: %+v", mode, a)
		}
	}
}

func TestSimulacionReglasOpcionales(t *testing.T) {
	combos := []HouseRules{{}, {Rule7Swap: true}, {Rule0Rotate: true}, {Rule7Swap: true, Rule0Rotate: true}}
	for mi, mode := range []Mode{ModeNoMercy, ModeClassic} {
		for ci, h := range combos {
			maxActions := 5000
			if mode == ModeClassic {
				maxActions = 20000
			}
			st := runSim(t, mode, h, 60, maxActions, 0, uint64(20000+1000*mi+100*ci))
			// runSim ya falla si aparece swap/rotate (o choose_swap) con la regla apagada.
			if h.Rule7Swap && st.kinds[EvSwap] == 0 {
				t.Errorf("%s %+v: la regla del 7 encendida nunca produjo swap", mode, h)
			}
			if h.Rule0Rotate && st.kinds[EvRotate] == 0 {
				t.Errorf("%s %+v: la regla del 0 encendida nunca produjo rotate", mode, h)
			}
			if st.kinds[EvWin] != st.games-st.forcedByTime {
				t.Errorf("%s %+v: %d victorias en %d partidas (%d forzadas)", mode, h, st.kinds[EvWin], st.games, st.forcedByTime)
			}
			t.Logf("%s %+v: %d partidas, %d acciones, swap=%d rotate=%d, forzadas=%d", mode, h, st.games, st.actions, st.kinds[EvSwap], st.kinds[EvRotate], st.forcedByTime)
		}
	}
}

// ---------- v4: paused_until explicito ----------

func TestPausaRuletaDeColor(t *testing.T) {
	b := newCB()
	cr := b.wild(KindColorRoulette)
	// Mazo: el tope es el ultimo; Beto revela 4 verdes y luego el amarillo (5 cartas).
	draw := append([]Card{b.num(Blue, 9), b.num(Yellow, 1)}, b.many(4, Green, 9)...)
	g := withClock(mkGame([][]Card{{cr, b.num(Red, 1)}, {b.num(Blue, 1)}, {b.num(Red, 2)}}, b.num(Red, 5), draw), 60000, 10000)
	mustApply(t, g, 0, play(cr.ID))
	if g.Clock.PausedUntilMs != 0 || g.LastDraw != nil {
		t.Fatalf("jugar la ruleta no pausa: %+v %+v", g.Clock, g.LastDraw)
	}
	g.Tick(10000)
	evs := mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Yellow})
	if !hasEvent(evs, EvRoulette, "revela 5 cartas") {
		t.Fatalf("ruleta: %+v", evs)
	}
	want := DrawInfo{Seat: 1, Count: 5, StartMs: 10000, UntilMs: 10000 + 5*DrawPauseMsPerCard}
	if g.Clock.PausedUntilMs != want.UntilMs || g.LastDraw == nil || *g.LastDraw != want {
		t.Fatalf("pausa ruleta: %+v %+v", g.Clock, g.LastDraw)
	}
	// Dentro de la pausa el tiempo no se descuenta; despues si.
	if !g.Paused(11000) || g.Paused(want.UntilMs) || g.RemainingMs(want.UntilMs) != 60000 {
		t.Fatalf("congelado: rem=%d", g.RemainingMs(want.UntilMs))
	}
	g.Tick(11000)
	if g.Clock.RemainingMs != 60000 {
		t.Fatalf("Tick dentro de la pausa desconto: %d", g.Clock.RemainingMs)
	}
	g.Tick(want.UntilMs + 2500)
	if g.Clock.RemainingMs != 57500 {
		t.Fatalf("Tick despues de la pausa: %d", g.Clock.RemainingMs)
	}

	// Tope: 20 cartas reveladas -> 6000 ms (no 7000).
	b = newCB()
	cr = b.wild(KindColorRoulette)
	draw = append([]Card{b.num(Yellow, 1)}, b.many(19, Green, 9)...)
	g = withClock(mkGame([][]Card{{cr, b.num(Red, 1)}, {b.num(Blue, 1)}, {b.num(Red, 2)}}, b.num(Red, 5), draw), 60000, 2000)
	mustApply(t, g, 0, play(cr.ID))
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Yellow})
	if g.LastDraw == nil || *g.LastDraw != (DrawInfo{Seat: 1, Count: 20, StartMs: 2000, UntilMs: 2000 + MaxDrawPauseMs}) || len(g.Players[1].Hand) != 21 {
		t.Fatalf("tope ruleta: %+v", g.LastDraw)
	}
	// Revelar 1 sola carta no pausa.
	b = newCB()
	cr = b.wild(KindColorRoulette)
	g = withClock(mkGame([][]Card{{cr, b.num(Red, 1)}, {b.num(Blue, 1)}, {b.num(Red, 2)}}, b.num(Red, 5), []Card{b.num(Green, 1), b.num(Yellow, 1)}), 60000, 3000)
	mustApply(t, g, 0, play(cr.ID))
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Yellow})
	if g.Clock.PausedUntilMs != 0 || g.LastDraw != nil {
		t.Fatalf("ruleta de 1 carta no debe pausar: %+v %+v", g.Clock, g.LastDraw)
	}
}

func TestPausaPrecozConReloj(t *testing.T) {
	b := newCB()
	bc := b.num(Green, 1)
	g := withClock(mkGame([][]Card{{b.num(Red, 1), b.num(Red, 2)}, {bc, b.num(Blue, 4)}, {b.num(Red, 3)}}, b.num(Red, 5), b.many(10, Yellow, 9)), 60000, 5000)
	g.OutOfTurnPenalty = true
	mustApply(t, g, 1, play(bc.ID))
	if g.Clock.PausedUntilMs != 5000+2*DrawPauseMsPerCard || g.LastDraw == nil || *g.LastDraw != (DrawInfo{Seat: 1, Count: 2, StartMs: 5000, UntilMs: 5700}) {
		t.Fatalf("pausa precoz: %+v %+v", g.Clock, g.LastDraw)
	}
	g.Tick(5600)
	if g.Clock.RemainingMs != 60000 {
		t.Fatalf("precoz: desconto dentro de la pausa: %d", g.Clock.RemainingMs)
	}
	g.Tick(6700)
	if g.Clock.RemainingMs != 59000 {
		t.Fatalf("precoz: descuento tras la pausa: %d", g.Clock.RemainingMs)
	}
}

func TestPausaEncadenadaAcumuladoYRuleta(t *testing.T) {
	b := newCB()
	cr := b.wild(KindColorRoulette)
	// Mazo (tope al final): 8 azules para el acumulado, luego verde, verde, amarillo para la ruleta.
	draw := append([]Card{b.num(Red, 9), b.num(Yellow, 1), b.num(Green, 8), b.num(Green, 7)}, b.many(8, Blue, 9)...)
	g := withClock(mkGame([][]Card{{b.num(Blue, 1)}, {cr, b.num(Red, 1)}, {b.num(Blue, 3)}}, b.act(KindDraw4, Red), draw), 60000, 1000)
	g.PendingDraw, g.StackMin = 8, 4
	// Accion 1: Ana se lleva el acumulado de +8 -> pausa [1000, 3800].
	mustApply(t, g, 0, Action{Type: ActDraw})
	if *g.LastDraw != (DrawInfo{Seat: 0, Count: 8, StartMs: 1000, UntilMs: 3800}) || g.Turn != 1 {
		t.Fatalf("acumulado: %+v turn=%d", g.LastDraw, g.Turn)
	}
	// Accion 2 (dentro de la pausa): Beto juega la ruleta; no cambia la pausa.
	g.Tick(2000)
	mustApply(t, g, 1, play(cr.ID))
	if g.Clock.PausedUntilMs != 3800 || g.Actor() != 2 {
		t.Fatalf("ruleta jugada: %+v actor=%d", g.Clock, g.Actor())
	}
	// Accion 3 (aun dentro de la pausa): Caro revela 3 -> se encadena desde 3800.
	g.Tick(2500)
	evs := mustApply(t, g, 2, Action{Type: ActChooseColor, Color: Yellow})
	if !hasEvent(evs, EvRoulette, "revela 3 cartas") {
		t.Fatalf("ruleta: %+v", evs)
	}
	want := DrawInfo{Seat: 2, Count: 3, StartMs: 3800, UntilMs: 3800 + 3*DrawPauseMsPerCard}
	if g.Clock.PausedUntilMs != want.UntilMs || *g.LastDraw != want {
		t.Fatalf("pausa encadenada: %+v %+v", g.Clock, g.LastDraw)
	}
	if g.Clock.RemainingMs != 60000 || g.RemainingMs(want.UntilMs) != 60000 {
		t.Fatalf("no debia descontar durante las pausas encadenadas: %d", g.Clock.RemainingMs)
	}
	g.Tick(want.UntilMs + 1000)
	if g.Clock.RemainingMs != 59000 {
		t.Fatalf("descuento tras las pausas: %d", g.Clock.RemainingMs)
	}
	// Una pausa nueva tras vencer la anterior arranca en RefMs, no en PausedUntilMs.
	g.Turn, g.Phase, g.PendingDraw, g.StackMin = 0, PhasePlay, 2, 2
	g.DrawPile = append(g.DrawPile, b.many(4, Blue, 4)...)
	mustApply(t, g, 0, Action{Type: ActDraw})
	if *g.LastDraw != (DrawInfo{Seat: 0, Count: 2, StartMs: want.UntilMs + 1000, UntilMs: want.UntilMs + 1700}) {
		t.Fatalf("pausa nueva: %+v", g.LastDraw)
	}
}
