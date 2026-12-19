package engine

import "testing"

func socialGame() *Game {
	b := newCB()
	g := mkGame([][]Card{b.many(2, Red, 2), b.many(3, Blue, 1), b.many(2, Red, 1), b.many(4, Green, 2)}, b.num(Red, 5), b.many(8, Blue, 4))
	g.TimedUNO = true
	g.Clock.RefMs = 500
	g.TurnMs = 30000
	return g
}

func TestTimedUNO(t *testing.T) {
	g := socialGame()
	mustFail(t, g, 0, Action{Type: ActCallLast}, ErrRace)
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	if g.Race.Until != 4500 || g.TurnExpired(50000) {
		t.Fatal(g.Race)
	}
	mustFail(t, g, 1, Action{Type: ActDraw}, ErrRace)
	mustFail(t, g, 1, Action{Type: ActAccuse, Target: 0, RaceID: 4499}, ErrRace)
	safe, late := g.Clone(), g.Clone()
	call := Action{Type: ActCallLast, RaceID: 4500}
	mustApply(t, safe, 0, call)
	if !safe.Players[0].CalledLast || safe.Race.Until != 0 || safe.TurnDeadlineMs != 30500 {
		t.Fatal("canto incorrecto")
	}
	mustApply(t, g, 2, Action{Type: ActAccuse, Target: 0, RaceID: 4500})
	if len(g.Players[0].Hand) != 3 || g.Turn != 1 {
		t.Fatal("castigo incorrecto")
	}
	mustFail(t, g, 0, call, ErrRace)
	late.Tick(4500)
	mustFail(t, late, 0, call, ErrRace)
	late.ResolveRace(newRNG())
	if len(late.Players[0].Hand) != 1 || late.Players[0].Vulnerable || late.TurnDeadlineMs != 34500 {
		t.Fatal("plazo vencido")
	}
}

func TestBotUNO(t *testing.T) {
	g := socialGame()
	g.Players[1].IsBot = true
	mustApply(t, g, 0, play(g.Players[0].Hand[0].ID))
	if _, _, ok := BotNext(g, newRNG()); ok || g.Race.ReactAt < 3050 || g.Race.ReactAt >= 4300 {
		t.Fatal(g.Race)
	}
	g.Tick(g.Race.ReactAt)
	g.ResolveRace(newRNG())
	if len(g.Players[0].Hand) != 3 {
		t.Fatal("bot sin reacción")
	}
}

func TestVoteAndResign(t *testing.T) {
	g := socialGame()
	vote := Action{Type: ActVote, Target: 0}
	mustFail(t, g, 0, vote, ErrVote)
	mustApply(t, g, 1, vote)
	mustApply(t, g, 2, vote)
	if g.Players[0].Eliminated {
		t.Fatal("empate")
	}
	mustApply(t, g, 2, vote)
	if g.Players[0].VoteCount() != 1 {
		t.Fatal("retiro de voto")
	}
	mustApply(t, g, 2, vote)
	mustApply(t, g, 3, vote)
	if g.Players[0].Exit != Expelled || g.Actor() != 1 || len(g.DrawPile) != 10 {
		t.Fatal("expulsión")
	}
	mustFail(t, g, 0, Action{Type: ActVote, Target: 1}, ErrEliminated)
	mustApply(t, g, 1, Action{Type: ActResign})
	mustFail(t, g, 2, Action{Type: ActVote, Target: 3}, ErrVote)
	mustApply(t, g, 3, Action{Type: ActResign})
	if g.Winner != 2 || g.Phase != PhaseFinished {
		t.Fatal("último en pie")
	}
}

func TestVotesExcludeBots(t *testing.T) {
	g := socialGame()
	g.Players[3].IsBot = true
	if g.VotesNeeded() != 2 {
		t.Fatal("mayoría")
	}
	mustFail(t, g, 3, Action{Type: ActVote, Target: 0}, ErrVote)
	mustFail(t, g, 0, Action{Type: ActVote, Target: 3}, ErrVote)
	mustApply(t, g, 1, Action{Type: ActVote, Target: 0})
	mustApply(t, g, 1, Action{Type: ActResign})
	if g.Players[0].Votes != 0 {
		t.Fatal("voto obsoleto")
	}
}
