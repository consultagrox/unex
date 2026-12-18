package engine

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"testing"
)

// withLimit activa un limite de 30 s con el plazo en deadline y el reloj en ref.
func withLimit(g *Game, ref, deadline int64) *Game {
	g.TurnLimitMs = 30000
	g.TurnDeadlineMs = deadline
	g.Clock.RefMs = ref
	return g
}

func TestTurnLimitNewGame(t *testing.T) {
	players := []PlayerInit{{Name: "Ana"}, {Name: "Beto"}}
	g, _, err := NewGame(players, Options{Mode: ModeClassic, NowMs: 1000, TurnSeconds: 30}, newRNG())
	if err != nil {
		t.Fatal(err)
	}
	if g.TurnLimitMs != 30000 || g.TurnDeadlineMs != 31000 {
		t.Fatalf("limite %d plazo %d; quiero 30000 y 31000", g.TurnLimitMs, g.TurnDeadlineMs)
	}
	if got := g.TurnLeftMs(11000); got != 20000 {
		t.Errorf("TurnLeftMs(11000) = %d; quiero 20000", got)
	}
	if got := g.TurnLeftMs(99000); got != 0 {
		t.Errorf("TurnLeftMs vencido = %d; quiero 0", got)
	}
	if g.TurnExpired(30999) || !g.TurnExpired(31000) {
		t.Error("TurnExpired no vence justo en el plazo")
	}

	g, _, _ = NewGame(players, Options{Mode: ModeClassic, NowMs: 1000}, newRNG())
	if g.TurnLeftMs(5000) != -1 || g.TurnExpired(1<<50) {
		t.Error("sin limite: TurnLeftMs debe ser -1 y nunca vencer")
	}
}

func TestTurnTimeoutNotExpired(t *testing.T) {
	b := newCB()
	g := withLimit(mkGame([][]Card{{b.num(Red, 3)}, {b.num(Red, 4)}}, b.num(Blue, 5), nil), 1000, 31000)
	if _, err := g.TimeoutTurn(newRNG()); !errors.Is(err, ErrTurnNotExpired) {
		t.Fatalf("antes del plazo: err = %v; quiero ErrTurnNotExpired", err)
	}
	g.TurnLimitMs = 0
	g.Clock.RefMs = 99000
	if _, err := g.TimeoutTurn(newRNG()); !errors.Is(err, ErrTurnNotExpired) {
		t.Fatalf("sin limite: err = %v; quiero ErrTurnNotExpired", err)
	}
}

// Turno normal sin robar: roba (hasta poder jugar en no_mercy) y pasa.
func TestTurnTimeoutDrawsAndPasses(t *testing.T) {
	b := newCB()
	hands := [][]Card{{b.num(Red, 3)}, {b.num(Red, 4)}, {b.num(Red, 6)}}
	draw := []Card{b.num(Green, 8), b.num(Blue, 9), b.num(Green, 1)} // tope = ultimo
	g := withLimit(mkGame(hands, b.num(Blue, 5), draw), 1000, 31000)
	g.Tick(31000)
	evs, err := g.TimeoutTurn(newRNG())
	if err != nil {
		t.Fatal(err)
	}
	if g.Turn != 1 || g.Phase != PhasePlay || g.DrewThisTurn {
		t.Fatalf("turno %d fase %s drew %v; quiero turno de Beto", g.Turn, g.Phase, g.DrewThisTurn)
	}
	if n := len(g.Players[0].Hand); n != 3 {
		t.Errorf("Ana tiene %d cartas; quiero 3 (robo 2 hasta la jugable)", n)
	}
	if len(evs) == 0 || evs[0] != (Event{Type: EvTurnTimeout, Seat: 0, Text: "Ana se quedo sin tiempo"}) {
		t.Errorf("primer evento %+v; quiero el de tiempo agotado", evs)
	}
	n := g.LastNotice
	if n == nil || n.Kind != NoticeTimeout || n.Actor != 0 || n.N != 2 || n.AtMs != 31000 {
		t.Errorf("aviso %+v; quiero timeout de Ana con N=2", n)
	}
	if want := max(int64(31000), g.Clock.PausedUntilMs) + 30000; g.TurnDeadlineMs != want {
		t.Errorf("plazo de Beto %d; quiero %d (tras la pausa de robo)", g.TurnDeadlineMs, want)
	}
}

func TestTurnTimeoutAlreadyDrewPasses(t *testing.T) {
	b := newCB()
	g := withLimit(mkGame([][]Card{{b.num(Blue, 3), b.num(Red, 1)}, {b.num(Red, 4)}}, b.num(Blue, 5), []Card{b.num(Red, 2)}), 1000, 31000)
	g.DrewThisTurn = true
	g.Tick(40000)
	if _, err := g.TimeoutTurn(newRNG()); err != nil {
		t.Fatal(err)
	}
	if g.Turn != 1 || len(g.Players[0].Hand) != 2 {
		t.Fatalf("turno %d, Ana %d cartas; quiero pase sin robar", g.Turn, len(g.Players[0].Hand))
	}
	if n := g.LastNotice; n == nil || n.Kind != NoticeTimeout || n.N != 0 {
		t.Errorf("aviso %+v; quiero timeout con N=0", n)
	}
}

func TestTurnTimeoutTakesStack(t *testing.T) {
	b := newCB()
	g := withLimit(mkGame([][]Card{{b.num(Red, 3)}, {b.num(Red, 4)}}, b.act(KindDraw2, Blue), b.many(6, Green, 1)), 1000, 31000)
	g.PendingDraw = 4
	g.Tick(31000)
	if _, err := g.TimeoutTurn(newRNG()); err != nil {
		t.Fatal(err)
	}
	if g.Turn != 1 || g.PendingDraw != 0 || len(g.Players[0].Hand) != 5 {
		t.Fatalf("turno %d pendiente %d Ana %d; quiero acumulado robado", g.Turn, g.PendingDraw, len(g.Players[0].Hand))
	}
	if n := g.LastNotice; n == nil || n.Kind != NoticeTimeout || n.N != 4 {
		t.Errorf("aviso %+v; quiero timeout con N=4", n)
	}
}

func TestTurnTimeoutChoosesColor(t *testing.T) {
	b := newCB()
	g := withLimit(mkGame([][]Card{{b.num(Green, 3), b.num(Green, 1), b.num(Red, 2)}, {b.num(Red, 4)}}, b.wild(KindWild), nil), 1000, 31000)
	g.Phase = PhaseChooseColor
	g.Tick(31000)
	if _, err := g.TimeoutTurn(newRNG()); err != nil {
		t.Fatal(err)
	}
	if g.CurrentColor != Green || g.Phase != PhasePlay || g.Turn != 1 {
		t.Fatalf("color %s fase %s turno %d; quiero verde y turno de Beto", g.CurrentColor, g.Phase, g.Turn)
	}
}

// Si el robo por tiempo elimina al jugador (Piedad), el aviso es el de eliminado.
func TestTurnTimeoutEliminatedNoticeWins(t *testing.T) {
	b := newCB()
	hands := [][]Card{b.many(MercyLimitNoMercy-1, Red, 3), {b.num(Red, 4)}, {b.num(Red, 6)}}
	g := withLimit(mkGame(hands, b.num(Blue, 5), []Card{b.num(Green, 1)}), 1000, 31000)
	g.Tick(31000)
	if _, err := g.TimeoutTurn(newRNG()); err != nil {
		t.Fatal(err)
	}
	if !g.Players[0].Eliminated {
		t.Fatal("Ana deberia quedar eliminada al llegar al limite")
	}
	if n := g.LastNotice; n == nil || n.Kind != NoticeEliminated {
		t.Errorf("aviso %+v; quiero eliminado", n)
	}
}

// El plazo se reinicia cuando actua el del turno o cambia el turno, pero no
// por acciones de otros jugadores.
func TestTurnDeadlineResets(t *testing.T) {
	b := newCB()
	hands := [][]Card{{b.num(Blue, 3), b.num(Red, 1)}, {b.num(Red, 4), b.num(Red, 7)}}
	g := withLimit(mkGame(hands, b.num(Blue, 5), b.many(4, Green, 1)), 1000, 31000)
	g.Tick(5000)
	if _, err := g.Apply(0, Action{Type: ActPlay, CardID: hands[0][0].ID}, newRNG()); err != nil {
		t.Fatal(err)
	}
	if g.TurnDeadlineMs != 35000 {
		t.Fatalf("plazo de Beto %d; quiero 35000", g.TurnDeadlineMs)
	}
	// Ana (fuera de turno) canta ULTIMA con 1 carta: no reinicia el plazo de Beto.
	g.Tick(10000)
	if _, err := g.Apply(0, Action{Type: ActCallLast}, newRNG()); err != nil {
		t.Fatal(err)
	}
	if g.TurnDeadlineMs != 35000 {
		t.Fatalf("accion ajena movio el plazo a %d", g.TurnDeadlineMs)
	}
	// Beto roba: sigue siendo su turno, plazo nuevo desde el robo.
	g.Tick(20000)
	if _, err := g.Apply(1, Action{Type: ActDraw}, newRNG()); err != nil {
		t.Fatal(err)
	}
	if want := max(int64(20000), g.Clock.PausedUntilMs) + 30000; g.TurnDeadlineMs != want {
		t.Fatalf("plazo tras robar %d; quiero %d", g.TurnDeadlineMs, want)
	}
}

func TestTurnLimitJSONAndOldState(t *testing.T) {
	b := newCB()
	g := withLimit(mkGame([][]Card{{b.num(Red, 3)}, {b.num(Red, 4)}}, b.num(Blue, 5), nil), 1000, 31000)
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var back Game
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.TurnLimitMs != 30000 || back.TurnDeadlineMs != 31000 {
		t.Fatalf("ida y vuelta: %d/%d", back.TurnLimitMs, back.TurnDeadlineMs)
	}
	g.TurnLimitMs, g.TurnDeadlineMs = 0, 0
	raw, _ = json.Marshal(g)
	var old Game
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	if old.TurnLeftMs(5000) != -1 {
		t.Error("estado sin limite debe seguir sin limite")
	}
}

// Partidas de bots en las que una de cada cuatro veces el turno vence: los
// invariantes se mantienen y el plazo siguiente siempre queda en el futuro.
func TestSimTurnTimeouts(t *testing.T) {
	timeouts := 0
	for i := 0; i < 60; i++ {
		mode := ModeNoMercy
		if i%2 == 1 {
			mode = ModeClassic
		}
		rng := rand.New(rand.NewPCG(uint64(i)+99, 5))
		now := int64(1_700_000_000_000)
		g, _, err := NewGame(botInits(2+i%5), Options{Mode: mode, NowMs: now, TurnSeconds: 15, Rule7Swap: i%3 == 0, Rule0Rotate: i%4 == 0}, rng)
		if err != nil {
			t.Fatal(err)
		}
		total := totalCards(g)
		for a := 0; g.Phase != PhaseFinished && a < 3000; a++ {
			if rng.IntN(4) == 0 {
				now = max(now, g.TurnDeadlineMs) + int64(rng.IntN(500))
				g.Tick(now)
				if _, err := g.TimeoutTurn(rng); err != nil {
					t.Fatalf("partida %d: TimeoutTurn en fase %s: %v", i, g.Phase, err)
				}
				timeouts++
				if g.Phase != PhaseFinished && g.TurnDeadlineMs <= now {
					t.Fatalf("partida %d: plazo %d no queda en el futuro (%d)", i, g.TurnDeadlineMs, now)
				}
				checkInvariants(t, g, total, "vencimiento")
				continue
			}
			now += 200
			g.Tick(now)
			seat, act, ok := BotNext(g, rng)
			if !ok {
				t.Fatalf("partida %d: sin accion en fase %s", i, g.Phase)
			}
			if _, err := g.Apply(seat, act, rng); err != nil {
				t.Fatalf("partida %d: %v", i, err)
			}
			checkInvariants(t, g, total, "partida")
		}
	}
	if timeouts < 500 {
		t.Fatalf("solo %d vencimientos simulados", timeouts)
	}
}
