package engine

// Revancha por votacion: al terminar la partida cada humano acepta (o
// retira su voto); los bots aceptan siempre. El primer voto humano abre un
// plazo de RematchWaitMs. La capa web arranca la partida nueva cuando
// aceptan todos o, al vencer el plazo, con quienes aceptaron (RematchKeep).

// VoteRematch registra el voto de seat a nowMs y devuelve true si ya
// aceptaron todos.
func (g *Game) VoteRematch(seat int, yes bool, nowMs int64) (bool, error) {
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
	g.RematchFailed = false
	humans := false
	for i, v := range g.Rematch {
		if v && !g.Players[i].IsBot {
			humans = true
		}
	}
	switch {
	case !humans:
		g.RematchUntilMs = 0
	case g.RematchUntilMs == 0:
		g.RematchUntilMs = nowMs + RematchWaitMs
	}
	return g.RematchReady(), nil
}

// RematchDue indica si a nowMs vencio el plazo de una votacion abierta.
func (g *Game) RematchDue(nowMs int64) bool {
	return g.Phase == PhaseFinished && g.RematchUntilMs > 0 && nowMs >= g.RematchUntilMs
}

// RematchKeep devuelve los asientos que aceptaron (bots incluidos).
func (g *Game) RematchKeep() []int {
	var out []int
	for i := range g.Players {
		if g.RematchVoted(i) {
			out = append(out, i)
		}
	}
	return out
}

// ResetRematch borra los votos y cierra el plazo.
func (g *Game) ResetRematch() {
	g.Rematch = nil
	g.RematchUntilMs = 0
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
