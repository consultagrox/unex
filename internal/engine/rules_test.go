package engine

import "testing"

// ---------- Acumulacion (stacking) ----------

func TestStackMasDosSobreMasDos(t *testing.T) {
	b := newCB()
	a2, y2 := b.act(KindDraw2, Red), b.act(KindDraw2, Yellow)
	g := mkGame([][]Card{{a2, b.num(Blue, 5)}, {y2, b.num(Green, 3)}, {b.num(Green, 1), b.num(Green, 2)}}, b.num(Red, 5), b.many(10, Green, 9))
	mustApply(t, g, 0, play(a2.ID))
	if g.PendingDraw != 2 || g.StackMin != 2 || g.Turn != 1 {
		t.Fatalf("tras +2: pending=%d min=%d turn=%d", g.PendingDraw, g.StackMin, g.Turn)
	}
	evs := mustApply(t, g, 1, play(y2.ID))
	if g.PendingDraw != 4 || g.StackMin != 2 || g.Turn != 2 || g.CurrentColor != Yellow {
		t.Fatalf("tras +2 sobre +2: pending=%d min=%d turn=%d color=%s", g.PendingDraw, g.StackMin, g.Turn, g.CurrentColor)
	}
	if !hasEvent(evs, EvPlay, "Beto acumulo +2 (total +4)") {
		t.Fatalf("falta evento de acumulado: %+v", evs)
	}
}

func TestStackEscalera(t *testing.T) {
	b := newCB()
	d2, d4, d6, d10 := b.act(KindDraw2, Red), b.act(KindDraw4, Blue), b.wild(KindDraw6), b.wild(KindDraw10)
	g := mkGame([][]Card{
		{d2, b.num(Red, 1)},
		{d4, b.num(Red, 2)},
		{d6, b.num(Red, 3)},
		{d10, b.num(Red, 4)},
	}, b.num(Red, 5), b.many(30, Green, 9))
	mustApply(t, g, 0, play(d2.ID)) // +2
	mustApply(t, g, 1, play(d4.ID)) // +4 sobre +2
	if g.PendingDraw != 6 || g.StackMin != 4 || g.CurrentColor != Blue || g.Turn != 2 {
		t.Fatalf("+4 sobre +2: pending=%d min=%d color=%s turn=%d", g.PendingDraw, g.StackMin, g.CurrentColor, g.Turn)
	}
	mustApply(t, g, 2, play(d6.ID)) // +6 sobre +4 (comodin -> elegir color)
	if g.Phase != PhaseChooseColor || g.Actor() != 2 || g.PendingDraw != 12 || g.StackMin != 6 {
		t.Fatalf("+6 sobre +4: phase=%s actor=%d pending=%d", g.Phase, g.Actor(), g.PendingDraw)
	}
	mustApply(t, g, 2, Action{Type: ActChooseColor, Color: Green})
	if g.Turn != 3 || g.Phase != PhasePlay || g.CurrentColor != Green {
		t.Fatalf("tras elegir color: turn=%d phase=%s color=%s", g.Turn, g.Phase, g.CurrentColor)
	}
	mustApply(t, g, 3, play(d10.ID)) // +10 sobre +6
	mustApply(t, g, 3, Action{Type: ActChooseColor, Color: Red})
	if g.PendingDraw != 22 || g.StackMin != 10 || g.Turn != 0 {
		t.Fatalf("+10 sobre +6: pending=%d min=%d turn=%d", g.PendingDraw, g.StackMin, g.Turn)
	}
}

func TestStackIlegales(t *testing.T) {
	b := newCB()
	d2, r1, wild := b.act(KindDraw2, Red), b.num(Red, 1), b.wild(KindColorRoulette)
	rd4 := b.wild(KindReverseDraw4)
	g := mkGame([][]Card{{d2, r1, wild, rd4}, {b.num(Red, 2)}}, b.act(KindDraw4, Red), nil)
	g.PendingDraw, g.StackMin = 4, 4
	mustFail(t, g, 0, play(d2.ID), ErrIllegalMove)   // +2 sobre +4
	mustFail(t, g, 0, play(r1.ID), ErrIllegalMove)   // carta no-robo del mismo color
	mustFail(t, g, 0, play(wild.ID), ErrIllegalMove) // comodin sin valor de robo
	mustFail(t, g, 0, Action{Type: ActPass}, ErrCannotPass)
	if !g.CanPlay(0, rd4) || g.CanPlay(0, d2) {
		t.Fatal("CanPlay con acumulado incorrecto")
	}
	if p := g.PlayableIDs(0); len(p) != 1 || !p[rd4.ID] {
		t.Fatalf("PlayableIDs con acumulado: %v", p)
	}
}

func TestStackAceptarRobaYPierdeTurno(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Blue, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.act(KindDraw4, Red), b.many(10, Green, 9))
	g.PendingDraw, g.StackMin = 6, 4
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if len(g.Players[0].Hand) != 7 || g.Turn != 1 || g.PendingDraw != 0 || g.StackMin != 0 || g.DrewThisTurn {
		t.Fatalf("aceptar acumulado: hand=%d turn=%d pending=%d", len(g.Players[0].Hand), g.Turn, g.PendingDraw)
	}
	if !hasEvent(evs, EvStackTaken, "Ana se lleva +6 y pierde el turno") {
		t.Fatalf("evento: %+v", evs)
	}
	if len(g.DrawPile) != 4 {
		t.Fatalf("mazo restante %d", len(g.DrawPile))
	}
}

func TestStackReversaMasCuatro(t *testing.T) {
	b := newCB()
	rd4 := b.wild(KindReverseDraw4)
	g := mkGame([][]Card{{b.num(Red, 1)}, {rd4, b.num(Red, 2)}, {b.num(Red, 3)}, {b.num(Red, 4)}}, b.act(KindDraw2, Red), b.many(10, Green, 9))
	g.Turn = 1
	g.PendingDraw, g.StackMin = 2, 2
	mustApply(t, g, 1, play(rd4.ID))
	if g.Direction != -1 || g.Phase != PhaseChooseColor || g.Actor() != 1 || g.PendingDraw != 6 || g.StackMin != 4 {
		t.Fatalf("reversa +4: dir=%d phase=%s actor=%d pending=%d", g.Direction, g.Phase, g.Actor(), g.PendingDraw)
	}
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Yellow})
	if g.Turn != 0 || g.CurrentColor != Yellow || g.PendingDraw != 6 {
		t.Fatalf("el acumulado debia ir a Ana (sentido nuevo): turn=%d pending=%d", g.Turn, g.PendingDraw)
	}
}

func TestStackComodinExigeColor(t *testing.T) {
	b := newCB()
	d6 := b.wild(KindDraw6)
	g := mkGame([][]Card{{d6, b.num(Red, 1)}, {b.num(Red, 2), b.act(KindDraw2, Red)}}, b.num(Red, 5), b.many(10, Green, 9))
	mustApply(t, g, 0, play(d6.ID))
	if g.Phase != PhaseChooseColor || g.Turn != 0 || g.PendingDraw != 6 {
		t.Fatalf("phase=%s turn=%d pending=%d", g.Phase, g.Turn, g.PendingDraw)
	}
	mustFail(t, g, 1, Action{Type: ActDraw}, ErrNotYourTurn)
	mustFail(t, g, 0, Action{Type: ActDraw}, ErrWrongPhase)
	mustFail(t, g, 0, play(g.Players[0].Hand[0].ID), ErrWrongPhase)
	mustFail(t, g, 0, Action{Type: ActChooseColor, Color: "purple"}, ErrInvalidColor)
	mustFail(t, g, 0, Action{Type: ActChooseColor, Color: ColorNone}, ErrInvalidColor)
	evs := mustApply(t, g, 0, Action{Type: ActChooseColor, Color: Blue})
	if g.Turn != 1 || g.Phase != PhasePlay || g.CurrentColor != Blue || g.PendingDraw != 6 {
		t.Fatalf("turn=%d phase=%s color=%s", g.Turn, g.Phase, g.CurrentColor)
	}
	if !hasEvent(evs, EvColor, "Ana elige color Azul") {
		t.Fatalf("evento: %+v", evs)
	}
}

// ---------- Regla de Piedad ----------

func TestPiedadVeintinueveRobaUno(t *testing.T) {
	b := newCB()
	hand := b.many(29, Blue, 3)
	g := mkGame([][]Card{hand, {b.num(Red, 1)}, {b.num(Red, 2)}}, b.num(Red, 5), []Card{b.num(Green, 4)})
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	p := g.Players[0]
	if !p.Eliminated || len(p.Hand) != 0 {
		t.Fatalf("debia quedar eliminado: elim=%v hand=%d", p.Eliminated, len(p.Hand))
	}
	if !hasEvent(evs, EvEliminated, "Ana quedo ELIMINADO por la regla de Piedad (30 cartas)") {
		t.Fatalf("evento: %+v", evs)
	}
	if len(g.DrawPile) != 30 {
		t.Fatalf("las 30 cartas debian ir al mazo, hay %d", len(g.DrawPile))
	}
	// Eliminacion del actor: turno al siguiente vivo, fase limpia.
	if g.Turn != 1 || g.Phase != PhasePlay || g.DrewThisTurn || g.PendingDraw != 0 || g.Phase == PhaseFinished {
		t.Fatalf("turno tras eliminacion: turn=%d phase=%s", g.Turn, g.Phase)
	}
	mustFail(t, g, 0, Action{Type: ActCallLast}, ErrEliminated)
	if g.AliveCount() != 2 {
		t.Fatalf("vivos %d", g.AliveCount())
	}
}

func TestPiedadAceptarMasDiezCortaRobo(t *testing.T) {
	b := newCB()
	hand := b.many(25, Blue, 3)
	pile := b.many(10, Green, 9)
	g := mkGame([][]Card{hand, {b.num(Red, 1)}, {b.num(Red, 2)}}, b.wild(KindDraw10), pile)
	g.Direction = -1
	g.PendingDraw, g.StackMin = 10, 10
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if !g.Players[0].Eliminated {
		t.Fatal("debia quedar eliminado")
	}
	// Robo 5 (25 -> 30) y se corto: quedan 5 sin robar en el tope + 30 al fondo.
	if len(g.DrawPile) != 35 {
		t.Fatalf("mazo %d, se esperaban 35", len(g.DrawPile))
	}
	if !sameIDs(g.DrawPile[30:], pile[:5]) {
		t.Fatal("las cartas no robadas debian seguir en el tope del mazo")
	}
	bottom := g.DrawPile[:30]
	if !sameIDs(bottom, append(append([]Card{}, hand...), pile[5:]...)) {
		t.Fatal("las cartas del eliminado debian ir al fondo del mazo")
	}
	if !hasEvent(evs, EvStackTaken, "Ana robo 5 de +10") {
		t.Fatalf("evento: %+v", evs)
	}
	if g.Turn != 2 || g.PendingDraw != 0 || g.StackMin != 0 {
		t.Fatalf("turno debia pasar a Caro (sentido -1): turn=%d pending=%d", g.Turn, g.PendingDraw)
	}
}

func TestPiedadDosJugadoresGanaElOtro(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{b.many(29, Blue, 3), {b.num(Red, 1), b.num(Red, 2)}}, b.num(Red, 5), []Card{b.num(Green, 4)})
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if g.Phase != PhaseFinished || g.Winner != 1 || g.Actor() != NoSeat {
		t.Fatalf("phase=%s winner=%d", g.Phase, g.Winner)
	}
	if !hasEvent(evs, EvWin, "Beto gana la partida") {
		t.Fatalf("evento: %+v", evs)
	}
	mustFail(t, g, 1, play(g.Players[1].Hand[0].ID), ErrGameOver)
}

func TestPiedadEnRuleta(t *testing.T) {
	b := newCB()
	cr := b.wild(KindColorRoulette)
	g := mkGame([][]Card{{cr, b.num(Red, 1)}, b.many(22, Blue, 3), {b.num(Red, 2)}}, b.num(Red, 5), b.many(10, Green, 9))
	mustApply(t, g, 0, play(cr.ID))
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Yellow})
	if !g.Players[1].Eliminated || g.Turn != 2 || g.Phase != PhasePlay || g.RouletteSeat != NoSeat {
		t.Fatalf("victima de ruleta eliminada: elim=%v turn=%d phase=%s", g.Players[1].Eliminated, g.Turn, g.Phase)
	}
	if totalCards(g) != 2+22+1+1+10 {
		t.Fatalf("total de cartas %d", totalCards(g))
	}
}

// ---------- Regla del 7 ----------

func TestSieteIntercambio(t *testing.T) {
	b := newCB()
	r7 := b.num(Red, 7)
	ana := []Card{r7, b.num(Blue, 1), b.num(Blue, 2)}
	caro := []Card{b.num(Yellow, 1), b.num(Yellow, 2), b.num(Yellow, 3)}
	g := mkGame([][]Card{ana, {b.num(Green, 1)}, caro, {b.num(Green, 2)}}, b.num(Red, 5), nil)
	g.Players[3].Eliminated = true
	g.Players[3].Hand = []Card{}
	mustApply(t, g, 0, play(r7.ID))
	if g.Phase != PhaseChooseSwap || g.Actor() != 0 || g.Turn != 0 {
		t.Fatalf("7 debia exigir objetivo: phase=%s", g.Phase)
	}
	mustFail(t, g, 0, play(ana[1].ID), ErrWrongPhase)
	mustFail(t, g, 0, Action{Type: ActChooseSwap, Target: 0}, ErrInvalidTgt)
	mustFail(t, g, 0, Action{Type: ActChooseSwap, Target: 3}, ErrInvalidTgt)
	mustFail(t, g, 0, Action{Type: ActChooseSwap, Target: 9}, ErrInvalidTgt)
	mustFail(t, g, 0, Action{Type: ActChooseSwap, Target: -1}, ErrInvalidTgt)
	mustFail(t, g, 1, Action{Type: ActChooseSwap, Target: 2}, ErrNotYourTurn)
	evs := mustApply(t, g, 0, Action{Type: ActChooseSwap, Target: 2})
	if !sameIDs(g.Players[0].Hand, caro) || !sameIDs(g.Players[2].Hand, ana[1:]) {
		t.Fatal("intercambio de manos incorrecto")
	}
	if g.Turn != 1 || g.Phase != PhasePlay {
		t.Fatalf("turn=%d phase=%s", g.Turn, g.Phase)
	}
	if !hasEvent(evs, EvSwap, "Ana intercambia mano con Caro") {
		t.Fatalf("evento: %+v", evs)
	}
}

func TestSieteUltimaCartaGana(t *testing.T) {
	b := newCB()
	r7 := b.num(Red, 7)
	g := mkGame([][]Card{{r7}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	g.Players[0].CalledLast = true
	mustApply(t, g, 0, play(r7.ID))
	if g.Phase != PhaseFinished || g.Winner != 0 {
		t.Fatalf("phase=%s winner=%d", g.Phase, g.Winner)
	}
}

// ---------- Regla del 0 ----------

func TestCeroRotacion(t *testing.T) {
	for _, dir := range []int{1, -1} {
		b := newCB()
		r0 := b.num(Red, 0)
		ana := []Card{r0, b.num(Blue, 1), b.num(Blue, 2)}
		caro := []Card{b.num(Yellow, 1)}
		dani := []Card{b.num(Green, 1), b.num(Green, 2), b.num(Green, 3), b.num(Green, 4)}
		g := mkGame([][]Card{ana, {}, caro, dani}, b.num(Red, 5), nil)
		g.Players[1].Eliminated = true // Beto eliminado en medio
		g.Direction = dir
		g.Players[2].CalledLast = true
		evs := mustApply(t, g, 0, play(r0.ID))
		if !hasEvent(evs, EvRotate, "Todas las manos rotan") {
			t.Fatalf("evento: %+v", evs)
		}
		if len(g.Players[1].Hand) != 0 {
			t.Fatal("el eliminado no debe recibir mano")
		}
		if g.Players[2].CalledLast {
			t.Fatal("la rotacion debe limpiar CalledLast")
		}
		if dir == 1 {
			// Ana -> Caro -> Dani -> Ana
			if !sameIDs(g.Players[2].Hand, ana[1:]) || !sameIDs(g.Players[3].Hand, caro) || !sameIDs(g.Players[0].Hand, dani) {
				t.Fatal("rotacion +1 incorrecta")
			}
			if g.Turn != 2 {
				t.Fatalf("turn=%d", g.Turn)
			}
		} else {
			// Ana -> Dani -> Caro -> Ana
			if !sameIDs(g.Players[3].Hand, ana[1:]) || !sameIDs(g.Players[2].Hand, dani) || !sameIDs(g.Players[0].Hand, caro) {
				t.Fatal("rotacion -1 incorrecta")
			}
			if g.Turn != 3 {
				t.Fatalf("turn=%d", g.Turn)
			}
		}
		checkUniqueIDs(t, g)
	}
}

// ---------- Ruleta de color ----------

func TestRuleta(t *testing.T) {
	b := newCB()
	cr := b.wild(KindColorRoulette)
	g9 := b.num(Green, 9)
	// tope del mazo = ultimo: revela R2, Y1, comodin, G9 (4 cartas).
	pile := []Card{b.num(Green, 8), g9, b.wild(KindDraw6), b.num(Yellow, 1), b.num(Red, 2)}
	g := mkGame([][]Card{{cr, b.num(Blue, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), pile)
	mustApply(t, g, 0, play(cr.ID))
	if g.Phase != PhaseRoulette || g.RouletteSeat != 1 || g.Actor() != 1 || g.Turn != 0 {
		t.Fatalf("phase=%s roulette=%d actor=%d", g.Phase, g.RouletteSeat, g.Actor())
	}
	mustFail(t, g, 0, Action{Type: ActChooseColor, Color: Green}, ErrNotYourTurn)
	mustFail(t, g, 1, Action{Type: ActDraw}, ErrWrongPhase)
	mustFail(t, g, 1, Action{Type: ActChooseColor, Color: "black"}, ErrInvalidColor)
	evs := mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Green})
	if len(g.Players[1].Hand) != 5 || g.Players[1].Hand[4].ID != g9.ID {
		t.Fatalf("Beto debia revelar 4 cartas hasta G9: hand=%d", len(g.Players[1].Hand))
	}
	if g.CurrentColor != Green || g.Turn != 2 || g.Phase != PhasePlay || g.RouletteSeat != NoSeat {
		t.Fatalf("color=%s turn=%d phase=%s", g.CurrentColor, g.Turn, g.Phase)
	}
	if !hasEvent(evs, EvRoulette, "Ruleta: Beto elige Verde y revela 4 cartas") {
		t.Fatalf("evento: %+v", evs)
	}
	if len(g.DrawPile) != 1 {
		t.Fatalf("mazo restante %d", len(g.DrawPile))
	}
}

func TestRuletaDosJugadores(t *testing.T) {
	b := newCB()
	cr := b.wild(KindColorRoulette)
	g := mkGame([][]Card{{cr, b.num(Blue, 1)}, {b.num(Blue, 2)}}, b.num(Red, 5), []Card{b.num(Red, 2)})
	mustApply(t, g, 0, play(cr.ID))
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Red})
	if g.Turn != 0 || g.CurrentColor != Red {
		t.Fatalf("con 2 jugadores la victima pierde turno y vuelve Ana: turn=%d", g.Turn)
	}
}

func TestRuletaMazoAgotado(t *testing.T) {
	b := newCB()
	cr := b.wild(KindColorRoulette)
	g := mkGame([][]Card{{cr, b.num(Blue, 1)}, {b.num(Blue, 2)}, {b.num(Blue, 3)}}, b.num(Red, 5), []Card{b.num(Yellow, 2), b.num(Red, 1)})
	mustApply(t, g, 0, play(cr.ID))
	evs := mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Blue})
	// Revela R1, Y2, rebaraja (R5) y revela R5; no hay mas cartas.
	if len(g.Players[1].Hand) != 4 || len(g.DrawPile) != 0 || len(g.Discard) != 1 || g.Top().ID != cr.ID {
		t.Fatalf("hand=%d draw=%d discard=%d", len(g.Players[1].Hand), len(g.DrawPile), len(g.Discard))
	}
	if g.CurrentColor != Blue || g.Turn != 2 || g.Phase != PhasePlay {
		t.Fatalf("color=%s turn=%d phase=%s", g.CurrentColor, g.Turn, g.Phase)
	}
	if !hasEvent(evs, EvReshuffle, "rebaraja") || !hasEvent(evs, EvRoulette, "revela 3 cartas") {
		t.Fatalf("eventos: %+v", evs)
	}
}

// ---------- Descartar todo ----------

func TestDescartarTodo(t *testing.T) {
	b := newCB()
	da := b.act(KindDiscardAll, Red)
	r1, r9, rs := b.num(Red, 1), b.num(Red, 9), b.act(KindSkip, Red)
	keep := []Card{b.num(Blue, 3), b.wild(KindDraw6), b.num(Yellow, 4)}
	top := b.num(Red, 5)
	hand := append([]Card{da, r1, keep[0], r9, keep[1], rs, keep[2]}, nil...)
	g := mkGame([][]Card{hand, {b.num(Green, 1)}, {b.num(Green, 2)}}, top, nil)
	evs := mustApply(t, g, 0, play(da.ID))
	if !sameIDs(g.Players[0].Hand, keep) {
		t.Fatalf("mano tras descartar: %+v", g.Players[0].Hand)
	}
	if len(g.Discard) != 5 || g.Discard[0].ID != top.ID || g.Top().ID != da.ID || !sameIDs(g.Discard[1:4], []Card{r1, r9, rs}) {
		t.Fatalf("descarte incorrecto: %+v", g.Discard)
	}
	if g.CurrentColor != Red || g.Turn != 1 || g.Phase != PhasePlay {
		t.Fatalf("color=%s turn=%d (el salto descartado no tiene efecto)", g.CurrentColor, g.Turn)
	}
	if !hasEvent(evs, EvDiscardAll, "Ana descarta 3 cartas Rojo") {
		t.Fatalf("evento: %+v", evs)
	}
}

// Descartar todo que vaciaria la mano no se puede jugar (no se gana con
// una especial).
func TestDescartarTodoVaciaManoNoGana(t *testing.T) {
	b := newCB()
	da := b.act(KindDiscardAll, Blue)
	g := mkGame([][]Card{{b.num(Blue, 1), da, b.act(KindDraw2, Blue)}, {b.num(Green, 1)}}, b.num(Blue, 5), nil)
	mustFail(t, g, 0, play(da.ID), ErrIllegalMove)
}

// ---------- Salto, Reversa, Salta a todos ----------

func TestSaltaATodos(t *testing.T) {
	b := newCB()
	sa, r2 := b.act(KindSkipAll, Red), b.num(Red, 2)
	g := mkGame([][]Card{{sa, r2, b.num(Blue, 9)}, {b.num(Green, 1)}, {b.num(Green, 2)}}, b.num(Red, 5), nil)
	g.DrewThisTurn = true
	evs := mustApply(t, g, 0, play(sa.ID))
	if g.Turn != 0 || g.Phase != PhasePlay || g.DrewThisTurn {
		t.Fatalf("turn=%d drew=%v", g.Turn, g.DrewThisTurn)
	}
	if !hasEvent(evs, EvSkip, "Ana salta a todos") {
		t.Fatalf("evento: %+v", evs)
	}
	mustApply(t, g, 0, play(r2.ID))
	if g.Turn != 1 {
		t.Fatalf("turn=%d", g.Turn)
	}
}

func TestSaltoYReversa(t *testing.T) {
	b := newCB()
	// Dos jugadores: salto y reversa devuelven el turno al mismo.
	sk, rv := b.act(KindSkip, Red), b.act(KindReverse, Red)
	g := mkGame([][]Card{{sk, rv, b.num(Red, 1)}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(sk.ID))
	if g.Turn != 0 {
		t.Fatalf("salto con 2: turn=%d", g.Turn)
	}
	mustApply(t, g, 0, play(rv.ID))
	if g.Turn != 0 || g.Direction != -1 {
		t.Fatalf("reversa con 2: turn=%d dir=%d", g.Turn, g.Direction)
	}

	// Tres jugadores.
	b = newCB()
	sk, rv = b.act(KindSkip, Red), b.act(KindReverse, Red)
	g = mkGame([][]Card{{sk, b.num(Red, 1)}, {b.num(Green, 1)}, {rv, b.num(Red, 2)}}, b.num(Red, 5), nil)
	evs := mustApply(t, g, 0, play(sk.ID))
	if g.Turn != 2 || !hasEvent(evs, EvSkip, "Beto pierde el turno") {
		t.Fatalf("salto con 3: turn=%d evs=%+v", g.Turn, evs)
	}
	mustApply(t, g, 2, play(rv.ID))
	if g.Turn != 1 || g.Direction != -1 {
		t.Fatalf("reversa con 3: turn=%d dir=%d", g.Turn, g.Direction)
	}

	// Salto que pasa por encima de un eliminado.
	b = newCB()
	sk = b.act(KindSkip, Red)
	g = mkGame([][]Card{{sk, b.num(Red, 1)}, {}, {b.num(Green, 1)}, {b.num(Green, 2)}}, b.num(Red, 5), nil)
	g.Players[1].Eliminated = true
	mustApply(t, g, 0, play(sk.ID))
	if g.Turn != 3 {
		t.Fatalf("salto con eliminado: turn=%d", g.Turn)
	}
}

func TestJugadaNormal(t *testing.T) {
	b := newCB()
	r9, b5, g2, ysk, w := b.num(Red, 9), b.num(Blue, 5), b.num(Green, 2), b.act(KindSkip, Yellow), b.wild(KindColorRoulette)
	g := mkGame([][]Card{{r9, b5, g2, ysk, w}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	p := g.PlayableIDs(0)
	if !p[r9.ID] || !p[b5.ID] || p[g2.ID] || p[ysk.ID] || !p[w.ID] {
		t.Fatalf("PlayableIDs: %v", p)
	}
	if len(g.PlayableIDs(1)) != 0 {
		t.Fatal("fuera de turno nada es jugable")
	}
	g.Discard = append(g.Discard, b.act(KindSkip, Blue))
	g.CurrentColor = Blue
	if !g.CanPlay(0, ysk) || g.CanPlay(0, r9) || !g.CanPlay(0, b5) {
		t.Fatal("mismo tipo de accion debia ser jugable")
	}
}

// ---------- Robo obligatorio ----------

func TestRoboHastaJugable(t *testing.T) {
	b := newCB()
	r3 := b.num(Red, 3)
	g := mkGame([][]Card{{b.num(Blue, 1), b.num(Blue, 2)}, {b.num(Green, 1)}}, b.num(Red, 5), []Card{b.num(Green, 6), r3, b.num(Green, 7), b.num(Yellow, 8)})
	mustFail(t, g, 0, Action{Type: ActPass}, ErrCannotPass)
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if len(g.Players[0].Hand) != 5 || !g.DrewThisTurn || g.Turn != 0 || len(g.DrawPile) != 1 {
		t.Fatalf("hand=%d drew=%v turn=%d", len(g.Players[0].Hand), g.DrewThisTurn, g.Turn)
	}
	if !hasEvent(evs, EvDraw, "Ana robo 3 cartas") {
		t.Fatalf("evento: %+v", evs)
	}
	for _, e := range evs {
		if hasEvent([]Event{e}, e.Type, "Verde") || hasEvent([]Event{e}, e.Type, "Rojo 3") {
			t.Fatalf("un evento revela cartas robadas: %q", e.Text)
		}
	}
	mustFail(t, g, 0, Action{Type: ActDraw}, ErrWrongPhase)
	c := g.Clone()
	mustApply(t, c, 0, play(r3.ID))
	if c.Turn != 1 || c.DrewThisTurn {
		t.Fatalf("jugar tras robar: turn=%d", c.Turn)
	}
	mustApply(t, g, 0, Action{Type: ActPass})
	if g.Turn != 1 || g.DrewThisTurn {
		t.Fatalf("pasar: turn=%d", g.Turn)
	}
}

func TestRoboRebarajado(t *testing.T) {
	b := newCB()
	r1 := b.num(Red, 1)
	g := mkGame([][]Card{{b.num(Blue, 1)}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	top := g.Discard[0]
	g.Discard = []Card{r1, top}
	g.Players[0].CalledLast = true
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if !hasEvent(evs, EvReshuffle, "Se rebaraja el descarte (1 carta)") {
		t.Fatalf("evento: %+v", evs)
	}
	if len(g.Discard) != 1 || g.Top().ID != top.ID || !g.DrewThisTurn || len(g.Players[0].Hand) != 2 || g.Players[0].CalledLast {
		t.Fatalf("discard=%d drew=%v", len(g.Discard), g.DrewThisTurn)
	}
}

func TestRoboSinCartasPasaTurno(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Blue, 1)}, {b.num(Green, 1)}, {b.num(Green, 2)}}, b.num(Red, 5), []Card{b.num(Yellow, 2)})
	g.Discard = append([]Card{b.num(Green, 9)}, g.Discard...)
	evs := mustApply(t, g, 0, Action{Type: ActDraw})
	if g.Turn != 1 || g.DrewThisTurn || len(g.Players[0].Hand) != 3 {
		t.Fatalf("turn=%d hand=%d", g.Turn, len(g.Players[0].Hand))
	}
	if !hasEvent(evs, EvPass, "no encontro carta jugable") {
		t.Fatalf("evento: %+v", evs)
	}
}

// ---------- ULTIMA ----------

func TestUltimaVulnerableYAcusar(t *testing.T) {
	b := newCB()
	r1 := b.num(Red, 1)
	g := mkGame([][]Card{{r1, b.num(Blue, 2)}, {b.num(Green, 1)}, {b.num(Green, 2), b.num(Green, 3)}}, b.num(Red, 5), b.many(5, Yellow, 9))
	mustApply(t, g, 0, play(r1.ID))
	if !g.Players[0].Vulnerable || g.Players[0].CalledLast {
		t.Fatal("debia quedar vulnerable")
	}
	mustFail(t, g, 2, Action{Type: ActAccuse, Target: 1}, ErrNotVuln)
	mustFail(t, g, 2, Action{Type: ActAccuse, Target: 2}, ErrInvalidTgt)
	mustFail(t, g, 2, Action{Type: ActAccuse, Target: 7}, ErrInvalidTgt)
	evs := mustApply(t, g, 2, Action{Type: ActAccuse, Target: 0}) // fuera de turno
	if len(g.Players[0].Hand) != 3 || g.Players[0].Vulnerable {
		t.Fatalf("acusado: hand=%d vuln=%v", len(g.Players[0].Hand), g.Players[0].Vulnerable)
	}
	if !hasEvent(evs, EvAccuse, "Caro acuso a Ana: roba 2") {
		t.Fatalf("evento: %+v", evs)
	}
	if g.Turn != 1 {
		t.Fatal("acusar no debe cambiar el turno")
	}
	mustFail(t, g, 2, Action{Type: ActAccuse, Target: 0}, ErrNotVuln)
}

func TestUltimaCantarFueraDeTurno(t *testing.T) {
	b := newCB()
	r1 := b.num(Red, 1)
	g := mkGame([][]Card{{r1, b.num(Blue, 2)}, {b.num(Green, 1), b.num(Green, 4)}, {b.num(Green, 2), b.num(Green, 3)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, play(r1.ID))
	evs := mustApply(t, g, 0, Action{Type: ActCallLast})
	if g.Players[0].Vulnerable || !g.Players[0].CalledLast || !hasEvent(evs, EvCallLast, "Ana canto ULTIMA") {
		t.Fatal("cantar con 1 carta fuera de turno debia proteger")
	}
	mustFail(t, g, 0, Action{Type: ActCallLast}, ErrCannotCall) // ya canto
	mustFail(t, g, 2, Action{Type: ActCallLast}, ErrCannotCall) // 2 cartas sin ser actor
	mustFail(t, g, 1, Action{Type: ActAccuse, Target: 0}, ErrNotVuln)
}

func TestUltimaPredeclarar(t *testing.T) {
	b := newCB()
	r1 := b.num(Red, 1)
	g := mkGame([][]Card{{r1, b.num(Blue, 2)}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	mustApply(t, g, 0, Action{Type: ActCallLast})
	mustApply(t, g, 0, play(r1.ID))
	if g.Players[0].Vulnerable || !g.Players[0].CalledLast {
		t.Fatal("pre-declarar con 2 debia evitar la vulnerabilidad")
	}
	mustFail(t, g, 1, Action{Type: ActAccuse, Target: 0}, ErrNotVuln)
}

func TestUltimaCantarConTresFalla(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Red, 1), b.num(Blue, 2), b.num(Blue, 3)}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	mustFail(t, g, 0, Action{Type: ActCallLast}, ErrCannotCall)
	g.Phase = PhaseChooseColor
	g.Players[0].Hand = g.Players[0].Hand[:2]
	mustFail(t, g, 0, Action{Type: ActCallLast}, ErrCannotCall) // 2 cartas fuera de PhasePlay
}

func TestUltimaRoboLimpiaCanto(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{{b.num(Blue, 1), b.num(Blue, 2)}, {b.num(Green, 1)}}, b.num(Red, 5), []Card{b.num(Red, 3)})
	mustApply(t, g, 0, Action{Type: ActCallLast})
	mustApply(t, g, 0, Action{Type: ActDraw})
	if g.Players[0].CalledLast {
		t.Fatal("robar debe limpiar CalledLast")
	}
}

// ---------- Validaciones y atomicidad ----------

func TestValidacionesNoMutan(t *testing.T) {
	b := newCB()
	r1, w := b.num(Red, 1), b.wild(KindDraw6)
	beto := b.num(Green, 1)
	g := mkGame([][]Card{{r1, w, b.num(Blue, 7)}, {beto, b.num(Red, 2)}, {b.num(Red, 3)}, {}}, b.num(Red, 5), b.many(5, Yellow, 9))
	g.Players[3].Eliminated = true
	mustFail(t, g, 1, play(beto.ID), ErrNotYourTurn)
	mustFail(t, g, 1, Action{Type: ActDraw}, ErrNotYourTurn)
	mustFail(t, g, 0, play(beto.ID), ErrCardNotOwned)
	mustFail(t, g, 0, play(99999), ErrCardNotOwned)
	mustFail(t, g, 0, play(g.Players[0].Hand[2].ID), ErrIllegalMove)
	mustFail(t, g, 0, Action{Type: ActChooseColor, Color: Blue}, ErrWrongPhase)
	mustFail(t, g, 0, Action{Type: ActChooseSwap, Target: 1}, ErrWrongPhase)
	mustFail(t, g, 0, Action{Type: ActPass}, ErrCannotPass)
	mustFail(t, g, 0, Action{Type: "bailar"}, ErrUnknownAct)
	mustFail(t, g, 5, Action{Type: ActDraw}, ErrUnknownSeat)
	mustFail(t, g, -1, Action{Type: ActDraw}, ErrUnknownSeat)
	mustFail(t, g, 3, Action{Type: ActDraw}, ErrEliminated)
	mustFail(t, g, 1, Action{Type: ActAccuse, Target: 3}, ErrInvalidTgt)
	mustApply(t, g, 0, play(w.ID))
	mustFail(t, g, 0, Action{Type: ActChooseColor, Color: "rosa"}, ErrInvalidColor)
	mustFail(t, g, 0, Action{Type: ActChooseSwap, Target: 1}, ErrWrongPhase)
	mustApply(t, g, 0, Action{Type: ActChooseColor, Color: Red})
	g.Phase = PhaseFinished
	g.Winner = 0
	mustFail(t, g, 1, Action{Type: ActDraw}, ErrGameOver)
	mustFail(t, g, 1, Action{Type: ActCallLast}, ErrGameOver)
	if _, _, ok := BotNext(g, newRNG()); ok {
		t.Fatal("BotNext no debe actuar en partida terminada")
	}
}

// No se puede ganar con una carta especial: la ultima carta debe ser un
// numero. Una especial sola en la mano no se puede jugar (hay que robar).
func TestNoSeGanaConEspecial(t *testing.T) {
	b := newCB()
	for _, last := range []Card{b.wild(KindDraw10), b.wild(KindWild), b.act(KindSkip, Red), b.act(KindDraw2, Red), b.act(KindReverse, Red)} {
		g := mkGame([][]Card{{last}, {b.num(Green, 1)}}, b.num(Red, 5), b.many(3, Blue, 4))
		if g.CanPlay(0, last) || !g.ClosesWithSpecial(0, last) {
			t.Errorf("%s como ultima carta: CanPlay deberia ser false", last.Kind)
		}
		if len(g.PlayableIDs(0)) != 0 {
			t.Errorf("%s: PlayableIDs deberia estar vacio", last.Kind)
		}
		mustFail(t, g, 0, play(last.ID), ErrIllegalMove)
		mustApply(t, g, 0, Action{Type: ActDraw})
		if g.Phase == PhaseFinished {
			t.Errorf("%s: la partida termino", last.Kind)
		}
	}
}

// Con dos cartas, la especial si se juega (deja un numero para cerrar).
func TestEspecialPenultimaSePuedeJugar(t *testing.T) {
	b := newCB()
	sk := b.act(KindSkip, Red)
	g := mkGame([][]Card{{sk, b.num(Blue, 2)}, {b.num(Green, 1)}, {b.num(Green, 3)}}, b.num(Red, 5), nil)
	if !g.CanPlay(0, sk) || g.ClosesWithSpecial(0, sk) {
		t.Fatal("la especial penultima deberia poder jugarse")
	}
}

// Descartar todo que vaciaria la mano tambien cerraria con una especial.
func TestDescartarTodoNoCierra(t *testing.T) {
	b := newCB()
	da := b.act(KindDiscardAll, Red)
	g := mkGame([][]Card{{da, b.num(Red, 2), b.num(Red, 8)}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	if g.CanPlay(0, da) {
		t.Fatal("descartar todo vaciaria la mano: no deberia poder jugarse")
	}
	g2 := mkGame([][]Card{{da, b.num(Red, 2), b.num(Blue, 8)}, {b.num(Green, 1)}}, b.num(Red, 5), nil)
	if !g2.CanPlay(0, da) {
		t.Fatal("descartar todo que deja una carta deberia poder jugarse")
	}
}

// TestPiedadAlargaLaPausa: si el robo elimina, la pausa cubre tambien la
// animacion de eliminacion (sello); la cascada (LastDraw) dura lo mismo.
func TestPiedadAlargaLaPausa(t *testing.T) {
	b := newCB()
	g := mkGame([][]Card{b.many(25, Blue, 3), {b.num(Red, 1)}, {b.num(Red, 2)}}, b.wild(KindDraw10), b.many(10, Green, 9))
	g.Direction = -1
	g.PendingDraw, g.StackMin = 10, 10
	mustApply(t, g, 0, Action{Type: ActDraw})
	cascade := int64(5 * DrawPauseMsPerCard)
	if g.LastDraw == nil || g.LastDraw.UntilMs != cascade {
		t.Fatalf("cascada: %+v", g.LastDraw)
	}
	if g.Clock.PausedUntilMs != cascade+ElimPauseMs {
		t.Fatalf("pausa %d, quiero %d", g.Clock.PausedUntilMs, cascade+ElimPauseMs)
	}
}
