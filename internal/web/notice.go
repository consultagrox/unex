package web

import (
	"strconv"

	"avalancha/internal/engine"
	"avalancha/internal/view"
)

// Avisos de eventos especiales (v5). El engine anota en Game.LastNotice que
// paso en la ultima accion; aqui se escribe desde el punto de vista de quien
// mira. Solo usa nombres, cantidades y colores ya publicos (nunca cartas).

const (
	noticeOtherMs = 3500 // entre otros jugadores
	noticeMeMs    = 6000 // te afecta o lo hiciste tu
)

// buildNotice devuelve el aviso para el espectador mySeat a la hora nowMs,
// o nil si no hay o ya vencio. El fin por tiempo gana a cualquier aviso.
func buildNotice(g *engine.Game, mySeat int, nowMs int64) *view.Notice {
	if g.EndReason == engine.EndTimeUp {
		return &view.Notice{ID: g.Clock.RefMs, Kind: "time_up", Text: "Se acabo el tiempo", Tone: "other", Seat: -1, Actor: -1}
	}
	ni := g.LastNotice
	if ni == nil {
		return nil
	}
	seatOK := func(s int) bool { return s >= 0 && s < len(g.Players) }
	actor, target := ni.Actor, ni.Target
	if !seatOK(actor) {
		actor = engine.NoSeat
	}
	if !seatOK(target) {
		target = engine.NoSeat
	}
	name := func(s int) string {
		if s == engine.NoSeat {
			return "?"
		}
		return g.Players[s].Name
	}
	x, y := name(actor), name(target)
	n := strconv.Itoa(ni.N)
	col := engine.ColorName(ni.Color)

	// Texto si te afecta, si lo hiciste tu y entre otros ("" = no aplica).
	var me, mine, other string
	switch ni.Kind {
	case engine.NoticeSkip:
		me, mine, other = x+" te salto: pierdes el turno", "Saltaste a "+y, x+" salto a "+y
	case engine.NoticeSkipAll:
		mine, other = "Saltaste a todos: vuelves a jugar", x+" salta a todos y vuelve a jugar"
	case engine.NoticeReverse:
		mine, other = "Cambiaste el sentido de giro", x+" cambio el sentido de giro"
	case engine.NoticeStack:
		me, mine, other = "Te tiran +"+n+": apila o roba "+n, "Le tiras +"+n+" a "+y, x+" le tira +"+n+" a "+y
	case engine.NoticeStackTaken:
		mine, other = "Robaste "+n+" cartas del acumulado", x+" roba "+n+" cartas del acumulado"
	case engine.NoticeDiscardAll:
		mine, other = "Descartaste "+n+" cartas mas", x+" descarta "+n+" cartas mas"
	case engine.NoticeRoulette:
		me, mine, other = "Ruleta: elige un color", "Ruleta para "+y, x+" juega la ruleta: "+y+" elige color"
	case engine.NoticeRouletteReveal:
		mine, other = "Ruleta: robaste "+n+" hasta sacar "+col, "Ruleta: "+x+" roba "+n+" hasta sacar "+col
	case engine.NoticeSwap:
		me, mine, other = x+" te cambio la mano", "Cambiaste tu mano con "+y, x+" cambio su mano con "+y
	case engine.NoticeRotate:
		me, other = "Todas las manos rotan: tienes otra mano", "Todas las manos rotan"
	case engine.NoticeAccuse:
		me, mine, other = x+" te acuso: robas "+n, "Acusaste a "+y+": roba "+n, x+" acuso a "+y+": roba "+n
	case engine.NoticeCallLast:
		mine, other = "Cantaste ULTIMA", x+" canta ULTIMA: le queda 1"
	case engine.NoticeColor:
		mine, other = "Elegiste "+col, x+" elige "+col
	case engine.NoticeOutOfTurn:
		mine, other = "Tiraste fuera de turno: +"+n, x+" tiro fuera de turno: +"+n
	case engine.NoticeEliminated:
		mine, other = "Quedaste eliminado (Piedad)", x+" queda eliminado (Piedad)"
	case engine.NoticeTimeout:
		mine, other = "Se acabo tu tiempo: pierdes el turno", x+" se quedo sin tiempo"
		if ni.N > 0 {
			mine, other = "Se acabo tu tiempo: robaste "+n, x+" se quedo sin tiempo: roba "+n
		}
	default:
		return nil
	}

	alive := seatOK(mySeat) && !g.Players[mySeat].Eliminated
	text, tone := other, "other"
	switch {
	case ni.Kind == engine.NoticeRotate && alive:
		text, tone = me, "me"
	case ni.Kind == engine.NoticeTimeout && actor == mySeat && actor != engine.NoSeat:
		text, tone = mine, "me" // te afecta: tono de alerta, no de logro
	case ni.Kind != engine.NoticeRotate && me != "" && target == mySeat && target != engine.NoSeat:
		text, tone = me, "me"
	case mine != "" && actor == mySeat && actor != engine.NoSeat:
		text, tone = mine, "mine"
	}

	life := int64(noticeOtherMs)
	if tone != "other" {
		life = noticeMeMs
	}
	left := ni.AtMs + life - nowMs
	if left <= 0 {
		return nil
	}

	seat := target
	if seat == engine.NoSeat {
		seat = actor
	}
	if ni.Kind == engine.NoticeRotate || seat == engine.NoSeat {
		seat = -1
	}
	who := actor
	if who == engine.NoSeat {
		who = -1
	}
	return &view.Notice{ID: ni.AtMs, Kind: string(ni.Kind), Text: text, Tone: tone, Seat: seat, Actor: who, LeftMs: left}
}
