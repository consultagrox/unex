package engine

import (
	"errors"
	"math/rand/v2"
	"strconv"
)

// ErrInvalidMode se devuelve si Options.Mode no es un modo conocido.
var ErrInvalidMode = errors.New("modo de juego invalido")

// modeLabel es la etiqueta de UI del modo.
func modeLabel(m Mode) string {
	if m == ModeClassic {
		return "Clasico"
	}
	return "Extremo"
}

// NewGame valida 2..MaxPlayers jugadores y el modo (vacio -> DefaultMode), baraja,
// reparte HandSize cartas a cada uno y voltea la carta inicial (solo numero:
// las demas van al fondo del mazo). Si opts.TimerMinutes > 0 arranca el reloj.
func NewGame(players []PlayerInit, opts Options, rng *rand.Rand) (*Game, []Event, error) {
	if len(players) < MinPlayers || len(players) > MaxPlayers {
		return nil, nil, ErrPlayerCount
	}
	mode := opts.Mode
	if mode == "" {
		mode = DefaultMode
	}
	if !mode.Valid() {
		return nil, nil, ErrInvalidMode
	}
	deck := NewDeck(mode)
	shuffleCards(deck, rng)

	g := &Game{
		Players:          make([]Player, len(players)),
		DrawPile:         deck,
		Discard:          make([]Card, 0, len(deck)),
		Turn:             0,
		Direction:        1,
		Phase:            PhasePlay,
		RouletteSeat:     NoSeat,
		Winner:           NoSeat,
		NextCardID:       len(deck) + 1,
		Mode:             mode,
		OutOfTurnPenalty: opts.OutOfTurnPenalty,
		Clock:            Clock{RefMs: opts.NowMs},
		House:            &HouseRules{Rule7Swap: opts.Rule7Swap, Rule0Rotate: opts.Rule0Rotate, NoSpecialWin: !opts.SpecialWin},
	}
	if opts.TurnSeconds > 0 {
		g.TurnMs = int64(opts.TurnSeconds) * 1000
		g.TurnDeadlineMs = opts.NowMs + g.TurnMs
	}
	if opts.TimerMinutes > 0 {
		g.Clock.Enabled = true
		g.Clock.RemainingMs = int64(opts.TimerMinutes) * 60000
	}
	for i, p := range players {
		g.Players[i] = Player{Seat: i, Name: p.Name, IsBot: p.IsBot, Hand: make([]Card, 0, HandSize)}
	}
	// Reparto en ronda desde el tope del mazo.
	for r := 0; r < HandSize; r++ {
		for i := range g.Players {
			c := g.popDraw()
			g.Players[i].Hand = append(g.Players[i].Hand, c)
		}
	}
	// Carta inicial: debe ser numero; si no, se entierra al fondo.
	for {
		c := g.popDraw()
		if c.Kind == KindNumber {
			g.Discard = append(g.Discard, c)
			g.CurrentColor = c.Color
			break
		}
		g.DrawPile = append([]Card{c}, g.DrawPile...)
	}
	evs := []Event{{
		Type: EvStart,
		Seat: NoSeat,
		Text: "Comienza la partida (modo " + modeLabel(mode) + ") con " + strconv.Itoa(len(players)) + " jugadores. Carta inicial: " + g.Top().Name(),
	}}
	return g, evs, nil
}

// GameMode devuelve el modo de la partida. Un estado viejo sin "mode" (o con
// un valor desconocido) se interpreta como DefaultMode.
func (g *Game) GameMode() Mode {
	if g.Mode.Valid() {
		return g.Mode
	}
	return DefaultMode
}

// Rule7Active indica si la regla opcional "7 intercambia mano" esta activa.
// Sin House (estado anterior a v4) se activa solo en no_mercy.
func (g *Game) Rule7Active() bool {
	if g.House != nil {
		return g.House.Rule7Swap
	}
	return g.GameMode() == ModeNoMercy
}

// SpecialWinAllowed indica si se puede ganar jugando una carta especial
// (accion o comodin) como ultima carta (v7, regla opcional). Sin House
// (estado anterior a v4) se permite, como antes.
func (g *Game) SpecialWinAllowed() bool {
	return g.House == nil || !g.House.NoSpecialWin
}

// emptiesHand indica si jugar c (de la mano de seat) la deja vacia: es la
// unica carta, o es un Descartar todo y las demas son de su color.
func (g *Game) emptiesHand(seat int, c Card) bool {
	for _, h := range g.Players[seat].Hand {
		if h.ID == c.ID {
			continue
		}
		if c.Kind != KindDiscardAll || h.Color != c.Color {
			return false
		}
	}
	return true
}

// SpecialLastBlocked indica si c no se puede jugar porque es especial y
// seria la ultima carta de seat con la regla "ganar con especial" apagada.
func (g *Game) SpecialLastBlocked(seat int, c Card) bool {
	return !g.SpecialWinAllowed() && c.Kind != KindNumber && g.validSeat(seat) && g.emptiesHand(seat, c)
}

// Rule0Active indica si la regla opcional "0 rota manos" esta activa.
// Sin House (estado anterior a v4) se activa solo en no_mercy.
func (g *Game) Rule0Active() bool {
	if g.House != nil {
		return g.House.Rule0Rotate
	}
	return g.GameMode() == ModeNoMercy
}

// MercyLimit devuelve la cantidad de cartas en mano con la que un jugador
// queda eliminado: MercyLimitNoMercy en no_mercy, 0 (sin limite) en classic.
func (g *Game) MercyLimit() int {
	if g.GameMode() == ModeClassic {
		return 0
	}
	return MercyLimitNoMercy
}

// overLimit indica si seat alcanzo el limite de Piedad del modo.
func (g *Game) overLimit(seat int) bool {
	lim := g.MercyLimit()
	return lim > 0 && len(g.Players[seat].Hand) >= lim
}

// popDraw saca la carta del tope del mazo (el llamador garantiza que no esta vacio).
func (g *Game) popDraw() Card {
	n := len(g.DrawPile)
	c := g.DrawPile[n-1]
	g.DrawPile = g.DrawPile[:n-1]
	return c
}

// Actor devuelve el asiento del que se espera accion.
func (g *Game) Actor() int {
	switch g.Phase {
	case PhaseFinished:
		return NoSeat
	case PhaseRoulette:
		return g.RouletteSeat
	}
	return g.Turn
}

// Top devuelve la carta del tope del descarte (Card vacia si no hay).
func (g *Game) Top() Card {
	if len(g.Discard) == 0 {
		return Card{}
	}
	return g.Discard[len(g.Discard)-1]
}

// validSeat indica si seat es un asiento existente.
func (g *Game) validSeat(seat int) bool {
	return seat >= 0 && seat < len(g.Players)
}

// CanPlay indica si el asiento seat puede jugar la carta c ahora mismo:
// debe ser su turno en PhasePlay, y la carta debe ser legal segun el
// acumulado (libre en classic, estricto en no_mercy), el color activo y el
// tope. No verifica la propiedad de la carta.
func (g *Game) CanPlay(seat int, c Card) bool {
	if g.Phase != PhasePlay || !g.validSeat(seat) || seat != g.Turn || g.Players[seat].Eliminated {
		return false
	}
	if g.SpecialLastBlocked(seat, c) {
		return false // v7: la ultima carta debe ser un numero
	}
	if g.PendingDraw > 0 {
		v := c.DrawValue()
		if g.GameMode() == ModeClassic {
			// Stacking libre: cualquier carta de robo.
			return v > 0
		}
		// Stacking estricto: valor igual o mayor que la ultima apilada.
		return v > 0 && v >= g.StackMin
	}
	if c.IsWild() {
		return true
	}
	if c.Color == g.CurrentColor {
		return true
	}
	top := g.Top()
	if c.Kind == KindNumber {
		return top.Kind == KindNumber && top.Number == c.Number
	}
	return c.Kind == top.Kind
}

// PlayableIDs devuelve los IDs de las cartas de la mano de seat jugables ahora.
func (g *Game) PlayableIDs(seat int) map[int]bool {
	out := map[int]bool{}
	if !g.validSeat(seat) {
		return out
	}
	for _, c := range g.Players[seat].Hand {
		if g.CanPlay(seat, c) {
			out[c.ID] = true
		}
	}
	return out
}

// CanPreCall dice si seat puede pre-declarar ULTIMA con 2 cartas: es su
// turno de jugar, aun no canto y tiene al menos una carta jugable (si no
// puede jugar, no va a quedar con 1 carta y cantar no tiene sentido).
func (g *Game) CanPreCall(seat int) bool {
	if !g.validSeat(seat) || g.Phase != PhasePlay || seat != g.Actor() {
		return false
	}
	p := &g.Players[seat]
	if g.TimedUNO || p.Eliminated || p.CalledLast || len(p.Hand) != 2 {
		return false
	}
	for _, c := range p.Hand {
		if g.CanPlay(seat, c) {
			return true
		}
	}
	return false
}

// AliveCount devuelve la cantidad de jugadores no eliminados.
func (g *Game) AliveCount() int {
	n := 0
	for i := range g.Players {
		if !g.Players[i].Eliminated {
			n++
		}
	}
	return n
}

// Clone devuelve una copia profunda del estado.
func (g *Game) Clone() *Game {
	c := *g
	c.Players = make([]Player, len(g.Players))
	for i, p := range g.Players {
		p.Hand = cloneCards(p.Hand)
		c.Players[i] = p
	}
	c.DrawPile = cloneCards(g.DrawPile)
	c.Discard = cloneCards(g.Discard)
	c.DrawStack = append([]StackContribution(nil), g.DrawStack...)
	if g.LastDraw != nil {
		ld := *g.LastDraw
		c.LastDraw = &ld
	}
	if g.LastPlay != nil {
		lp := *g.LastPlay
		if g.LastPlay.ExtraIDs != nil {
			lp.ExtraIDs = append([]int(nil), g.LastPlay.ExtraIDs...)
		}
		c.LastPlay = &lp
	}
	if g.LastPenalty != nil {
		pi := *g.LastPenalty
		c.LastPenalty = &pi
	}
	if g.LastReveal != nil {
		rv := *g.LastReveal
		rv.Cards = cloneCards(g.LastReveal.Cards)
		c.LastReveal = &rv
	}
	if g.House != nil {
		h := *g.House
		c.House = &h
	}
	if g.Winners != nil {
		c.Winners = append([]int(nil), g.Winners...)
	}
	return &c
}

func cloneCards(in []Card) []Card {
	if in == nil {
		return nil
	}
	out := make([]Card, len(in))
	copy(out, in)
	return out
}

// nextAlive devuelve el siguiente asiento vivo desde from en el sentido dir.
// Si no hay otro vivo devuelve from.
func (g *Game) nextAlive(from, dir int) int {
	n := len(g.Players)
	i := from
	for k := 0; k < n; k++ {
		i = ((i+dir)%n + n) % n
		if !g.Players[i].Eliminated {
			return i
		}
	}
	return from
}

// handIndex devuelve el indice de la carta id en la mano de seat o -1.
func (g *Game) handIndex(seat, id int) int {
	for i, c := range g.Players[seat].Hand {
		if c.ID == id {
			return i
		}
	}
	return -1
}

// lastAlive devuelve el unico vivo si queda exactamente uno, o NoSeat.
func (g *Game) lastAlive() int {
	seat := NoSeat
	for i := range g.Players {
		if !g.Players[i].Eliminated {
			if seat != NoSeat {
				return NoSeat
			}
			seat = i
		}
	}
	return seat
}

// name devuelve el nombre del jugador del asiento.
func (g *Game) name(seat int) string {
	if !g.validSeat(seat) {
		return "?"
	}
	return g.Players[seat].Name
}

// cardsText devuelve "1 carta" o "N cartas".
func cardsText(n int) string {
	if n == 1 {
		return "1 carta"
	}
	return strconv.Itoa(n) + " cartas"
}

// NextAlive devuelve el siguiente asiento vivo despues de seat en el sentido
// dir (+1 o -1). Si no hay otro vivo devuelve seat. Lo usa la web para
// describir el efecto de una carta ("Beto pierde el turno").
func (g *Game) NextAlive(seat, dir int) int {
	if !g.validSeat(seat) {
		return seat
	}
	if dir >= 0 {
		dir = 1
	} else {
		dir = -1
	}
	return g.nextAlive(seat, dir)
}

// PlayerName devuelve el nombre del asiento ("?" si no existe).
func (g *Game) PlayerName(seat int) string { return g.name(seat) }
