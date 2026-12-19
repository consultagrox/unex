package engine

// Revancha por votacion: al terminar la partida cada humano acepta (o
// retira su voto); los bots aceptan siempre. Cuando aceptan todos, la capa
// web arranca una partida nueva con los mismos jugadores.

// VoteRematch registra el voto de seat y devuelve true si ya aceptaron todos.
func (g *Game) VoteRematch(seat int, yes bool) (bool, error) {
	if g.Phase != PhaseFinished {
		return false, ErrNotFinished
	}
	if seat < 0 || seat >= len(g.Players) {
		return false, ErrUnknownSeat
	}
	if len(g.Rematch) != len(g.Players) {
		g.Rematch = make([]bool, len(g.Players))
	}
	g.Rematch[seat] = yes
	return g.RematchReady(), nil
}

// RematchVoted indica si seat acepto la revancha (un bot, siempre).
func (g *Game) RematchVoted(seat int) bool {
	if seat < 0 || seat >= len(g.Players) {
		return false
	}
	if g.Players[seat].IsBot {
		return true
	}
	return seat < len(g.Rematch) && g.Rematch[seat]
}

// RematchVotes devuelve cuantos aceptaron y cuantos jugadores hay.
func (g *Game) RematchVotes() (yes, total int) {
	for i := range g.Players {
		if g.RematchVoted(i) {
			yes++
		}
	}
	return yes, len(g.Players)
}

// RematchReady indica si aceptaron todos.
func (g *Game) RematchReady() bool {
	yes, total := g.RematchVotes()
	return total > 0 && yes == total
}
