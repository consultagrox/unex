package engine

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

func botInits(n int) []PlayerInit {
	inits := make([]PlayerInit, n)
	for i := range inits {
		inits[i] = PlayerInit{Name: testNames[i], IsBot: true}
	}
	return inits
}

// checkInvariants verifica invariantes globales tras cada accion. want es el
// total real de cartas del estado inicial (un estado v2 guardado tiene 164
// cartas aunque el mazo no_mercy actual tenga 176).
func checkInvariants(t *testing.T, g *Game, want int, ctx string) {
	t.Helper()
	if n := totalCards(g); n != want {
		t.Fatalf("%s: total de cartas %d, se esperaban %d", ctx, n, want)
	}
	seen := map[int]bool{}
	for _, cs := range [][]Card{g.DrawPile, g.Discard} {
		for _, c := range cs {
			if seen[c.ID] {
				t.Fatalf("%s: ID repetido %d", ctx, c.ID)
			}
			seen[c.ID] = true
		}
	}
	for _, p := range g.Players {
		for _, c := range p.Hand {
			if seen[c.ID] {
				t.Fatalf("%s: ID repetido %d", ctx, c.ID)
			}
			seen[c.ID] = true
		}
		if p.Eliminated && len(p.Hand) != 0 {
			t.Fatalf("%s: eliminado %s conserva cartas", ctx, p.Name)
		}
		if lim := g.MercyLimit(); !p.Eliminated && lim > 0 && len(p.Hand) >= lim {
			t.Fatalf("%s: %s vivo con %d cartas", ctx, p.Name, len(p.Hand))
		}
		if p.Vulnerable && len(p.Hand) != 1 {
			t.Fatalf("%s: %s vulnerable con %d cartas", ctx, p.Name, len(p.Hand))
		}
	}
	if len(g.Discard) == 0 {
		t.Fatalf("%s: descarte vacio", ctx)
	}
	if g.Phase != PhaseFinished {
		if g.Players[g.Turn].Eliminated {
			t.Fatalf("%s: turno de un eliminado", ctx)
		}
		if a := g.Actor(); !g.validSeat(a) || g.Players[a].Eliminated {
			t.Fatalf("%s: actor invalido %d", ctx, a)
		}
		if !g.CurrentColor.Valid() {
			t.Fatalf("%s: color activo invalido %q", ctx, g.CurrentColor)
		}
		if g.AliveCount() < 2 {
			t.Fatalf("%s: partida sin terminar con %d vivos", ctx, g.AliveCount())
		}
	} else {
		if !g.validSeat(g.Winner) || g.Players[g.Winner].Eliminated {
			t.Fatalf("%s: ganador invalido %d", ctx, g.Winner)
		}
		if len(g.Winners) == 0 || g.Winners[0] != g.Winner {
			t.Fatalf("%s: Winners %v no coincide con Winner %d", ctx, g.Winners, g.Winner)
		}
		switch g.EndReason {
		case EndEmptyHand, EndLastAlive, EndTimeUp:
		default:
			t.Fatalf("%s: EndReason invalido %q", ctx, g.EndReason)
		}
	}
}

// simStats resume una tanda de partidas simuladas.
type simStats struct {
	games, actions, byTime, forcedByTime int
	kinds                                map[EventType]int
	ends                                 map[string]int
}

// runSim juega partidas completas de bots en el modo dado (2..6 jugadores)
// con las reglas opcionales 7/0 dadas (v4).
// Si timerMin > 0 la partida tiene reloj y el tiempo avanza 1-3 s por accion.
// Si una partida no termina en maxActions (ciclo sin salida), se le pone un
// reloj de 1 ms y se cierra con Tick (cuenta en forcedByTime).
func runSim(t *testing.T, mode Mode, house HouseRules, games, maxActions, timerMin int, seedBase uint64) simStats {
	t.Helper()
	st := simStats{games: games, kinds: map[EventType]int{}, ends: map[string]int{}}
	for i := 0; i < games; i++ {
		n := MinPlayers + i%(MaxPlayers-MinPlayers+1)
		rng := rand.New(rand.NewPCG(seedBase+uint64(i)+1, uint64(i)*31+7))
		now := int64(1_700_000_000_000)
		g, _, err := NewGame(botInits(n), Options{Mode: mode, TimerMinutes: timerMin, NowMs: now, Rule7Swap: house.Rule7Swap, Rule0Rotate: house.Rule0Rotate, SpecialWin: !house.NoSpecialWin}, rng)
		if err != nil {
			t.Fatal(err)
		}
		if g.House == nil || *g.House != house || g.Rule7Active() != house.Rule7Swap || g.Rule0Active() != house.Rule0Rotate {
			t.Fatalf("partida %d: reglas opcionales %+v, se esperaban %+v", i, g.House, house)
		}
		if g.GameMode() != mode || totalCards(g) != DeckSizeFor(mode) {
			t.Fatalf("partida %d: modo %s, %d cartas", i, g.Mode, totalCards(g))
		}
		total := totalCards(g)
		actions := 0
		prevRem := g.RemainingMs(now)
		for g.Phase != PhaseFinished {
			if actions >= maxActions {
				// Ciclo sin salida: se cierra por tiempo.
				g.Clock = Clock{Enabled: true, RemainingMs: 1, RefMs: now}
				evs := g.Tick(now + 1000)
				if g.Phase != PhaseFinished || !hasEvent(evs, EvTimeUp, "Se acabo el tiempo") {
					t.Fatalf("partida %d: Tick no cerro la partida", i)
				}
				st.forcedByTime++
				break
			}
			if timerMin > 0 {
				now += int64(1000 + rng.IntN(2001))
				evs := g.Tick(now)
				rem := g.RemainingMs(now)
				if rem > prevRem || rem < 0 {
					t.Fatalf("partida %d: el reloj subio o es negativo (%d -> %d)", i, prevRem, rem)
				}
				prevRem = rem
				for _, e := range evs {
					st.kinds[e.Type]++
				}
				if g.Phase == PhaseFinished {
					checkInvariants(t, g, total, "fin por tiempo")
					break
				}
			}
			seat, a, ok := BotNext(g, rng)
			if !ok {
				t.Fatalf("partida %d: BotNext sin accion en fase %s", i, g.Phase)
			}
			if a.Type == ActPlay && seat != g.Actor() {
				t.Fatalf("partida %d: un bot propuso jugar fuera de turno", i)
			}
			var played Card
			if a.Type == ActPlay {
				for _, c := range g.Players[seat].Hand {
					if c.ID == a.CardID {
						played = c
					}
				}
			}
			pausedBefore := g.Clock.PausedUntilMs
			evs, err := g.Apply(seat, a, rng)
			if err != nil {
				t.Fatalf("partida %d accion %d: BotNext propuso accion ilegal %+v de %d: %v (fase %s)", i, actions, a, seat, err, g.Phase)
			}
			if g.Clock.PausedUntilMs < pausedBefore {
				t.Fatalf("partida %d: la pausa retrocedio", i)
			}
			checkAnimMeta(t, g, a, fmt.Sprintf("partida %d accion %d", i, actions))
			if house.NoSpecialWin && a.Type == ActPlay && g.EndReason == EndEmptyHand && played.Kind != KindNumber {
				t.Fatalf("partida %d: gano con carta especial %+v y la regla lo prohibe", i, played)
			}
			if g.Phase == PhaseChooseSwap && !house.Rule7Swap {
				t.Fatalf("partida %d: fase choose_swap con la regla del 7 apagada", i)
			}
			for _, e := range evs {
				st.kinds[e.Type]++
				if (e.Type == EvSwap && !house.Rule7Swap) || (e.Type == EvRotate && !house.Rule0Rotate) {
					t.Fatalf("partida %d: evento %s con la regla apagada (%+v)", i, e.Type, house)
				}
				if e.Text == "" {
					t.Fatalf("evento sin texto: %+v", e)
				}
			}
			actions++
			checkInvariants(t, g, total, "partida")
		}
		st.actions += actions
		st.ends[g.EndReason]++
		if g.EndReason == EndTimeUp {
			st.byTime++
		}
		if g.Winner == NoSeat || len(g.Winners) == 0 || g.Winners[0] != g.Winner {
			t.Fatalf("partida %d termino sin ganador valido: %d %v", i, g.Winner, g.Winners)
		}
	}
	return st
}

// rulesOn enciende las dos reglas opcionales (comportamiento previo a v4 en no_mercy).
var rulesOn = HouseRules{Rule7Swap: true, Rule0Rotate: true}

func TestSimulacionBotsNoMercy(t *testing.T) {
	st := runSim(t, ModeNoMercy, rulesOn, 300, 5000, 0, 0)
	if st.forcedByTime != 0 || st.byTime != 0 {
		t.Fatalf("no_mercy sin reloj: %d partidas no terminaron", st.forcedByTime)
	}
	// La simulacion debe ejercitar todas las reglas. EvPass no se exige: el
	// robo obligatorio se detiene en una carta jugable y el bot siempre la juega.
	for _, k := range []EventType{EvPlay, EvDraw, EvStackTaken, EvColor, EvSkip, EvReverse, EvSwap, EvRotate, EvRoulette, EvDiscardAll, EvCallLast, EvEliminated, EvReshuffle, EvWin} {
		if st.kinds[k] == 0 {
			t.Errorf("la simulacion nunca produjo eventos %s", k)
		}
	}
	if st.ends[EndEmptyHand] == 0 || st.ends[EndLastAlive] == 0 {
		t.Errorf("finales: %v", st.ends)
	}
	t.Logf("no_mercy: %d partidas, %d acciones, finales %v, eventos: %v", st.games, st.actions, st.ends, st.kinds)
}

func TestSimulacionBotsClassic(t *testing.T) {
	st := runSim(t, ModeClassic, HouseRules{}, 300, 20000, 0, 1000)
	for _, k := range []EventType{EvPlay, EvDraw, EvStackTaken, EvColor, EvSkip, EvReverse, EvPass, EvCallLast, EvWin} {
		if st.kinds[k] == 0 {
			t.Errorf("la simulacion classic nunca produjo eventos %s", k)
		}
	}
	for _, k := range []EventType{EvSwap, EvRotate, EvRoulette, EvDiscardAll, EvEliminated, EvOutOfTurn} {
		if st.kinds[k] != 0 {
			t.Errorf("classic produjo %d eventos %s", st.kinds[k], k)
		}
	}
	if st.games-st.forcedByTime < st.games*9/10 {
		t.Errorf("demasiadas partidas classic cerradas por tiempo: %d", st.forcedByTime)
	}
	t.Logf("classic: %d partidas, %d acciones, cerradas por tiempo tras %d acciones: %d, finales %v, eventos: %v", st.games, st.actions, 20000, st.forcedByTime, st.ends, st.kinds)
}

func TestSimulacionConReloj(t *testing.T) {
	for _, mode := range []Mode{ModeNoMercy, ModeClassic} {
		st := runSim(t, mode, HouseRules{Rule7Swap: mode == ModeNoMercy, Rule0Rotate: mode == ModeNoMercy}, 120, 20000, 2, 5000)
		if st.byTime == 0 || st.byTime == st.games {
			t.Errorf("%s: se esperaban algunas (no todas) partidas terminadas por tiempo: %d de %d", mode, st.byTime, st.games)
		}
		if st.kinds[EvTimeUp] != st.byTime-st.forcedByTime {
			t.Errorf("%s: eventos time_up %d, partidas por tiempo %d", mode, st.kinds[EvTimeUp], st.byTime)
		}
		t.Logf("%s con reloj de 2 min: %d partidas, %d por tiempo (%d forzadas), finales %v", mode, st.games, st.byTime, st.forcedByTime, st.ends)
	}
}

func TestBotAcusaYCanta(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Red, 1), b.num(Red, 2)}, {b.num(Green, 1)}, {b.num(Blue, 1)}}, b.num(Red, 5), b.many(5, Yellow, 9))
	g.Players[0].IsBot = true
	g.Players[2].IsBot = true
	g.Players[1].Vulnerable = true
	g.Players[2].Vulnerable = true
	// (a) el bot vulnerable canta primero.
	seat, a, ok := BotNext(g, newRNG())
	if !ok || seat != 2 || a.Type != ActCallLast {
		t.Fatalf("esperaba que Caro cante: %d %+v", seat, a)
	}
	mustApply(t, g, seat, a)
	// (b) el actor bot acusa al humano vulnerable.
	seat, a, ok = BotNext(g, newRNG())
	if !ok || seat != 0 || a.Type != ActAccuse || a.Target != 1 {
		t.Fatalf("esperaba acusacion a Beto: %d %+v", seat, a)
	}
	mustApply(t, g, seat, a)
	// luego pre-declara con 2 cartas.
	seat, a, _ = BotNext(g, newRNG())
	if seat != 0 || a.Type != ActCallLast {
		t.Fatalf("esperaba pre-declarar: %d %+v", seat, a)
	}
	mustApply(t, g, seat, a)
	seat, a, _ = BotNext(g, newRNG())
	if seat != 0 || a.Type != ActPlay {
		t.Fatalf("esperaba jugar: %d %+v", seat, a)
	}
	mustApply(t, g, seat, a)
	// turno de un humano: no hay accion de bot.
	if _, _, ok := BotNext(g, newRNG()); ok {
		t.Fatal("no debia haber accion de bot en turno humano")
	}
}

func TestBotPrioridades(t *testing.T) {
	b := newCB()
	d2, d4, d10 := b.act(KindDraw2, Blue), b.act(KindDraw4, Green), b.wild(KindDraw10)
	g := mkGame([][]Card{{d10, d4, d2, b.num(Red, 1), b.num(Red, 2)}, {b.num(Green, 1)}}, b.act(KindDraw2, Red), nil)
	g.Players[0].IsBot = true
	g.PendingDraw, g.StackMin = 2, 2
	if _, a, _ := BotNext(g, newRNG()); a.Type != ActPlay || a.CardID != d2.ID {
		t.Fatalf("con acumulado debia apilar la de menor valor: %+v", a)
	}
	g.StackMin = 4
	if _, a, _ := BotNext(g, newRNG()); a.Type != ActPlay || a.CardID != d4.ID {
		t.Fatalf("con min 4 debia apilar +4: %+v", a)
	}
	g.StackMin = 11
	if _, a, _ := BotNext(g, newRNG()); a.Type != ActDraw {
		t.Fatalf("sin carta apilable debia robar: %+v", a)
	}
	// Sin acumulado prefiere numeros sobre acciones y comodines.
	g.PendingDraw, g.StackMin = 0, 0
	_, a, _ := BotNext(g, newRNG())
	if a.Type != ActPlay || (a.CardID != g.Players[0].Hand[3].ID && a.CardID != g.Players[0].Hand[4].ID) {
		t.Fatalf("debia preferir numero: %+v", a)
	}
	// Elegir color: el mas frecuente.
	g.Phase = PhaseChooseColor
	if _, a, _ := BotNext(g, newRNG()); a.Type != ActChooseColor || a.Color != Red {
		t.Fatalf("color mas frecuente: %+v", a)
	}
	// Intercambio: rival con menos cartas.
	g2 := mkGame([][]Card{{b.num(Red, 1)}, {b.num(Red, 2), b.num(Red, 3)}, {b.num(Red, 4)}}, b.num(Red, 7), nil)
	g2.Players[0].IsBot = true
	g2.Phase = PhaseChooseSwap
	if _, a, _ := BotNext(g2, newRNG()); a.Type != ActChooseSwap || a.Target != 2 {
		t.Fatalf("swap: %+v", a)
	}
	// Ya robo y no puede: pasa.
	g3 := mkGame([][]Card{{b.num(Blue, 1), b.num(Blue, 2), b.num(Blue, 3)}, {b.num(Red, 2)}}, b.num(Red, 7), nil)
	g3.Players[0].IsBot = true
	if _, a, _ := BotNext(g3, newRNG()); a.Type != ActDraw {
		t.Fatalf("debia robar: %+v", a)
	}
	g3.DrewThisTurn = true
	if _, a, _ := BotNext(g3, newRNG()); a.Type != ActPass {
		t.Fatalf("debia pasar: %+v", a)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 43))
	g, _, err := NewGame(botInits(4), Options{}, rng)
	if err != nil {
		t.Fatal(err)
	}
	// Avanzar hasta 40 acciones sin llegar al final (la accion que terminaria
	// la partida se descarta, asi el test no depende de la semilla).
	for i := 0; i < 40; i++ {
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
	if g.Phase == PhaseFinished {
		t.Fatal("la partida no deberia terminar tan rapido con esta semilla")
	}
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var back Game
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	data2, _ := json.Marshal(&back)
	if string(data) != string(data2) {
		t.Fatalf("round-trip distinto:\n%s\n%s", data, data2)
	}
	if back.Winner != NoSeat || back.Turn != g.Turn || back.Direction != g.Direction || back.CurrentColor != g.CurrentColor || back.Phase != g.Phase {
		t.Fatal("campos perdidos en round-trip")
	}
	if strings.Contains(string(data), `"winner":-1`) == false || strings.Contains(string(data), `"roulette":`) == false {
		t.Fatalf("Winner/RouletteSeat deben serializarse: %s", data)
	}
	if !reflect.DeepEqual(g.Players[0].Hand, back.Players[0].Hand) || !reflect.DeepEqual(g.DrawPile, back.DrawPile) {
		t.Fatal("cartas distintas tras round-trip")
	}
	// Continuar ambas copias con la misma semilla debe dar el mismo resultado.
	r1, r2 := rand.New(rand.NewPCG(9, 9)), rand.New(rand.NewPCG(9, 9))
	for i := 0; i < 200 && g.Phase != PhaseFinished; i++ {
		s1, a1, _ := BotNext(g, r1)
		s2, a2, _ := BotNext(&back, r2)
		if s1 != s2 || a1 != a2 {
			t.Fatalf("divergencia en accion %d", i)
		}
		if _, err := g.Apply(s1, a1, r1); err != nil {
			t.Fatal(err)
		}
		if _, err := back.Apply(s2, a2, r2); err != nil {
			t.Fatal(err)
		}
	}
	if toJSON(t, g) != toJSON(t, &back) {
		t.Fatal("estado divergente tras continuar")
	}
}

func TestCloneEsProfundo(t *testing.T) {
	g, _, _ := NewGame(botInits(3), Options{}, newRNG())
	c := g.Clone()
	c.Players[0].Hand[0].Number = 99
	c.DrawPile[0].Number = 99
	c.Discard[0].Number = 99
	c.Players[1].Name = "X"
	if g.Players[0].Hand[0].Number == 99 || g.DrawPile[0].Number == 99 || g.Discard[0].Number == 99 || g.Players[1].Name == "X" {
		t.Fatal("Clone comparte memoria con el original")
	}
}
