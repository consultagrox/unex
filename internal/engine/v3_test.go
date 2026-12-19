package engine

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// checkAnimMeta verifica LastPlay/LastPenalty tras una accion de bot exitosa
// (los bots nunca juegan fuera de turno): jugar deja LastPlay con el tope y
// AtMs = Clock.RefMs; cualquier otra accion deja ambos en nil.
func checkAnimMeta(t *testing.T, g *Game, a Action, ctx string) {
	t.Helper()
	if g.LastPenalty != nil {
		t.Fatalf("%s: LastPenalty sin castigo: %+v", ctx, g.LastPenalty)
	}
	if a.Type != ActPlay {
		if g.LastPlay != nil {
			t.Fatalf("%s: accion %s dejo LastPlay %+v", ctx, a.Type, g.LastPlay)
		}
		return
	}
	lp := g.LastPlay
	if lp == nil || lp.CardID != a.CardID || lp.CardID != g.Top().ID || lp.AtMs != g.Clock.RefMs {
		t.Fatalf("%s: LastPlay %+v, carta %d, tope %d", ctx, lp, a.CardID, g.Top().ID)
	}
	n := len(g.Discard)
	for k, id := range lp.ExtraIDs {
		if j := n - 1 - len(lp.ExtraIDs) + k; j < 0 || g.Discard[j].ID != id {
			t.Fatalf("%s: ExtraIDs %v no estan bajo el tope", ctx, lp.ExtraIDs)
		}
	}
}

// ---------- Mazo v3 ----------

func TestDeckV3Exclusivas(t *testing.T) {
	tens, rd8 := 0, 0
	for _, c := range NewDeck(ModeNoMercy) {
		if c.Kind == KindNumber && c.Number == 10 {
			tens++
			if c.Points() != 10 || c.Label() != "10" || c.IsWild() || !c.Color.Valid() {
				t.Fatalf("10 mal definido: %+v", c)
			}
		}
		if c.Kind == KindReverseDraw8 {
			rd8++
			if !c.IsWild() || c.Color != ColorNone || c.DrawValue() != 8 || c.Points() != 50 {
				t.Fatalf("reverse_draw8 mal definido: %+v", c)
			}
		}
	}
	if tens != 8 || rd8 != 4 {
		t.Fatalf("no_mercy: %d dieces, %d reversa +8 (se esperaban 8 y 4)", tens, rd8)
	}
	for _, c := range NewDeck(ModeClassic) {
		if (c.Kind == KindNumber && c.Number > 9) || c.Kind == KindReverseDraw8 {
			t.Fatalf("classic con carta v3: %+v", c)
		}
	}
	if DeckSize != 176 || DeckSizeFor(ModeNoMercy) != 176 || DeckSizeFor(ModeClassic) != 108 {
		t.Fatal("tamanos de mazo")
	}
}

func TestDiezSobreDiez(t *testing.T) {
	b := newCB()
	b10, b9 := b.num(Blue, 10), b.num(Blue, 9)
	g := mkGame([][]Card{{b10, b9, b.num(Green, 1)}, {b.num(Green, 2)}}, b.num(Red, 10), nil)
	if !g.CanPlay(0, b10) || g.CanPlay(0, b9) {
		t.Fatal("10 sobre 10 de otro color debia ser legal y 9 no")
	}
	evs := mustApply(t, g, 0, play(b10.ID))
	if g.CurrentColor != Blue || g.Turn != 1 || g.Phase != PhasePlay || !hasEvent(evs, EvPlay, "Ana jugo Azul 10") {
		t.Fatalf("10 sin efecto: color=%s turn=%d evs=%+v", g.CurrentColor, g.Turn, evs)
	}
	// 10 del mismo color sobre otro numero.
	g = mkGame([][]Card{{b.num(Red, 10), b.num(Green, 1)}, {b.num(Green, 2)}}, b.num(Red, 3), nil)
	if !g.CanPlay(0, g.Players[0].Hand[0]) {
		t.Fatal("10 del color activo debia ser legal")
	}
}

// ---------- Reversa +8 ----------

func TestStackMasOcho(t *testing.T) {
	b := newCB()
	rd8, d6, d10, d4 := b.wild(KindReverseDraw8), b.wild(KindDraw6), b.wild(KindDraw10), b.act(KindDraw4, Red)
	rd8b := b.wild(KindReverseDraw8)
	g := mkGame([][]Card{{rd8, rd8b, d6, d10, d4}, {b.num(Red, 2)}}, b.wild(KindDraw6), nil)
	cases := []struct {
		min  int
		card Card
		ok   bool
	}{
		{6, rd8, true},   // +8 sobre +6
		{8, d6, false},   // +6 sobre +8
		{8, d10, true},   // +10 sobre +8
		{8, rd8b, true},  // +8 sobre +8
		{4, rd8, true},   // +8 sobre +4
		{8, d4, false},   // +4 sobre +8
		{10, rd8, false}, // +8 sobre +10
	}
	for _, tc := range cases {
		g.PendingDraw, g.StackMin = tc.min, tc.min
		if got := g.CanPlay(0, tc.card); got != tc.ok {
			t.Errorf("CanPlay(%s) con StackMin %d = %v, se esperaba %v", tc.card.Kind, tc.min, got, tc.ok)
		}
	}
	g.PendingDraw, g.StackMin = 8, 8
	mustFail(t, g, 0, play(d6.ID), ErrIllegalMove)
	mustApply(t, g, 0, play(rd8b.ID))
	if g.PendingDraw != 16 || g.StackMin != 8 {
		t.Fatalf("+8 sobre +8: pending=%d min=%d", g.PendingDraw, g.StackMin)
	}
	// En classic el stacking es libre, pero la carta no existe en ese mazo:
	// igual vale 8 si apareciera (sin minimo).
	gc := mkClassic([][]Card{{rd8, b.num(Red, 1)}, {b.num(Red, 2)}}, b.act(KindDraw2, Red), nil)
	gc.PendingDraw = 2
	mustApply(t, gc, 0, play(rd8.ID))
	if gc.PendingDraw != 10 || gc.StackMin != 0 {
		t.Fatalf("classic: pending=%d min=%d", gc.PendingDraw, gc.StackMin)
	}
}

func TestReversaMasOcho(t *testing.T) {
	b := newCB()
	rd8 := b.wild(KindReverseDraw8)
	g := mkGame([][]Card{{b.num(Red, 1)}, {rd8, b.num(Red, 2)}, {b.num(Red, 3)}, {b.num(Red, 4)}}, b.wild(KindDraw6), b.many(20, Green, 9))
	g.Turn = 1
	g.PendingDraw, g.StackMin = 6, 6
	evs := mustApply(t, g, 1, play(rd8.ID))
	if g.Direction != -1 || g.Phase != PhaseChooseColor || g.Actor() != 1 || g.PendingDraw != 14 || g.StackMin != 8 {
		t.Fatalf("reversa +8: dir=%d phase=%s actor=%d pending=%d min=%d", g.Direction, g.Phase, g.Actor(), g.PendingDraw, g.StackMin)
	}
	if !hasEvent(evs, EvPlay, "Beto jugo Comodin reversa toma 8") || !hasEvent(evs, EvReverse, "Cambia el sentido") || !hasEvent(evs, EvPlay, "Beto acumulo +8 (total +14)") {
		t.Fatalf("eventos: %+v", evs)
	}
	mustFail(t, g, 1, Action{Type: ActChooseColor, Color: ColorNone}, ErrInvalidColor)
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Yellow})
	if g.Turn != 0 || g.CurrentColor != Yellow || g.PendingDraw != 14 || g.Phase != PhasePlay {
		t.Fatalf("el acumulado debia ir a Ana (sentido nuevo): turn=%d pending=%d", g.Turn, g.PendingDraw)
	}
	// Reversa +8 como ultima carta gana sin pedir color.
	rd8 = b.wild(KindReverseDraw8)
	g = mkGame([][]Card{{rd8}, {b.num(Red, 2)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(rd8.ID))
	if g.Phase != PhaseFinished || g.Winner != 0 || g.PendingDraw != 0 {
		t.Fatalf("ultima carta: phase=%s winner=%d", g.Phase, g.Winner)
	}
}

func TestBotUsaMasOcho(t *testing.T) {
	b := newCB()
	rd8, d10 := b.wild(KindReverseDraw8), b.wild(KindDraw10)
	g := mkGame([][]Card{{d10, rd8, b.num(Red, 1), b.num(Red, 2)}, {b.num(Green, 1)}}, b.wild(KindDraw6), nil)
	g.Players[0].IsBot = true
	g.PendingDraw, g.StackMin = 6, 6
	if _, a, _ := BotNext(g, newRNG()); a.Type != ActPlay || a.CardID != rd8.ID {
		t.Fatalf("con min 6 debia apilar +8: %+v", a)
	}
	g.StackMin = 10
	if _, a, _ := BotNext(g, newRNG()); a.Type != ActPlay || a.CardID != d10.ID {
		t.Fatalf("con min 10 debia apilar +10: %+v", a)
	}
}

// ---------- LastPlay / LastPenalty ----------

func TestLastPlayJugadaNormal(t *testing.T) {
	b := newCB()
	r1 := b.num(Red, 1)
	g := withClock(mkGame([][]Card{{r1, b.num(Red, 2)}, {b.num(Blue, 3), b.num(Blue, 4)}}, b.num(Red, 5), b.many(10, Green, 1)), 60000, 1234)
	g.LastPenalty = &PenaltyInfo{Seat: 1, CardID: 99, AtMs: 1}
	mustApply(t, g, 0, play(r1.ID))
	if g.LastPlay == nil || !reflect.DeepEqual(*g.LastPlay, PlayInfo{Seat: 0, CardID: r1.ID, AtMs: 1234}) || g.LastPenalty != nil {
		t.Fatalf("LastPlay=%+v LastPenalty=%+v", g.LastPlay, g.LastPenalty)
	}
	// Tick no toca los metadatos.
	g.Tick(5000)
	if g.LastPlay == nil || g.LastPlay.AtMs != 1234 {
		t.Fatalf("Tick modifico LastPlay: %+v", g.LastPlay)
	}
	// Apply con error no toca nada (mustFail compara el JSON completo).
	mustFail(t, g, 0, play(g.Players[0].Hand[0].ID), ErrNotYourTurn)
	mustFail(t, g, 1, play(g.Players[1].Hand[0].ID), ErrIllegalMove)
	if g.LastPlay == nil || g.LastPlay.CardID != r1.ID {
		t.Fatal("Apply con error borro LastPlay")
	}
	// El 1 verde permite jugar o pasar. Ambas acciones deben limpiar LastPlay al robar y al pasar.
	mustApply(t, g, 1, Action{Type: ActDraw})
	if g.LastPlay != nil || g.LastPenalty != nil {
		t.Fatalf("robar debia limpiar: %+v %+v", g.LastPlay, g.LastPenalty)
	}
	g.LastPlay = &PlayInfo{Seat: 9}
	mustApply(t, g, 1, Action{Type: ActPass})
	if g.LastPlay != nil {
		t.Fatalf("pasar debia limpiar: %+v", g.LastPlay)
	}
	if !strings.Contains(toJSON(t, g), `"clock":`) || strings.Contains(toJSON(t, g), `"last_play"`) || strings.Contains(toJSON(t, g), `"last_oot"`) {
		t.Fatalf("nil no debe serializarse: %s", toJSON(t, g))
	}
}

func TestLastPlayDescartarTodo(t *testing.T) {
	b := newCB()
	da := b.act(KindDiscardAll, Red)
	r1, r9, rs := b.num(Red, 1), b.num(Red, 9), b.act(KindSkip, Red)
	g := mkGame([][]Card{{r1, da, b.num(Blue, 3), r9, rs}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	g.Clock.RefMs = 777
	mustApply(t, g, 0, play(da.ID))
	want := PlayInfo{Seat: 0, CardID: da.ID, ExtraIDs: []int{r1.ID, r9.ID, rs.ID}, AtMs: 777}
	if g.LastPlay == nil || !reflect.DeepEqual(*g.LastPlay, want) {
		t.Fatalf("LastPlay=%+v, se esperaba %+v", g.LastPlay, want)
	}
	// Sin cartas del color: ExtraIDs vacio (omitido en JSON).
	da2 := b.act(KindDiscardAll, Blue)
	g = mkGame([][]Card{{da2, b.num(Green, 3)}, {b.num(Green, 1)}}, b.num(Blue, 5), nil)
	mustApply(t, g, 0, play(da2.ID))
	if g.LastPlay == nil || g.LastPlay.ExtraIDs != nil || strings.Contains(toJSON(t, g), `"extra"`) {
		t.Fatalf("sin extras: %+v", g.LastPlay)
	}
	// Descartar todo que vacia la mano y gana: igual deja LastPlay.
	da3 := b.act(KindDiscardAll, Blue)
	b1 := b.num(Blue, 1)
	g = mkGame([][]Card{{b1, da3}, {b.num(Green, 1)}}, b.num(Blue, 5), nil)
	mustApply(t, g, 0, play(da3.ID))
	if g.Phase != PhaseFinished || g.LastPlay == nil || g.LastPlay.CardID != da3.ID || !reflect.DeepEqual(g.LastPlay.ExtraIDs, []int{b1.ID}) {
		t.Fatalf("victoria con descartar todo: %+v", g.LastPlay)
	}
}

func TestLastPlaySeLimpiaEnOtrasAcciones(t *testing.T) {
	b := newCB()
	// Elegir color tras un comodin.
	w := b.wild(KindDraw6)
	g := mkGame([][]Card{{w, b.num(Red, 1), b.num(Red, 2)}, {b.num(Blue, 1), b.num(Blue, 2)}}, b.num(Red, 5), b.many(10, Green, 9))
	mustApply(t, g, 0, play(w.ID))
	if g.LastPlay == nil || g.LastPlay.CardID != w.ID {
		t.Fatalf("comodin: %+v", g.LastPlay)
	}
	mustApply(t, g, 0, Action{Type: ActChooseColor, Color: Blue})
	if g.LastPlay != nil {
		t.Fatalf("elegir color debia limpiar: %+v", g.LastPlay)
	}
	// Intercambio del 7.
	r7 := b.num(Red, 7)
	g = mkGame([][]Card{{r7, b.num(Red, 1), b.num(Red, 2)}, {b.num(Blue, 1)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(r7.ID))
	mustApply(t, g, 0, Action{Type: ActChooseSwap, Target: 1})
	if g.LastPlay != nil {
		t.Fatalf("swap debia limpiar: %+v", g.LastPlay)
	}
	// Cantar ULTIMA y acusar.
	r1 := b.num(Red, 1)
	g = mkGame([][]Card{{r1, b.num(Red, 2), b.num(Red, 3)}, {b.num(Blue, 1)}}, b.num(Red, 5), b.many(5, Green, 9))
	g.Players[1].Vulnerable = true
	mustApply(t, g, 0, play(r1.ID))
	mustApply(t, g, 1, Action{Type: ActCallLast})
	if g.LastPlay != nil {
		t.Fatalf("cantar debia limpiar: %+v", g.LastPlay)
	}
	g.LastPlay = &PlayInfo{Seat: 0, CardID: r1.ID}
	g.Players[1].CalledLast, g.Players[1].Vulnerable = false, true
	mustApply(t, g, 0, Action{Type: ActAccuse, Target: 1})
	if g.LastPlay != nil {
		t.Fatalf("acusar debia limpiar: %+v", g.LastPlay)
	}
	// Ruleta: la victima elige color y revela.
	cr := b.wild(KindColorRoulette)
	g = mkGame([][]Card{{cr, b.num(Red, 1)}, {b.num(Blue, 1)}}, b.num(Red, 5), []Card{b.num(Yellow, 2), b.num(Green, 3)})
	mustApply(t, g, 0, play(cr.ID))
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Yellow})
	if g.LastPlay != nil {
		t.Fatalf("ruleta debia limpiar: %+v", g.LastPlay)
	}
}

func TestLastPenaltyPrecoz(t *testing.T) {
	b := newCB()
	r1, bc := b.num(Red, 1), b.num(Green, 1)
	g := withClock(mkGame([][]Card{{r1, b.num(Red, 2)}, {bc, b.num(Blue, 4)}, {b.num(Red, 3)}}, b.num(Red, 5), b.many(10, Yellow, 9)), 60000, 500)
	g.OutOfTurnPenalty = true
	mustApply(t, g, 0, play(r1.ID))
	g.Tick(800)
	// Beto es el actor; Ana tira fuera de turno.
	g.Turn = 2
	mustApply(t, g, 1, play(bc.ID))
	if g.LastPlay != nil || g.LastPenalty == nil || *g.LastPenalty != (PenaltyInfo{Seat: 1, CardID: bc.ID, AtMs: 800}) {
		t.Fatalf("castigo: LastPlay=%+v LastPenalty=%+v", g.LastPlay, g.LastPenalty)
	}
	if g.handIndex(1, bc.ID) < 0 {
		t.Fatal("la carta debia volver a la mano")
	}
	// Error posterior: no toca LastPenalty.
	mustFail(t, g, 0, play(9999), ErrCardNotOwned)
	// La siguiente accion exitosa lo limpia.
	mustApply(t, g, 2, play(g.Players[2].Hand[0].ID))
	if g.LastPenalty != nil || g.LastPlay == nil || g.LastPlay.Seat != 2 {
		t.Fatalf("siguiente accion: LastPlay=%+v LastPenalty=%+v", g.LastPlay, g.LastPenalty)
	}
}

func TestLastPlayJSONYClone(t *testing.T) {
	g := &Game{
		Players:     []Player{{Seat: 0, Name: "Ana", Hand: []Card{}}},
		Winner:      NoSeat,
		LastPlay:    &PlayInfo{Seat: 1, CardID: 40, ExtraIDs: []int{3, 7}, AtMs: 1500},
		LastPenalty: &PenaltyInfo{Seat: 2, CardID: 9, AtMs: 1600},
	}
	data := toJSON(t, g)
	for _, k := range []string{`"last_play":{"seat":1,"card":40,"extra":[3,7],"at":1500}`, `"last_oot":{"seat":2,"card":9,"at":1600}`} {
		if !strings.Contains(data, k) {
			t.Fatalf("falta %s en %s", k, data)
		}
	}
	var back Game
	if err := json.Unmarshal([]byte(data), &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.LastPlay, g.LastPlay) || !reflect.DeepEqual(back.LastPenalty, g.LastPenalty) || toJSON(t, &back) != data {
		t.Fatalf("round-trip: %+v %+v", back.LastPlay, back.LastPenalty)
	}
	c := g.Clone()
	c.LastPlay.ExtraIDs[0] = 99
	c.LastPlay.CardID = 1
	c.LastPenalty.CardID = 1
	if g.LastPlay.ExtraIDs[0] != 3 || g.LastPlay.CardID != 40 || g.LastPenalty.CardID != 9 {
		t.Fatal("Clone comparte LastPlay o LastPenalty")
	}
	c2 := (&Game{LastPlay: &PlayInfo{Seat: 1}}).Clone()
	if c2.LastPlay == nil || c2.LastPlay.ExtraIDs != nil || c2.LastPenalty != nil {
		t.Fatalf("Clone sin extras: %+v %+v", c2.LastPlay, c2.LastPenalty)
	}
}

// ---------- Compatibilidad con estados v2 ----------

// isV3Card indica si la carta solo existe en el mazo v3 (10 o Reversa +8).
func isV3Card(c Card) bool {
	return (c.Kind == KindNumber && c.Number == 10) || c.Kind == KindReverseDraw8
}

// v2StateJSON crea una partida no_mercy con NewGame, juega algunas acciones,
// quita las cartas v3 (reemplazando las de manos y descarte por cartas del
// mazo, numeros en el descarte) para dejar 164 cartas, y devuelve el JSON
// sin "last_play" ni "last_oot", como lo guardaba la v2.
func v2StateJSON(t *testing.T, players int, timerMin int, seed uint64) []byte {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, seed*3+1))
	g, _, err := NewGame(botInits(players), Options{Mode: ModeNoMercy, OutOfTurnPenalty: true, TimerMinutes: timerMin, NowMs: 1_700_000_000_000}, rng)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		seat, a, _ := BotNext(g, rng)
		next := g.Clone()
		if _, err := next.Apply(seat, a, rng); err != nil {
			t.Fatal(err)
		}
		if next.Phase == PhaseFinished {
			break
		}
		*g = *next
	}
	var pool []Card
	for _, c := range g.DrawPile {
		if !isV3Card(c) {
			pool = append(pool, c)
		}
	}
	take := func(number bool) Card {
		for i := len(pool) - 1; i >= 0; i-- {
			if !number || pool[i].Kind == KindNumber {
				c := pool[i]
				pool = append(pool[:i], pool[i+1:]...)
				return c
			}
		}
		t.Fatal("sin cartas de reemplazo")
		return Card{}
	}
	for s := range g.Players {
		for k, c := range g.Players[s].Hand {
			if isV3Card(c) {
				g.Players[s].Hand[k] = take(false)
			}
		}
	}
	for k, c := range g.Discard {
		if isV3Card(c) {
			r := take(true)
			if k == len(g.Discard)-1 && !c.IsWild() {
				g.CurrentColor = r.Color
			}
			g.Discard[k] = r
		}
	}
	g.DrawPile = pool
	if n := totalCards(g); n != 164 {
		t.Fatalf("estado v2 con %d cartas", n)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(toJSON(t, g)), &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "last_play")
	delete(m, "last_oot")
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEstadoV2SeJuegaHastaElFinal(t *testing.T) {
	games := 0
	for players := MinPlayers; players <= MaxPlayers; players++ {
		for _, timer := range []int{0, 2} {
			for seed := uint64(1); seed <= 8; seed++ {
				data := v2StateJSON(t, players, timer, seed*100+uint64(players))
				if strings.Contains(string(data), `"last_play"`) || strings.Contains(string(data), `"last_oot"`) {
					t.Fatal("el estado v2 contiene metadatos v3")
				}
				var g Game
				if err := json.Unmarshal(data, &g); err != nil {
					t.Fatal(err)
				}
				all := append(append([]Card{}, g.DrawPile...), g.Discard...)
				for _, p := range g.Players {
					all = append(all, p.Hand...)
				}
				for _, c := range all {
					if isV3Card(c) {
						t.Fatalf("el estado v2 contiene una carta v3: %+v", c)
					}
				}
				if g.LastPlay != nil || g.LastPenalty != nil || g.GameMode() != ModeNoMercy {
					t.Fatal("estado v2 mal leido")
				}
				total := totalCards(&g)
				if total != 164 {
					t.Fatalf("total %d", total)
				}
				rng := rand.New(rand.NewPCG(seed, 99))
				now := g.Clock.RefMs
				for actions := 0; g.Phase != PhaseFinished; actions++ {
					if actions > 5000 {
						t.Fatalf("estado v2 (%d jugadores, semilla %d) no termino", players, seed)
					}
					if timer > 0 {
						now += 1500
						g.Tick(now)
						if g.Phase == PhaseFinished {
							break
						}
					}
					seat, a, ok := BotNext(&g, rng)
					if !ok {
						t.Fatalf("BotNext sin accion en fase %s", g.Phase)
					}
					if _, err := g.Apply(seat, a, rng); err != nil {
						t.Fatalf("estado v2: accion ilegal %+v: %v", a, err)
					}
					checkAnimMeta(t, &g, a, "estado v2")
					checkInvariants(t, &g, total, "estado v2")
				}
				checkInvariants(t, &g, total, "estado v2 final")
				games++
			}
		}
	}
	t.Logf("estados v2 jugados hasta el final: %d", games)
}
