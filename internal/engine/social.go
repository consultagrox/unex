package engine

import (
	"errors"
	"math/bits"
	"math/rand/v2"
	"strconv"
)

const (
	ActEarlyUNO ActionType = "early_uno"
	ActResign   ActionType = "resign"
	ActVote     ActionType = "vote"
	Expelled               = "fue expulsado por mayoría"
)

var (
	ErrVote = errors.New("para expulsar se necesitan al menos tres jugadores humanos activos y un rival humano")
	ErrRace = errors.New("solo puedes cantar ¡UNO! durante el aviso de última carta")
)

// Race se guarda en la partida. Solo el servidor conoce la reacción de los bots.
type Race struct {
	Seat    int
	Until   int64
	Bot     int
	ReactAt int64
}

func (g *Game) RaceDue(now int64) bool {
	r := g.Race
	return r.Until > 0 && (now >= r.Until || r.Bot != NoSeat && now >= r.ReactAt)
}

func (t *tx) afterMove(seat int, a Action, actor int, previous Phase) {
	g := t.g
	if g.Phase == PhaseFinished {
		return
	}
	target := seat
	switch a.Type {
	case ActCallLast, ActAccuse:
		g.Race = Race{}
		g.resetTurnDeadline()
		return
	case ActPlay:
		if actor != seat {
			return
		}
		if g.Phase == PhaseChooseColor || g.Phase == PhaseChooseSwap {
			g.Players[seat].Vulnerable = false
			return
		}
		if c := g.Top(); c.Kind == KindNumber && c.Number == 0 && g.Rule0Active() && len(g.Players[g.Turn].Hand) == 1 {
			target = g.Turn
		}
	case ActChooseSwap:
		if len(g.Players[a.Target].Hand) == 1 {
			target = a.Target
		}
	case ActChooseColor:
		// La víctima de la ruleta roba cartas, no acaba de descartar.
		if previous == PhaseRoulette {
			return
		}
	default:
		return
	}
	p := &g.Players[target]
	if p.Eliminated || len(p.Hand) != 1 {
		return
	}
	p.Vulnerable = true
	p.CalledLast = false
	now := g.Clock.RefMs
	r := Race{Seat: target, Until: now + 4000, Bot: NoSeat}
	for i, b := range g.Players {
		if !b.IsBot || b.Eliminated {
			continue
		}
		at := now + 2550 + t.rng.Int64N(1250)
		if i == target {
			at -= 850
		}
		if r.Bot == NoSeat || at < r.ReactAt {
			r.Bot = i
			r.ReactAt = at
		}
	}
	g.Race = r
}

func (t *tx) earlyUNO(seat int) {
	t.emit(EvEarlyUNO, seat, t.g.name(seat)+" cantó ¡UNO! antes de tiempo: +2 cartas de castigo")
	if _, mercy := t.drawN(seat, AccusePenal); mercy {
		t.eliminate(seat)
	}
}

// ResolveRace se ejecuta en la misma transacción que el reloj y las jugadas.
func (g *Game) ResolveRace(rng *rand.Rand) []Event {
	if !g.RaceDue(g.Clock.RefMs) {
		return nil
	}
	r := g.Race
	g.Race = Race{}
	g.LastPlay = nil
	g.LastPenalty = nil
	t := tx{g: g, rng: rng, drawn: map[int]int{}}
	switch {
	case r.Bot == NoSeat:
		g.Players[r.Seat].Vulnerable = false
		t.emit(EvCallLast, r.Seat, "Nadie cantó ¡UNO! Sigue la partida.")
	case r.Bot == r.Seat:
		t.callLast(r.Seat)
	default:
		t.accuse(r.Bot, r.Seat)
	}
	t.pauseForDraws()
	g.resetTurnDeadline()
	return t.evs
}

func (g *Game) Humans() int {
	n := 0
	for _, p := range g.Players {
		if !p.Eliminated && !p.IsBot {
			n++
		}
	}
	return n
}
func (g *Game) VotesNeeded() int     { return g.Humans()/2 + 1 }
func (p Player) VoteCount() int      { return bits.OnesCount16(p.Votes) }
func (p Player) Voted(seat int) bool { return seat >= 0 && p.Votes&(1<<seat) != 0 }

func (t *tx) vote(seat, target int) {
	p := &t.g.Players[target]
	p.Votes ^= 1 << seat
	if p.VoteCount() >= t.g.VotesNeeded() {
		t.remove(target, Expelled)
		return
	}
	t.emit("vote", target, "Expulsar a "+p.Name+" · "+strconv.Itoa(p.VoteCount())+"/"+strconv.Itoa(t.g.VotesNeeded())+" votos")
}
