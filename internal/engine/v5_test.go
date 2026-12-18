package engine

import (
	"math/rand/v2"
	"testing"
)

// withTurn activa el temporizador de turno (ms) con el plazo a partir de ref.
func withTurn(g *Game, turnMs, ref int64) *Game {
	g.Clock.RefMs = ref
	g.TurnMs = turnMs
	g.TurnDeadlineMs = ref + turnMs
	return g
}

func TestTurnoNewGameOpciones(t *testing.T) {
	ps := []PlayerInit{{Name: "Ana"}, {Name: "Beto"}}
	g, _, err := NewGame(ps, Options{Mode: ModeClassic, TurnSeconds: 30, NowMs: 1000}, newRNG())
	if err != nil {
		t.Fatal(err)
	}
	if !g.TurnTimerOn() || g.TurnMs != 30000 || g.TurnDeadlineMs != 31000 {
		t.Fatalf("temporizador = %d/%d", g.TurnMs, g.TurnDeadlineMs)
	}
	if got := g.TurnLeftMs(11000); got != 20000 {
		t.Fatalf("TurnLeftMs = %d, se esperaba 20000", got)
	}
	if g.TurnExpired(30999) || !g.TurnExpired(31000) {
		t.Fatal("TurnExpired no respeta el plazo")
	}
	g2, _, _ := NewGame(ps, Options{Mode: ModeClassic, NowMs: 1000}, newRNG())
	if g2.TurnTimerOn() || g2.TurnLeftMs(1000) != -1 || g2.TurnExpired(1<<40) {
		t.Fatal("sin TurnSeconds no debe haber temporizador")
	}
	if _, ok := g2.ExpireTurn(newRNG()); ok {
		t.Fatal("ExpireTurn sin temporizador no debe hacer nada")
	}
}

func TestTurnoVenceSinAcumulado(t *testing.T) {
	b := newCB()
	g := withTurn(mkGame([][]Card{{b.num(Red, 1), b.num(Blue, 2)}, {b.num(Green, 3)}, {b.num(Green, 4)}},
		b.num(Yellow, 5), b.many(10, Yellow, 7)), 30000, 1000)
	if _, ok := g.ExpireTurn(newRNG()); ok {
		t.Fatal("no debe vencer antes del plazo")
	}
	g.Tick(31000)
	before := totalCards(g)
	evs, ok := g.ExpireTurn(newRNG())
	if !ok || !hasEvent(evs, EvTurnTimeout, "Ana se quedo sin tiempo") {
		t.Fatalf("ExpireTurn = %v %+v", ok, evs)
	}
	if n := len(g.Players[0].Hand); n != 3 {
		t.Fatalf("Ana tiene %d cartas, se esperaban 3 (2 + 1 de castigo)", n)
	}
	if g.Turn != 1 || g.Phase != PhasePlay {
		t.Fatalf("turno %d fase %s, se esperaba Beto en play", g.Turn, g.Phase)
	}
	if g.TurnDeadlineMs != 61000 {
		t.Fatalf("plazo nuevo = %d, se esperaba 61000", g.TurnDeadlineMs)
	}
	if totalCards(g) != before {
		t.Fatal("cambio el total de cartas")
	}
}

func TestTurnoVenceConAcumulado(t *testing.T) {
	b := newCB()
	g := withTurn(mkGame([][]Card{{b.num(Red, 1)}, {b.num(Green, 3)}}, b.act(KindDraw2, Red), b.many(10, Yellow, 7)), 30000, 0)
	g.PendingDraw, g.StackMin = 4, 2
	g.Tick(30000)
	evs, ok := g.ExpireTurn(newRNG())
	if !ok || !hasEvent(evs, EvStackTaken, "+4 y +1 de castigo") {
		t.Fatalf("eventos: %+v", evs)
	}
	if n := len(g.Players[0].Hand); n != 6 {
		t.Fatalf("Ana tiene %d cartas, se esperaban 1 + 4 + 1", n)
	}
	if g.PendingDraw != 0 || g.Turn != 1 {
		t.Fatalf("acumulado %d turno %d", g.PendingDraw, g.Turn)
	}
	// Robo de 5 cartas: el reloj se pausa y el plazo nuevo empieza al final.
	if g.Clock.PausedUntilMs != 30000+5*DrawPauseMsPerCard || g.TurnDeadlineMs != g.Clock.PausedUntilMs+30000 {
		t.Fatalf("pausa %d plazo %d", g.Clock.PausedUntilMs, g.TurnDeadlineMs)
	}
}

func TestTurnoVenceEligiendoColor(t *testing.T) {
	b := newCB()
	g := withTurn(mkGame([][]Card{{b.num(Blue, 1), b.num(Blue, 2), b.num(Red, 3)}, {b.num(Green, 3)}}, b.num(Yellow, 5), b.many(5, Yellow, 7)), 30000, 0)
	g.Phase = PhaseChooseColor
	g.Tick(30000)
	evs, ok := g.ExpireTurn(newRNG())
	if !ok || !hasEvent(evs, EvColor, "Azul") {
		t.Fatalf("eventos: %+v", evs)
	}
	if g.CurrentColor != Blue || g.Turn != 1 || g.Phase != PhasePlay || len(g.Players[0].Hand) != 4 {
		t.Fatalf("color %s turno %d fase %s mano %d", g.CurrentColor, g.Turn, g.Phase, len(g.Players[0].Hand))
	}
}

func TestTurnoVenceIntercambioYRuleta(t *testing.T) {
	b := newCB()
	g := withTurn(mkGame([][]Card{{b.num(Blue, 1)}, {b.num(Green, 3), b.num(Green, 4)}}, b.num(Yellow, 7), b.many(5, Yellow, 7)), 30000, 0)
	g.Phase = PhaseChooseSwap
	g.Tick(30000)
	if _, ok := g.ExpireTurn(newRNG()); !ok {
		t.Fatal("no vencio el intercambio")
	}
	if len(g.Players[0].Hand) != 2 || len(g.Players[1].Hand) != 2 || g.Turn != 1 {
		t.Fatalf("manos %d/%d turno %d: no debe intercambiar", len(g.Players[0].Hand), len(g.Players[1].Hand), g.Turn)
	}

	// Ruleta: la victima (Beto) agota su tiempo.
	b = newCB()
	draw := []Card{b.num(Red, 1), b.num(Yellow, 1), b.num(Green, 1), b.num(Blue, 1)}
	g = withTurn(mkGame([][]Card{{b.num(Blue, 1)}, {b.num(Green, 3)}, {b.num(Green, 4)}}, b.wild(KindColorRoulette), draw), 30000, 0)
	g.Phase, g.RouletteSeat = PhaseRoulette, 1
	g.Tick(30000)
	evs, ok := g.ExpireTurn(newRNG())
	if !ok || !hasEvent(evs, EvRoulette, "Ruleta: Beto elige") {
		t.Fatalf("eventos: %+v", evs)
	}
	if g.Turn != 2 || g.Phase != PhasePlay || g.RouletteSeat != NoSeat || len(g.Players[1].Hand) < 3 {
		t.Fatalf("turno %d fase %s ruleta %d mano %d", g.Turn, g.Phase, g.RouletteSeat, len(g.Players[1].Hand))
	}
}

func TestTurnoVenceEliminaPorPiedad(t *testing.T) {
	b := newCB()
	g := withTurn(mkGame([][]Card{b.many(29, Blue, 1), {b.num(Green, 3)}, {b.num(Green, 4)}}, b.num(Yellow, 5), b.many(5, Yellow, 7)), 30000, 0)
	g.Tick(30000)
	evs, ok := g.ExpireTurn(newRNG())
	if !ok || !hasEvent(evs, EvEliminated, "Ana") {
		t.Fatalf("eventos: %+v", evs)
	}
	if !g.Players[0].Eliminated || g.Turn != 1 {
		t.Fatalf("eliminado %v turno %d", g.Players[0].Eliminated, g.Turn)
	}
}

func TestTurnoPlazoSeRenuevaConApply(t *testing.T) {
	b := newCB()
	g := withTurn(mkGame([][]Card{{b.num(Red, 1), b.num(Red, 2)}, {b.num(Green, 3), b.num(Red, 4)}, {b.num(Green, 4)}},
		b.num(Red, 5), b.many(5, Yellow, 7)), 30000, 0)
	g.OutOfTurnPenalty = true

	// Acusar/precoz de otro no renueva el plazo del Actor.
	g.Tick(10000)
	mustApply(t, g, 1, play(g.Players[1].Hand[0].ID))
	if g.TurnDeadlineMs != 30000+2*DrawPauseMsPerCard {
		t.Fatalf("precoz: plazo %d, se esperaba 30000 corrido por la pausa", g.TurnDeadlineMs)
	}
	// Jugar pasa el turno: plazo nuevo para Beto.
	g.Tick(20000)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	if g.Turn != 1 || g.TurnDeadlineMs != 50000 {
		t.Fatalf("turno %d plazo %d, se esperaba 1 y 50000", g.Turn, g.TurnDeadlineMs)
	}
	// Robar sin pasar el turno (classic roba 1): plazo nuevo.
	g.Mode = ModeClassic
	g.Tick(25000)
	mustApply(t, g, 1, Action{Type: ActDraw})
	if g.Turn != 1 || !g.DrewThisTurn || g.TurnDeadlineMs != 55000 {
		t.Fatalf("turno %d robo %v plazo %d", g.Turn, g.DrewThisTurn, g.TurnDeadlineMs)
	}
	if got := g.TurnLeftMs(25000); got != 30000 {
		t.Fatalf("TurnLeftMs = %d", got)
	}
}

func TestTurnoBotsYSimulacion(t *testing.T) {
	// Partidas de solo bots con temporizador y vencimientos al azar: las
	// invariantes se mantienen y toda partida termina.
	for seed := uint64(1); seed <= 40; seed++ {
		rng := rand.New(rand.NewPCG(seed, seed*7919))
		ps := []PlayerInit{{Name: "A", IsBot: true}, {Name: "B", IsBot: true}, {Name: "C", IsBot: true}}
		mode := ModeNoMercy
		if seed%2 == 0 {
			mode = ModeClassic
		}
		g, _, err := NewGame(ps, Options{Mode: mode, TurnSeconds: 30, Rule7Swap: true, Rule0Rotate: true}, rng)
		if err != nil {
			t.Fatal(err)
		}
		total := totalCards(g)
		now := int64(0)
		for step := 0; step < 5000 && g.Phase != PhaseFinished; step++ {
			if (step+int(seed))%7 == 0 {
				now = g.TurnDeadlineMs
				g.Tick(now)
				if _, ok := g.ExpireTurn(rng); !ok {
					t.Fatalf("seed %d: no vencio en el plazo", seed)
				}
			} else {
				now += 500
				g.Tick(now)
				seat, a, ok := BotNext(g, rng)
				if !ok {
					t.Fatalf("seed %d: bot sin accion en fase %s", seed, g.Phase)
				}
				if _, err := g.Apply(seat, a, rng); err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
			}
			if totalCards(g) != total {
				t.Fatalf("seed %d: total de cartas %d != %d", seed, totalCards(g), total)
			}
			if g.Phase != PhaseFinished && g.TurnDeadlineMs <= g.Clock.RefMs {
				t.Fatalf("seed %d: plazo %d no posterior a ahora %d", seed, g.TurnDeadlineMs, g.Clock.RefMs)
			}
		}
		if g.Phase != PhaseFinished {
			t.Fatalf("seed %d: la partida no termino", seed)
		}
	}
}

func TestNextAliveAndPlayerName(t *testing.T) {
	g := &Game{Players: []Player{{Name: "A"}, {Name: "B", Eliminated: true}, {Name: "C"}}}
	if got := g.NextAlive(0, 1); got != 2 {
		t.Fatalf("NextAlive(0,+1) = %d", got)
	}
	if got := g.NextAlive(0, -1); got != 2 {
		t.Fatalf("NextAlive(0,-1) = %d", got)
	}
	if got := g.NextAlive(2, 5); got != 0 {
		t.Fatalf("NextAlive(2,+5) = %d", got)
	}
	if got := g.NextAlive(7, 1); got != 7 {
		t.Fatalf("asiento invalido = %d", got)
	}
	if g.PlayerName(2) != "C" || g.PlayerName(-1) != "?" {
		t.Fatalf("PlayerName")
	}
}

// ---------- v7: ganar con carta especial (regla opcional) ----------

func TestSpecialWinRule(t *testing.T) {
	skip := Card{ID: 1, Kind: KindSkip, Color: Red}
	num := Card{ID: 2, Kind: KindNumber, Color: Red, Number: 4}
	wild := Card{ID: 3, Kind: KindWild}
	disc := Card{ID: 4, Kind: KindDiscardAll, Color: Red}
	red9 := Card{ID: 5, Kind: KindNumber, Color: Red, Number: 9}
	mk := func(noSpecial bool, hand ...Card) *Game {
		g := &Game{
			Players: []Player{
				{Seat: 0, Name: "A", Hand: hand},
				{Seat: 1, Name: "B", Hand: []Card{{ID: 50, Kind: KindNumber, Color: Blue, Number: 1}}},
			},
			Discard:      []Card{{ID: 99, Kind: KindNumber, Color: Red, Number: 3}},
			DrawPile:     []Card{{ID: 60, Kind: KindNumber, Color: Green, Number: 2}},
			CurrentColor: Red,
			Direction:    1,
			Phase:        PhasePlay,
			Mode:         ModeNoMercy,
			House:        &HouseRules{NoSpecialWin: noSpecial},
			RouletteSeat: NoSeat,
			Winner:       NoSeat,
		}
		return g
	}
	// Regla apagada (por defecto en salas nuevas): la ultima carta especial no se juega.
	g := mk(true, skip)
	if g.SpecialWinAllowed() || g.CanPlay(0, skip) || !g.SpecialLastBlocked(0, skip) {
		t.Fatal("con la regla apagada el salto final no debe ser jugable")
	}
	if _, err := g.Apply(0, Action{Type: ActPlay, CardID: skip.ID}, newRNG()); err == nil {
		t.Fatal("Apply acepto ganar con carta especial")
	}
	if g := mk(true, wild); g.CanPlay(0, wild) {
		t.Fatal("comodin final jugable")
	}
	// Con mas cartas la especial se juega normalmente.
	if g := mk(true, skip, num); !g.CanPlay(0, skip) {
		t.Fatal("salto no final bloqueado")
	}
	// Descartar todo que vaciaria la mano tambien cuenta como ultima carta.
	if g := mk(true, disc, red9); g.CanPlay(0, disc) {
		t.Fatal("descartar todo que vacia la mano es jugable")
	}
	if g := mk(true, disc, red9, Card{ID: 6, Kind: KindNumber, Color: Blue, Number: 9}); !g.CanPlay(0, disc) {
		t.Fatal("descartar todo que no vacia la mano bloqueado")
	}
	// Con un numero si se gana.
	g = mk(true, num)
	if _, err := g.Apply(0, Action{Type: ActPlay, CardID: num.ID}, newRNG()); err != nil || g.Winner != 0 {
		t.Fatalf("ganar con numero: %v winner %d", err, g.Winner)
	}
	// Regla encendida: se gana con la especial.
	g = mk(false, skip)
	if _, err := g.Apply(0, Action{Type: ActPlay, CardID: skip.ID}, newRNG()); err != nil || g.Winner != 0 {
		t.Fatalf("ganar con especial permitido: %v winner %d", err, g.Winner)
	}
	// Estado viejo sin House: se permite (comportamiento previo).
	g = mk(false, skip)
	g.House = nil
	if !g.SpecialWinAllowed() || !g.CanPlay(0, skip) {
		t.Fatal("estado legado debe permitir ganar con especial")
	}
	// NewGame: por defecto prohibido; con la opcion, permitido.
	ng, _, _ := NewGame(botInits(2), Options{}, newRNG())
	if ng.SpecialWinAllowed() {
		t.Fatal("NewGame por defecto permite ganar con especial")
	}
	ng, _, _ = NewGame(botInits(2), Options{SpecialWin: true}, newRNG())
	if !ng.SpecialWinAllowed() {
		t.Fatal("NewGame con SpecialWin no lo permite")
	}
}

func TestSimulacionSinGanarConEspecial(t *testing.T) {
	for mi, mode := range []Mode{ModeNoMercy, ModeClassic} {
		maxActions := 5000
		if mode == ModeClassic {
			maxActions = 20000
		}
		st := runSim(t, mode, HouseRules{NoSpecialWin: true}, 120, maxActions, 0, uint64(70000+1000*mi))
		if st.ends[EndEmptyHand] == 0 {
			t.Errorf("%s: ninguna partida termino por mano vacia", mode)
		}
	}
}
