package engine

import "math/rand/v2"

// resetTurnDeadline da al Actor un plazo completo desde ahora (RefMs) o desde
// el fin de la pausa de animacion de robo, lo que sea mas tarde. Sin limite
// o con la partida terminada no hace nada.
func (g *Game) resetTurnDeadline() {
	if g.TurnLimitMs <= 0 || g.Phase == PhaseFinished {
		return
	}
	g.TurnDeadlineMs = max(g.Clock.RefMs, g.Clock.PausedUntilMs) + g.TurnLimitMs
}

// TurnLeftMs devuelve cuanto le queda al Actor a nowMs (nunca negativo), o -1
// si la partida no tiene limite por turno o ya termino. No muta.
func (g *Game) TurnLeftMs(nowMs int64) int64 {
	if g.TurnLimitMs <= 0 || g.Phase == PhaseFinished {
		return -1
	}
	return max(g.TurnDeadlineMs-nowMs, 0)
}

// TurnExpired indica si a nowMs vencio el plazo del turno.
func (g *Game) TurnExpired(nowMs int64) bool {
	return g.TurnLimitMs > 0 && g.Phase != PhaseFinished && nowMs >= g.TurnDeadlineMs
}

// TimeoutTurn aplica el vencimiento del turno sobre el estado asentado (usa
// Clock.RefMs como ahora: llamar antes a Tick). El Actor:
//   - en PhasePlay roba el acumulado, o roba (si aun no robo) y pasa;
//   - en las fases de eleccion elige como un bot (color mas frecuente, rival
//     con menos cartas).
//
// El aviso es NoticeTimeout con N = cartas robadas, salvo que el robo lo
// elimine (gana NoticeEliminated). Devuelve ErrTurnNotExpired si no vencio.
func (g *Game) TimeoutTurn(rng *rand.Rand) ([]Event, error) {
	if !g.TurnExpired(g.Clock.RefMs) {
		return nil, ErrTurnNotExpired
	}
	seat := g.Actor()
	if !g.validSeat(seat) {
		return nil, ErrUnknownSeat
	}
	before := len(g.Players[seat].Hand)
	evs := []Event{{Type: EvTurnTimeout, Seat: seat, Text: g.name(seat) + " se quedo sin tiempo"}}
	step := func(a Action) error {
		more, err := g.Apply(seat, a, rng)
		evs = append(evs, more...)
		return err
	}
	var err error
	switch g.Phase {
	case PhaseChooseColor, PhaseRoulette:
		err = step(Action{Type: ActChooseColor, Color: botColor(g.Players[seat].Hand, rng)})
	case PhaseChooseSwap:
		_, a, _ := botSwap(g, seat)
		err = step(a)
	case PhasePlay:
		stack := g.PendingDraw > 0
		if stack || !g.DrewThisTurn {
			err = step(Action{Type: ActDraw})
		}
		if err == nil && !stack && g.Phase == PhasePlay && g.Actor() == seat && g.DrewThisTurn {
			err = step(Action{Type: ActPass})
		}
	}
	if err != nil {
		return nil, err
	}
	if n := g.LastNotice; n == nil || n.Kind != NoticeEliminated || n.Actor != seat {
		drew := max(len(g.Players[seat].Hand)-before, 0)
		if g.Players[seat].Eliminated {
			drew = 0
		}
		g.LastNotice = &NoticeInfo{Kind: NoticeTimeout, Actor: seat, Target: NoSeat, N: drew, AtMs: g.Clock.RefMs}
	}
	return evs, nil
}
