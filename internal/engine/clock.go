package engine

import "strings"

// Tick asienta el reloj de partida a nowMs: descuenta el tiempo transcurrido
// desde RefMs que no cae dentro de la pausa (hasta PausedUntilMs) y deja
// RefMs = nowMs. Nunca suma tiempo (nowMs menor que RefMs se trata como
// RefMs). Si el tiempo llega a 0 con la partida en curso, la termina por
// tiempo y devuelve EvTimeUp + EvWin.
//
// Partida terminada: no hace nada. Sin reloj: solo avanza RefMs (es el
// "ahora" que Apply usa para calcular las pausas de animacion), sin
// descontar tiempo ni terminar la partida.
func (g *Game) Tick(nowMs int64) []Event {
	if g.Phase == PhaseFinished {
		return nil
	}
	c := &g.Clock
	if nowMs < c.RefMs {
		nowMs = c.RefMs
	}
	if !c.Enabled {
		c.RefMs = nowMs
		return nil
	}
	c.RemainingMs = remainingAt(c, nowMs)
	c.RefMs = nowMs
	if c.RemainingMs > 0 {
		return nil
	}
	return g.finishByTime()
}

// remainingAt calcula el tiempo restante a nowMs sin mutar (nunca negativo).
func remainingAt(c *Clock, nowMs int64) int64 {
	from := c.RefMs
	if c.PausedUntilMs > from {
		from = c.PausedUntilMs
	}
	rem := c.RemainingMs
	if nowMs > from {
		rem -= nowMs - from
	}
	if rem < 0 {
		rem = 0
	}
	return rem
}

// RemainingMs devuelve el tiempo restante a nowMs sin mutar el estado
// (para mostrar). -1 si la partida no tiene reloj. Nunca negativo. Con la
// partida terminada devuelve el valor congelado.
func (g *Game) RemainingMs(nowMs int64) int64 {
	c := &g.Clock
	if !c.Enabled {
		return -1
	}
	if g.Phase == PhaseFinished {
		if c.RemainingMs < 0 {
			return 0
		}
		return c.RemainingMs
	}
	if nowMs < c.RefMs {
		nowMs = c.RefMs
	}
	return remainingAt(c, nowMs)
}

// Paused indica si a nowMs el reloj esta congelado por una animacion de robo.
func (g *Game) Paused(nowMs int64) bool {
	return nowMs < g.Clock.PausedUntilMs
}

// drawPauseMs es la pausa del reloj por robar n cartas en una accion.
func drawPauseMs(n int) int64 {
	p := int64(n) * DrawPauseMsPerCard
	if p > MaxDrawPauseMs {
		p = MaxDrawPauseMs
	}
	return p
}

// finishByTime termina la partida por tiempo: gana el vivo con menos cartas;
// desempate por menor suma de Points(); si persiste, todos ellos ganan.
func (g *Game) finishByTime() []Event {
	var winners []int
	bestN, bestPts := 0, 0
	for i := range g.Players {
		p := &g.Players[i]
		if p.Eliminated {
			continue
		}
		n, pts := len(p.Hand), handPoints(p.Hand)
		switch {
		case winners == nil || n < bestN || (n == bestN && pts < bestPts):
			winners, bestN, bestPts = []int{i}, n, pts
		case n == bestN && pts == bestPts:
			winners = append(winners, i)
		}
	}
	t := &tx{g: g}
	t.emit(EvTimeUp, NoSeat, "Se acabo el tiempo")
	t.finish(winners, EndTimeUp)
	return t.evs
}

// handPoints suma los puntos de una mano.
func handPoints(hand []Card) int {
	s := 0
	for _, c := range hand {
		s += c.Points()
	}
	return s
}

// joinNames devuelve "Ana", "Ana y Beto" o "Ana, Beto y Caro".
func (g *Game) joinNames(seats []int) string {
	names := make([]string, len(seats))
	for i, s := range seats {
		names[i] = g.name(s)
	}
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " y " + names[len(names)-1]
}
