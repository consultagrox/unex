package engine

import (
	"math/rand/v2"
	"strconv"
)

// Apply valida y aplica la accion a del asiento seat. Es atomico: primero
// valida contra g sin mutarlo; luego aplica sobre un Clone y solo al final
// copia el resultado sobre g. Con error, g queda intacto.
//
// ActPlay de un asiento vivo que no es el Actor, con OutOfTurnPenalty, no
// juega la carta: aplica el castigo por precoz y devuelve nil.
//
// Si en la accion algun jugador robo 2 o mas cartas, congela el reloj
// (PausedUntilMs) durante la animacion y deja LastDraw. Usa Clock.RefMs como
// "ahora" (la web llama Tick antes de Apply).
//
// Metadatos de animacion (v3): un Apply exitoso limpia LastPlay y
// LastPenalty y los vuelve a llenar si la accion jugo una carta o fue un
// castigo por precoz.
func (g *Game) Apply(seat int, a Action, rng *rand.Rand) ([]Event, error) {
	if err := g.validate(seat, a); err != nil {
		return nil, err
	}
	actor, phase := g.Actor(), g.Phase
	t := &tx{g: g.Clone(), rng: rng, drawn: map[int]int{}}
	t.g.LastPlay = nil
	t.g.LastPenalty = nil
	// LastNotice no se limpia: una accion sin evento especial conserva el
	// aviso anterior (lo vence el tiempo en la web); uno nuevo lo reemplaza.
	switch a.Type {
	case ActPlay:
		if seat != g.Actor() {
			t.outOfTurn(seat, a.CardID)
		} else {
			t.play(seat, a.CardID)
		}
	case ActDraw:
		t.draw(seat)
	case ActPass:
		t.pass(seat)
	case ActChooseColor:
		t.chooseColor(seat, a.Color)
	case ActChooseSwap:
		t.chooseSwap(seat, a.Target)
	case ActCallLast:
		t.callLast(seat)
	case ActAccuse:
		t.accuse(seat, a.Target)
	}
	t.pauseForDraws()
	// Plazo del turno: nuevo si actuo el del turno o cambio quien debe actuar.
	if seat == actor || t.g.Actor() != actor || t.g.Phase != phase {
		t.g.resetTurnDeadline()
	}
	*g = *t.g
	return t.evs, nil
}

// validate comprueba que la accion es legal en el estado actual sin mutarlo.
func (g *Game) validate(seat int, a Action) error {
	if g.Phase == PhaseFinished {
		return ErrGameOver
	}
	if !g.validSeat(seat) {
		return ErrUnknownSeat
	}
	p := &g.Players[seat]
	if p.Eliminated {
		return ErrEliminated
	}
	switch a.Type {
	case ActCallLast:
		// Fuera de turno: con 1 carta en cualquier momento, o con 2 siendo
		// el Actor en PhasePlay (pre-declarar).
		if p.CalledLast {
			return ErrCannotCall
		}
		n := len(p.Hand)
		if n == 1 || (n == 2 && seat == g.Actor() && g.Phase == PhasePlay) {
			return nil
		}
		return ErrCannotCall
	case ActAccuse:
		if !g.validTarget(seat, a.Target) {
			return ErrInvalidTgt
		}
		if !g.Players[a.Target].Vulnerable {
			return ErrNotVuln
		}
		return nil
	case ActPlay, ActDraw, ActPass, ActChooseColor, ActChooseSwap:
		// Acciones de turno: requieren ser el Actor.
	default:
		return ErrUnknownAct
	}
	if a.Type == ActPlay && seat != g.Actor() {
		// Fuera de turno: carta ajena siempre es error; carta propia se
		// castiga solo si la sala lo activa.
		if g.handIndex(seat, a.CardID) < 0 {
			return ErrCardNotOwned
		}
		if g.OutOfTurnPenalty {
			return nil
		}
		return ErrNotYourTurn
	}
	if seat != g.Actor() {
		return ErrNotYourTurn
	}
	switch a.Type {
	case ActPlay:
		if g.Phase != PhasePlay {
			return ErrWrongPhase
		}
		i := g.handIndex(seat, a.CardID)
		if i < 0 {
			return ErrCardNotOwned
		}
		if !g.CanPlay(seat, p.Hand[i]) {
			return ErrIllegalMove
		}
	case ActDraw:
		if g.Phase != PhasePlay {
			return ErrWrongPhase
		}
		if g.PendingDraw == 0 && g.DrewThisTurn {
			return ErrWrongPhase
		}
	case ActPass:
		if g.Phase != PhasePlay {
			return ErrWrongPhase
		}
		if !g.DrewThisTurn || g.PendingDraw > 0 {
			return ErrCannotPass
		}
	case ActChooseColor:
		if g.Phase != PhaseChooseColor && g.Phase != PhaseRoulette {
			return ErrWrongPhase
		}
		if !a.Color.Valid() {
			return ErrInvalidColor
		}
	case ActChooseSwap:
		if g.Phase != PhaseChooseSwap {
			return ErrWrongPhase
		}
		if !g.validTarget(seat, a.Target) {
			return ErrInvalidTgt
		}
	}
	return nil
}

// validTarget: el objetivo existe, esta vivo y es distinto de seat.
func (g *Game) validTarget(seat, target int) bool {
	return g.validSeat(target) && target != seat && !g.Players[target].Eliminated
}

// tx agrupa el estado clonado, el rng, los eventos de una aplicacion y las
// cartas robadas por cada asiento (para la pausa de animacion).
type tx struct {
	g         *Game
	rng       *rand.Rand
	evs       []Event
	drawn     map[int]int // cartas robadas por asiento en esta accion
	noticed   bool        // ya hubo un aviso en esta accion
	drawOrder []int       // asientos en el orden en que robaron por primera vez
}

func (t *tx) emit(typ EventType, seat int, text string) {
	t.evs = append(t.evs, Event{Type: typ, Seat: seat, Text: text})
}

// noticeRank ordena los avisos: si una accion produce varios, queda el mayor.
var noticeRank = map[NoticeKind]int{
	NoticeEliminated: 15, NoticeOutOfTurn: 14, NoticeSwap: 13, NoticeRotate: 12,
	NoticeAccuse: 11, NoticeStackTaken: 10, NoticeRouletteReveal: 9, NoticeRoulette: 8,
	NoticeDiscardAll: 7, NoticeSkipAll: 6, NoticeSkip: 5, NoticeStack: 4,
	NoticeReverse: 3, NoticeCallLast: 2, NoticeColor: 1,
	NoticeTimeout: 16, // solo lo pone TimeoutTurn, despues de las acciones
}

// notice propone el aviso de la accion: el primero reemplaza al de acciones
// anteriores; dentro de la misma accion gana el de mayor prioridad.
func (t *tx) notice(k NoticeKind, actor, target, n int, c Color) {
	if cur := t.g.LastNotice; t.noticed && cur != nil && noticeRank[cur.Kind] >= noticeRank[k] {
		return
	}
	t.noticed = true
	t.g.LastNotice = &NoticeInfo{Kind: k, Actor: actor, Target: target, N: n, Color: c, AtMs: t.g.Clock.RefMs}
}

// drawOne roba una carta del mazo a la mano de seat. Si el mazo esta vacio
// rebaraja el descarte excepto el tope. Devuelve false si no hay que robar.
// Robar limpia CalledLast y Vulnerable.
func (t *tx) drawOne(seat int) (Card, bool) {
	g := t.g
	if len(g.DrawPile) == 0 {
		n := len(g.Discard)
		if n <= 1 {
			return Card{}, false
		}
		top := g.Discard[n-1]
		rest := cloneCards(g.Discard[:n-1])
		shuffleCards(rest, t.rng)
		g.DrawPile = rest
		g.Discard = []Card{top}
		t.emit(EvReshuffle, NoSeat, "Se rebaraja el descarte ("+cardsText(len(rest))+")")
	}
	c := g.popDraw()
	p := &g.Players[seat]
	p.Hand = append(p.Hand, c)
	p.CalledLast = false
	p.Vulnerable = false
	if t.drawn != nil {
		if t.drawn[seat] == 0 {
			t.drawOrder = append(t.drawOrder, seat)
		}
		t.drawn[seat]++
	}
	return c, true
}

// pauseForDraws congela el reloj mientras se animan los robos multiples de
// la accion: por cada asiento que robo n >= 2 cartas suma min(n*350, 6000)
// ms a partir de max(PausedUntilMs, RefMs), mas ElimPauseMs si ese robo lo
// elimino. LastDraw apunta al ultimo (sin la cola de eliminacion).
func (t *tx) pauseForDraws() {
	c := &t.g.Clock
	for _, seat := range t.drawOrder {
		n := t.drawn[seat]
		if n < 2 {
			continue
		}
		start := c.PausedUntilMs
		if c.RefMs > start {
			start = c.RefMs
		}
		c.PausedUntilMs = start + drawPauseMs(n)
		t.g.LastDraw = &DrawInfo{Seat: seat, Count: n, StartMs: start, UntilMs: c.PausedUntilMs}
		if t.g.Players[seat].Eliminated {
			// La cascada dura lo mismo; despues el cliente anima la eliminacion
			// y nadie juega hasta que termina.
			c.PausedUntilMs += ElimPauseMs
		}
	}
}

// drawN roba hasta n cartas. Se corta si no hay mas cartas o si el jugador
// llega al limite de Piedad del modo (mercy=true; el llamador debe
// eliminarlo).
func (t *tx) drawN(seat, n int) (drawn int, mercy bool) {
	for drawn < n {
		if _, ok := t.drawOne(seat); !ok {
			break
		}
		drawn++
		if t.g.overLimit(seat) {
			return drawn, true
		}
	}
	return drawn, false
}

// eliminate aplica la regla de Piedad al asiento seat.
func (t *tx) eliminate(seat int) {
	g := t.g
	wasActor := seat == g.Actor()
	p := &g.Players[seat]
	n := len(p.Hand)
	// Las cartas del eliminado van al fondo del mazo (indice 0..).
	g.DrawPile = append(cloneCards(p.Hand), g.DrawPile...)
	p.Hand = []Card{}
	p.Eliminated = true
	p.CalledLast = false
	p.Vulnerable = false
	t.emit(EvEliminated, seat, p.Name+" quedo ELIMINADO por la regla de Piedad ("+strconv.Itoa(n)+" cartas)")
	t.notice(NoticeEliminated, seat, NoSeat, n, "")
	if last := g.lastAlive(); last != NoSeat {
		t.win(last, EndLastAlive)
		return
	}
	if wasActor {
		g.Turn = g.nextAlive(seat, g.Direction)
		g.Phase = PhasePlay
		g.PendingDraw = 0
		g.StackMin = 0
		g.DrewThisTurn = false
		g.RouletteSeat = NoSeat
	}
}

// win termina la partida con seat como unico ganador.
func (t *tx) win(seat int, reason string) {
	t.finish([]int{seat}, reason)
}

// finish termina la partida con los ganadores dados (al menos uno; Winner =
// winners[0]) y la razon de fin.
func (t *tx) finish(winners []int, reason string) {
	g := t.g
	g.Winner = winners[0]
	g.Winners = winners
	g.EndReason = reason
	g.Phase = PhaseFinished
	g.PendingDraw = 0
	g.StackMin = 0
	g.DrewThisTurn = false
	g.RouletteSeat = NoSeat
	var text string
	switch {
	case len(winners) > 1:
		text = g.joinNames(winners) + " empatan la partida"
	case reason == EndTimeUp:
		text = g.name(winners[0]) + " gana por tiempo"
	default:
		text = g.name(winners[0]) + " gana la partida"
	}
	t.emit(EvWin, winners[0], text)
}

// advance mueve el turno steps vivos en el sentido actual y vuelve a PhasePlay.
func (t *tx) advance(steps int) {
	g := t.g
	s := g.Turn
	for i := 0; i < steps; i++ {
		s = g.nextAlive(s, g.Direction)
	}
	g.Turn = s
	g.Phase = PhasePlay
	g.DrewThisTurn = false
}

// play juega la carta id de la mano de seat (ya validada).
func (t *tx) play(seat, id int) {
	g := t.g
	p := &g.Players[seat]
	i := g.handIndex(seat, id)
	card := p.Hand[i]
	p.Hand = append(p.Hand[:i:i], p.Hand[i+1:]...)
	g.Discard = append(g.Discard, card)
	g.DrewThisTurn = false
	g.LastPlay = &PlayInfo{Seat: seat, CardID: card.ID, AtMs: g.Clock.RefMs}
	t.emit(EvPlay, seat, p.Name+" jugo "+card.Name())

	if card.Kind == KindDiscardAll {
		var keep, gone []Card
		for _, c := range p.Hand {
			if c.Color == card.Color {
				gone = append(gone, c)
			} else {
				keep = append(keep, c)
			}
		}
		if len(gone) > 0 {
			if keep == nil {
				keep = []Card{}
			}
			p.Hand = keep
			n := len(g.Discard)
			nd := make([]Card, 0, n+len(gone))
			nd = append(nd, g.Discard[:n-1]...)
			nd = append(nd, gone...)
			nd = append(nd, card)
			g.Discard = nd
			extra := make([]int, len(gone))
			for k, c := range gone {
				extra[k] = c.ID
			}
			g.LastPlay.ExtraIDs = extra
			t.emit(EvDiscardAll, seat, p.Name+" descarta "+cardsText(len(gone))+" "+ColorName(card.Color))
			t.notice(NoticeDiscardAll, seat, NoSeat, len(gone), "")
		}
	}

	// Victoria: se chequea antes de cualquier efecto o fase.
	if len(p.Hand) == 0 {
		t.win(seat, EndEmptyHand)
		return
	}
	if len(p.Hand) == 1 && !p.CalledLast {
		p.Vulnerable = true
	}
	if !card.IsWild() {
		g.CurrentColor = card.Color
	}

	switch card.Kind {
	case KindNumber:
		// v4: el 7 y el 0 solo tienen efecto si su regla opcional esta
		// activa; si no, son numeros comunes (en cualquier modo).
		switch {
		case card.Number == 7 && g.Rule7Active():
			g.Phase = PhaseChooseSwap
		case card.Number == 0 && g.Rule0Active():
			t.rotate(seat)
			t.advance(1)
		default:
			t.advance(1)
		}
	case KindSkip:
		victim := g.nextAlive(seat, g.Direction)
		t.emit(EvSkip, victim, g.name(victim)+" pierde el turno")
		t.notice(NoticeSkip, seat, victim, 0, "")
		t.advance(2)
	case KindReverse:
		g.Direction = -g.Direction
		if g.AliveCount() == 2 {
			t.emit(EvReverse, seat, "Cambia el sentido de giro: "+p.Name+" vuelve a jugar")
			t.notice(NoticeSkip, seat, g.nextAlive(seat, g.Direction), 0, "")
			t.advance(0)
		} else {
			t.emit(EvReverse, seat, "Cambia el sentido de giro")
			t.notice(NoticeReverse, seat, NoSeat, 0, "")
			t.advance(1)
		}
	case KindDraw2, KindDraw4:
		t.stack(seat, card)
		t.advance(1)
		// Las de robo con color avisan ya; las comodin, al elegir el color.
		t.notice(NoticeStack, seat, g.Actor(), g.PendingDraw, "")
	case KindSkipAll:
		t.emit(EvSkip, seat, p.Name+" salta a todos y vuelve a jugar")
		t.notice(NoticeSkipAll, seat, NoSeat, 0, "")
		t.advance(0)
	case KindDiscardAll:
		t.advance(1)
	case KindReverseDraw4, KindReverseDraw8:
		g.Direction = -g.Direction
		t.emit(EvReverse, seat, "Cambia el sentido de giro")
		t.notice(NoticeReverse, seat, NoSeat, 0, "")
		t.stack(seat, card)
		g.Phase = PhaseChooseColor
	case KindDraw6, KindDraw10, KindWildDraw4:
		t.stack(seat, card)
		g.Phase = PhaseChooseColor
	case KindWild:
		g.Phase = PhaseChooseColor
	case KindColorRoulette:
		victim := g.nextAlive(seat, g.Direction)
		g.RouletteSeat = victim
		g.Phase = PhaseRoulette
		t.emit(EvRoulette, victim, "Ruleta de color: "+g.name(victim)+" debe elegir un color")
		t.notice(NoticeRoulette, seat, victim, 0, "")
	}
}

// stack suma la carta de robo al acumulado.
func (t *tx) stack(seat int, card Card) {
	g := t.g
	v := card.DrawValue()
	g.PendingDraw += v
	g.StackMin = v
	if g.GameMode() == ModeClassic {
		g.StackMin = 0 // stacking libre: no hay minimo
	}
	t.emit(EvPlay, seat, g.name(seat)+" acumulo +"+strconv.Itoa(v)+" (total +"+strconv.Itoa(g.PendingDraw)+")")
}

// rotate pasa la mano de cada vivo al siguiente vivo en el sentido actual.
func (t *tx) rotate(seat int) {
	g := t.g
	hands := make([][]Card, len(g.Players))
	for s := range g.Players {
		if g.Players[s].Eliminated {
			continue
		}
		hands[g.nextAlive(s, g.Direction)] = g.Players[s].Hand
	}
	for s := range g.Players {
		if g.Players[s].Eliminated {
			continue
		}
		g.Players[s].Hand = hands[s]
		g.Players[s].CalledLast = false
		g.Players[s].Vulnerable = false
	}
	t.emit(EvRotate, seat, "Todas las manos rotan")
	t.notice(NoticeRotate, seat, NoSeat, 0, "")
}

// draw: con acumulado roba todo y pierde el turno; sin acumulado roba de a
// una hasta obtener una carta jugable (no_mercy) o roba una sola (classic).
func (t *tx) draw(seat int) {
	g := t.g
	name := g.name(seat)
	if g.PendingDraw > 0 {
		total := g.PendingDraw
		g.PendingDraw = 0
		g.StackMin = 0
		drawn, mercy := t.drawN(seat, total)
		t.notice(NoticeStackTaken, seat, NoSeat, drawn, "")
		if mercy {
			t.emit(EvStackTaken, seat, name+" robo "+strconv.Itoa(drawn)+" de +"+strconv.Itoa(total))
			t.eliminate(seat)
			return
		}
		text := name + " se lleva +" + strconv.Itoa(total) + " y pierde el turno"
		if drawn < total {
			text = name + " se lleva +" + strconv.Itoa(total) + " (solo habia " + cardsText(drawn) + ") y pierde el turno"
		}
		t.emit(EvStackTaken, seat, text)
		t.advance(1)
		return
	}

	if g.GameMode() == ModeClassic {
		t.drawSingle(seat)
		return
	}

	drawn, found, mercy := 0, false, false
	for {
		c, ok := t.drawOne(seat)
		if !ok {
			break
		}
		drawn++
		if g.overLimit(seat) {
			mercy = true
			break
		}
		if g.CanPlay(seat, c) {
			found = true
			break
		}
	}
	if drawn > 0 {
		t.emit(EvDraw, seat, name+" robo "+cardsText(drawn))
	}
	if mercy {
		t.eliminate(seat)
		return
	}
	if found {
		g.DrewThisTurn = true
		return
	}
	t.emit(EvPass, seat, name+" no encontro carta jugable y pasa")
	t.advance(1)
}

// drawSingle (classic, sin acumulado) roba UNA carta; el jugador sigue en su
// turno y puede jugar cualquier carta legal o pasar. Si no queda ninguna
// carta para robar, pasa el turno.
func (t *tx) drawSingle(seat int) {
	g := t.g
	name := g.name(seat)
	if _, ok := t.drawOne(seat); !ok {
		t.emit(EvPass, seat, name+" no pudo robar y pasa")
		t.advance(1)
		return
	}
	t.emit(EvDraw, seat, name+" robo 1 carta")
	g.DrewThisTurn = true
}

// pass termina el turno tras haber robado.
func (t *tx) pass(seat int) {
	t.emit(EvPass, seat, t.g.name(seat)+" pasa")
	t.advance(1)
}

// chooseColor resuelve PhaseChooseColor (comodin) o PhaseRoulette (victima).
func (t *tx) chooseColor(seat int, color Color) {
	g := t.g
	name := g.name(seat)
	if g.Phase == PhaseChooseColor {
		g.CurrentColor = color
		t.emit(EvColor, seat, name+" elige color "+ColorName(color))
		t.advance(1)
		if g.PendingDraw > 0 {
			t.notice(NoticeStack, seat, g.Actor(), g.PendingDraw, color)
		} else {
			t.notice(NoticeColor, seat, NoSeat, 0, color)
		}
		return
	}
	// Ruleta: revela de a una hasta que aparece el color (comodines no cuentan).
	g.CurrentColor = color
	revealed, mercy := 0, false
	for {
		c, ok := t.drawOne(seat)
		if !ok {
			break
		}
		revealed++
		if g.overLimit(seat) {
			mercy = true
			break
		}
		if c.Color == color {
			break
		}
	}
	t.emit(EvRoulette, seat, "Ruleta: "+name+" elige "+ColorName(color)+" y revela "+cardsText(revealed))
	t.notice(NoticeRouletteReveal, seat, NoSeat, revealed, color)
	if mercy {
		t.eliminate(seat)
		return
	}
	// La victima pierde el turno: juega el siguiente vivo despues de ella.
	g.RouletteSeat = NoSeat
	g.Turn = seat
	t.advance(1)
}

// chooseSwap intercambia la mano completa de seat con target (regla del 7).
func (t *tx) chooseSwap(seat, target int) {
	g := t.g
	a, b := &g.Players[seat], &g.Players[target]
	a.Hand, b.Hand = b.Hand, a.Hand
	a.CalledLast, a.Vulnerable = false, false
	b.CalledLast, b.Vulnerable = false, false
	t.emit(EvSwap, seat, a.Name+" intercambia mano con "+b.Name)
	t.notice(NoticeSwap, seat, target, 0, "")
	t.advance(1)
}

// callLast registra que seat canto ULTIMA.
func (t *tx) callLast(seat int) {
	p := &t.g.Players[seat]
	p.CalledLast = true
	p.Vulnerable = false
	t.emit(EvCallLast, seat, p.Name+" canto ULTIMA")
	t.notice(NoticeCallLast, seat, NoSeat, 0, "")
}

// accuse penaliza a target por no cantar ULTIMA.
func (t *tx) accuse(seat, target int) {
	g := t.g
	t.emit(EvAccuse, seat, g.name(seat)+" acuso a "+g.name(target)+": roba "+strconv.Itoa(AccusePenal))
	t.notice(NoticeAccuse, seat, target, AccusePenal, "")
	g.Players[target].Vulnerable = false
	_, mercy := t.drawN(target, AccusePenal)
	if mercy {
		t.eliminate(target)
	}
}

// outOfTurn aplica el castigo por precoz: la carta id no se juega (queda en
// la mano) y el jugador roba OutOfTurnPenal con chequeo de Piedad. El turno
// actual no cambia, salvo que la eliminacion lo afecte. Deja LastPenalty.
func (t *tx) outOfTurn(seat, id int) {
	g := t.g
	g.LastPenalty = &PenaltyInfo{Seat: seat, CardID: id, AtMs: g.Clock.RefMs}
	t.emit(EvOutOfTurn, seat, g.name(seat)+" tiro fuera de turno! Carta devuelta y +"+strconv.Itoa(OutOfTurnPenal)+" cartas de castigo")
	t.notice(NoticeOutOfTurn, seat, NoSeat, OutOfTurnPenal, "")
	if _, mercy := t.drawN(seat, OutOfTurnPenal); mercy {
		t.eliminate(seat)
	}
}
