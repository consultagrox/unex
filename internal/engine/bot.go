package engine

import "math/rand/v2"

// BotNext devuelve la proxima accion de algun bot, si la hay. Prioridad:
//
//	(a) un bot Vulnerable canta ULTIMA;
//	(b) si el Actor es bot: acusa a otro Vulnerable; si tiene 2 cartas en
//	    PhasePlay sin cantar, canta; si no, ejecuta la accion de su fase.
//
// La accion devuelta siempre es legal para el estado g.
func BotNext(g *Game, rng *rand.Rand) (seat int, a Action, ok bool) {
	if g.Phase == PhaseFinished {
		return NoSeat, Action{}, false
	}
	// (a) bots vulnerables cantan ULTIMA.
	for i := range g.Players {
		p := &g.Players[i]
		if p.IsBot && !p.Eliminated && p.Vulnerable && !p.CalledLast && len(p.Hand) == 1 {
			return i, Action{Type: ActCallLast}, true
		}
	}
	actor := g.Actor()
	if !g.validSeat(actor) {
		return NoSeat, Action{}, false
	}
	me := &g.Players[actor]
	if !me.IsBot || me.Eliminated {
		return NoSeat, Action{}, false
	}
	// (b1) acusar a otro jugador vulnerable.
	for i := range g.Players {
		if i != actor && !g.Players[i].Eliminated && g.Players[i].Vulnerable {
			return actor, Action{Type: ActAccuse, Target: i}, true
		}
	}
	// (b2) pre-declarar ULTIMA con 2 cartas.
	if g.Phase == PhasePlay && len(me.Hand) == 2 && !me.CalledLast {
		return actor, Action{Type: ActCallLast}, true
	}
	switch g.Phase {
	case PhaseChooseColor, PhaseRoulette:
		return actor, Action{Type: ActChooseColor, Color: botColor(me.Hand, rng)}, true
	case PhaseChooseSwap:
		return botSwap(g, actor)
	case PhasePlay:
		return actor, botPlay(g, actor, rng), true
	}
	return NoSeat, Action{}, false
}

// botSwap elige intercambiar con el rival vivo con menos cartas.
func botSwap(g *Game, actor int) (int, Action, bool) {
	best, bestN := NoSeat, 0
	for i := range g.Players {
		if i == actor || g.Players[i].Eliminated {
			continue
		}
		if n := len(g.Players[i].Hand); best == NoSeat || n < bestN {
			best, bestN = i, n
		}
	}
	return actor, Action{Type: ActChooseSwap, Target: best}, true
}

// botColor elige el color mas frecuente de la mano (azar si no hay colores).
func botColor(hand []Card, rng *rand.Rand) Color {
	counts := map[Color]int{}
	for _, c := range hand {
		if c.Color.Valid() {
			counts[c.Color]++
		}
	}
	best, bestN := ColorNone, 0
	for _, c := range Colors {
		if counts[c] > bestN {
			best, bestN = c, counts[c]
		}
	}
	if best == ColorNone {
		best = Colors[rng.IntN(len(Colors))]
	}
	return best
}

// botPlay decide la accion de PhasePlay del bot.
func botPlay(g *Game, seat int, rng *rand.Rand) Action {
	hand := g.Players[seat].Hand
	if g.PendingDraw > 0 {
		best := -1
		for i, c := range hand {
			if g.CanPlay(seat, c) && (best < 0 || c.DrawValue() < hand[best].DrawValue()) {
				best = i
			}
		}
		if best >= 0 {
			return Action{Type: ActPlay, CardID: hand[best].ID}
		}
		return Action{Type: ActDraw}
	}
	// Sin acumulado: numeros primero, luego acciones con color, comodines al final.
	var tiers [3][]Card
	for _, c := range hand {
		if !g.CanPlay(seat, c) {
			continue
		}
		switch {
		case c.IsWild():
			tiers[2] = append(tiers[2], c)
		case c.Kind == KindNumber:
			tiers[0] = append(tiers[0], c)
		default:
			tiers[1] = append(tiers[1], c)
		}
	}
	for _, tier := range tiers {
		if len(tier) > 0 {
			return Action{Type: ActPlay, CardID: tier[rng.IntN(len(tier))].ID}
		}
	}
	if !g.DrewThisTurn {
		return Action{Type: ActDraw}
	}
	return Action{Type: ActPass}
}
