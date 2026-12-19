package engine

import (
	"math/rand/v2"
	"strconv"
)

// Temporizador de turno (v5). El servidor es la unica fuente de verdad:
// TurnDeadlineMs vive en el estado y se vence con ExpireTurn, que la web
// llama dentro de la misma transaccion que asienta el reloj (Tick).

// TurnTimerOn indica si la partida tiene limite de tiempo por turno.
func (g *Game) TurnTimerOn() bool {
	return g.TurnMs > 0
}

// TurnLeftMs devuelve cuanto le queda al Actor a nowMs, entre 0 y TurnMs
// (durante una pausa de animacion el plazo esta corrido, asi que se recorta
// a TurnMs). -1 si no hay temporizador o la partida termino.
func (g *Game) TurnLeftMs(nowMs int64) int64 {
	if !g.TurnTimerOn() || g.Phase == PhaseFinished || g.TurnDeadlineMs <= 0 {
		return -1
	}
	left := g.TurnDeadlineMs - nowMs
	if left < 0 {
		left = 0
	}
	if left > g.TurnMs {
		left = g.TurnMs
	}
	return left
}

// TurnExpired indica si a nowMs vencio el plazo del Actor.
func (g *Game) TurnExpired(nowMs int64) bool {
	return g.TurnTimerOn() && g.Phase != PhaseFinished && g.TurnDeadlineMs > 0 && nowMs >= g.TurnDeadlineMs
}

// ExpireTurn aplica el vencimiento del turno si corresponde, usando
// Clock.RefMs como "ahora" (la web llama Tick antes). Devuelve false sin
// mutar si el plazo no vencio. Es atomico como Apply.
//
// Castigo: el Actor pierde el turno y roba TurnTimeoutPenal carta(s), con
// chequeo de Piedad. Segun la fase:
//   - play con acumulado: roba el acumulado mas el castigo;
//   - choose_color: se le asigna su color mas frecuente;
//   - choose_swap: no intercambia;
//   - roulette: se elige un color al azar y revela como siempre.
func (g *Game) ExpireTurn(rng *rand.Rand) ([]Event, bool) {
	if !g.TurnExpired(g.Clock.RefMs) {
		return nil, false
	}
	seat := g.Actor()
	if !g.validSeat(seat) || g.Players[seat].Eliminated {
		// Estado inesperado: solo renovar el plazo para no reintentar sin fin.
		g.resetTurnDeadline()
		return nil, false
	}
	t := &tx{g: g.Clone(), rng: rng, drawn: map[int]int{}}
	t.g.LastPlay = nil
	t.g.LastPenalty = nil
	t.timeout(seat)
	t.pauseForDraws()
	if t.g.Phase != PhaseFinished {
		t.g.resetTurnDeadline()
	}
	*g = *t.g
	return t.evs, true
}

// resetTurnDeadline da al Actor actual un plazo completo a partir de ahora
// (o del fin de la pausa de animacion, si es posterior).
func (g *Game) resetTurnDeadline() {
	if !g.TurnTimerOn() {
		return
	}
	start := max(g.Clock.RefMs, g.Clock.PausedUntilMs)
	g.TurnDeadlineMs = start + g.TurnMs
}

// isTurnAction indica si la accion es una decision del turno (y no cantar,
// acusar o tirar fuera de turno).
func isTurnAction(a ActionType) bool {
	switch a {
	case ActPlay, ActDraw, ActPass, ActChooseColor, ActChooseSwap:
		return true
	}
	return false
}

// updateTurnDeadline ajusta el plazo tras un Apply exitoso: plazo nuevo si
// cambio el Actor o si el Actor decidio algo y sigue siendolo; si no, el
// plazo se corre lo que se haya extendido la pausa de animacion.
func (g *Game) updateTurnDeadline(prevActor, seat int, a ActionType, prevPause int64) {
	if !g.TurnTimerOn() || g.Phase == PhaseFinished {
		return
	}
	if g.Actor() != prevActor || (seat == prevActor && isTurnAction(a)) || g.TurnDeadlineMs <= 0 {
		g.resetTurnDeadline()
		return
	}
	base := max(prevPause, g.Clock.RefMs)
	if g.Clock.PausedUntilMs > base {
		g.TurnDeadlineMs += g.Clock.PausedUntilMs - base
	}
}

// timeout resuelve el vencimiento del turno de seat (el Actor).
func (t *tx) timeout(seat int) {
	g := t.g
	name := g.name(seat)
	t.emit(EvTurnTimeout, seat, name+" se quedo sin tiempo: pierde el turno y roba "+cardsText(TurnTimeoutPenal)+" de castigo")
	switch g.Phase {
	case PhaseChooseColor:
		c := botColor(g.Players[seat].Hand, t.rng)
		g.CurrentColor = c
		t.emit(EvColor, seat, "Color asignado: "+ColorName(c))
		if t.timeoutPenalty(seat) {
			return
		}
		t.advance(1)
	case PhaseChooseSwap:
		if t.timeoutPenalty(seat) {
			return
		}
		t.advance(1)
	case PhaseRoulette:
		if t.timeoutPenalty(seat) {
			return
		}
		t.chooseColor(seat, Colors[t.rng.IntN(len(Colors))])
	default: // PhasePlay
		if g.PendingDraw > 0 {
			total := g.PendingDraw
			explanation := g.stackExplanation()
			g.PendingDraw = 0
			g.DrawStack = nil
			g.StackMin = 0
			_, mercy := t.drawN(seat, total+TurnTimeoutPenal)
			t.emit(EvStackTaken, seat, name+" se lleva +"+strconv.Itoa(total)+" y +"+strconv.Itoa(TurnTimeoutPenal)+" de castigo"+explanation)
			if mercy {
				t.eliminate(seat)
				return
			}
			t.advance(1)
			return
		}
		if t.timeoutPenalty(seat) {
			return
		}
		t.advance(1)
	}
}

// timeoutPenalty hace robar el castigo por tiempo; true si seat quedo
// eliminado por Piedad (eliminate ya movio el turno).
func (t *tx) timeoutPenalty(seat int) bool {
	if _, mercy := t.drawN(seat, TurnTimeoutPenal); mercy {
		t.eliminate(seat)
		return true
	}
	return false
}
