package engine

import (
	"encoding/json"
	"testing"
)

// wantNotice compara LastNotice con lo esperado (AtMs = Clock.RefMs).
func wantNotice(t *testing.T, g *Game, want NoticeInfo) {
	t.Helper()
	if g.LastNotice == nil {
		t.Fatalf("LastNotice nil, quiero %+v", want)
	}
	want.AtMs = g.Clock.RefMs
	if *g.LastNotice != want {
		t.Fatalf("LastNotice = %+v, quiero %+v", *g.LastNotice, want)
	}
}

func TestNoticeSkip(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.act(KindSkip, Red), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	g.Clock.RefMs = 5000
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	wantNotice(t, g, NoticeInfo{Kind: NoticeSkip, Actor: 0, Target: 1})
}

func TestNoticeReverseTwoPlayersIsSkip(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.act(KindReverse, Red), b.num(Red, 1)}, {b.num(Blue, 2)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	wantNotice(t, g, NoticeInfo{Kind: NoticeSkip, Actor: 0, Target: 1})

	g = mkGame([][]Card{{b.act(KindReverse, Red), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	wantNotice(t, g, NoticeInfo{Kind: NoticeReverse, Actor: 0, Target: NoSeat})
}

func TestNoticeSkipAll(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.act(KindSkipAll, Red), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	wantNotice(t, g, NoticeInfo{Kind: NoticeSkipAll, Actor: 0, Target: NoSeat})
}

func TestNoticeDiscardAll(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.act(KindDiscardAll, Red), b.num(Red, 1), b.num(Red, 2), b.num(Blue, 3)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	wantNotice(t, g, NoticeInfo{Kind: NoticeDiscardAll, Actor: 0, Target: NoSeat, N: 2})
}

func TestNoticeRotate(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Red, 0), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	g.House = &HouseRules{Rule0Rotate: true}
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	wantNotice(t, g, NoticeInfo{Kind: NoticeRotate, Actor: 0, Target: NoSeat})
}

func TestNoticeCallLast(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Red, 1), b.num(Red, 2)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, Action{Type: ActCallLast})
	wantNotice(t, g, NoticeInfo{Kind: NoticeCallLast, Actor: 0, Target: NoSeat})
}

func TestNoticeStackColored(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.act(KindDraw4, Red), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	wantNotice(t, g, NoticeInfo{Kind: NoticeStack, Actor: 0, Target: 1, N: 4})
}

func TestNoticeStackWildOnColorChoice(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.wild(KindDraw6), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	if g.LastNotice != nil && g.LastNotice.Kind == NoticeStack {
		t.Fatalf("el +6 no debe avisar stack antes de elegir color: %+v", *g.LastNotice)
	}
	mustApply(t, g, 0, Action{Type: ActChooseColor, Color: Blue})
	wantNotice(t, g, NoticeInfo{Kind: NoticeStack, Actor: 0, Target: 1, N: 6, Color: Blue})

	g = mkGame([][]Card{{b.wild(KindWild), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	g.Mode = ModeClassic
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	mustApply(t, g, 0, Action{Type: ActChooseColor, Color: Blue})
	wantNotice(t, g, NoticeInfo{Kind: NoticeColor, Actor: 0, Target: NoSeat, Color: Blue})
}

func TestNoticeStackTaken(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Blue, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.act(KindDraw4, Red), b.many(10, Green, 7))
	g.PendingDraw, g.StackMin = 4, 4
	mustApply(t, g, 0, Action{Type: ActDraw})
	wantNotice(t, g, NoticeInfo{Kind: NoticeStackTaken, Actor: 0, Target: NoSeat, N: 4})
}

func TestNoticeStackTakenEliminates(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{b.many(28, Blue, 1), {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.act(KindDraw4, Red), b.many(10, Green, 7))
	g.PendingDraw, g.StackMin = 4, 4
	mustApply(t, g, 0, Action{Type: ActDraw})
	wantNotice(t, g, NoticeInfo{Kind: NoticeEliminated, Actor: 0, Target: NoSeat, N: 30})
}

func TestNoticeRoulette(t *testing.T) {
	b := newCB()
	pile := []Card{b.num(Green, 4), b.num(Red, 8), b.num(Red, 9)} // se revela desde el final
	g := mkGame([][]Card{{b.wild(KindColorRoulette), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), pile)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	wantNotice(t, g, NoticeInfo{Kind: NoticeRoulette, Actor: 0, Target: 1})
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Green})
	wantNotice(t, g, NoticeInfo{Kind: NoticeRouletteReveal, Actor: 1, Target: NoSeat, N: 3, Color: Green})
}

func TestNoticeRouletteEliminates(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.wild(KindColorRoulette), b.num(Red, 1)}, b.many(29, Blue, 2), {b.num(Blue, 3)}}, b.num(Red, 5), b.many(5, Red, 8))
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Green})
	wantNotice(t, g, NoticeInfo{Kind: NoticeEliminated, Actor: 1, Target: NoSeat, N: 30})
}

func TestNoticeSwap(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Red, 7), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	g.House = &HouseRules{Rule7Swap: true}
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	if g.LastNotice != nil {
		t.Fatalf("jugar el 7 no avisa hasta elegir: %+v", *g.LastNotice)
	}
	mustApply(t, g, 0, Action{Type: ActChooseSwap, Target: 2})
	wantNotice(t, g, NoticeInfo{Kind: NoticeSwap, Actor: 0, Target: 2})
}

func TestNoticeAccuse(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Red, 1), b.num(Red, 2)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), b.many(5, Green, 7))
	g.Players[1].Vulnerable = true
	mustApply(t, g, 0, Action{Type: ActAccuse, Target: 1})
	wantNotice(t, g, NoticeInfo{Kind: NoticeAccuse, Actor: 0, Target: 1, N: AccusePenal})
}

func TestNoticeOutOfTurn(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Red, 1)}, {b.num(Blue, 2), b.num(Blue, 4)}, {b.num(Blue, 3)}}, b.num(Red, 5), b.many(5, Green, 7))
	g.OutOfTurnPenalty = true
	mustApply(t, g, 1, play(g.Players[1].Hand[0].ID))
	wantNotice(t, g, NoticeInfo{Kind: NoticeOutOfTurn, Actor: 1, Target: NoSeat, N: OutOfTurnPenal})
}

// Una accion sin evento especial (robo normal) conserva el aviso anterior:
// lo vence el tiempo en la web, no la siguiente jugada de un bot.
func TestNoticeKeptByPlainAction(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.act(KindSkip, Red), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), b.many(5, Red, 7))
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	g.Clock.RefMs += 400
	mustApply(t, g, 2, Action{Type: ActDraw})
	g.Clock.RefMs -= 400
	wantNotice(t, g, NoticeInfo{Kind: NoticeSkip, Actor: 0, Target: 1})
}

// El siguiente evento especial reemplaza al anterior aunque tenga menos
// prioridad: la prioridad solo ordena los eventos de una misma accion.
func TestNoticeReplacedByNextSpecial(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.act(KindSkip, Red), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Red, 3), b.num(Red, 4)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	mustApply(t, g, 2, Action{Type: ActCallLast})
	wantNotice(t, g, NoticeInfo{Kind: NoticeCallLast, Actor: 2, Target: NoSeat})
}

func TestNoticeSurvivesTick(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.act(KindSkip, Red), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	g.Clock.RefMs = 5000
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	before := *g.LastNotice
	g.Tick(6000)
	if g.LastNotice == nil || *g.LastNotice != before {
		t.Fatalf("Tick cambio el aviso: %+v -> %+v", before, g.LastNotice)
	}
}

func TestNoticeOldStateJSON(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.act(KindSkip, Red), b.num(Red, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), nil)
	var old Game
	if err := json.Unmarshal([]byte(toJSON(t, g)), &old); err != nil {
		t.Fatal(err)
	}
	if old.LastNotice != nil {
		t.Fatalf("estado sin notice cargo un aviso: %+v", *old.LastNotice)
	}
	mustApply(t, &old, 0, play(old.Players[0].Hand[0].ID))
	wantNotice(t, &old, NoticeInfo{Kind: NoticeSkip, Actor: 0, Target: 1})
}

func TestNoticeCloneIsDeep(t *testing.T) {
	g := &Game{LastNotice: &NoticeInfo{Kind: NoticeSkip, N: 1}}
	c := g.Clone()
	c.LastNotice.N = 9
	if g.LastNotice.N != 1 {
		t.Fatal("Clone comparte LastNotice")
	}
}
