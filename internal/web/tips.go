package web

import (
	"strconv"
	"strings"

	"avalancha/internal/engine"
)

// Textos de ayuda para el jugador (tooltip de cada carta y pista de turno).
// Son solo presentacion: se derivan del estado del engine sin cambiarlo y
// solo describen cartas que el espectador ya puede ver (su mano y el tope).
// Todo en ASCII, como el resto de la interfaz.

// cardTip explica que hace la carta al jugarla, segun el modo y las reglas
// opcionales de la partida. hand es la mano de quien la mira (para contar
// lo que arrastra Descartar todo); puede ser nil (tope del descarte).
// Devuelve "" para los numeros sin efecto.
func cardTip(g *engine.Game, c engine.Card, hand []engine.Card) string {
	classic := g.GameMode() == engine.ModeClassic
	v := c.DrawValue()
	stackRule := "salvo que apile +" + strconv.Itoa(v) + " o mas"
	if classic {
		stackRule = "salvo que apile otra carta de robo"
	}
	switch c.Kind {
	case engine.KindNumber:
		switch {
		case c.Number == 7 && g.Rule7Active():
			return "Eliges un rival e intercambias tu mano completa con la suya."
		case c.Number == 0 && g.Rule0Active():
			return "Todas las manos pasan al siguiente jugador en el sentido de giro."
		}
		return ""
	case engine.KindSkip:
		return "El siguiente jugador pierde su turno."
	case engine.KindReverse:
		if g.AliveCount() == 2 {
			return "Con 2 jugadores actua como salto: vuelves a jugar."
		}
		return "Cambia el sentido de giro."
	case engine.KindDraw2, engine.KindDraw4:
		return "El siguiente roba " + strconv.Itoa(v) + " y pierde el turno, " + stackRule + "."
	case engine.KindSkipAll:
		return "Saltas a todos los rivales: vuelves a jugar."
	case engine.KindDiscardAll:
		n := 0
		for _, h := range hand {
			if h.ID != c.ID && !h.IsWild() && h.Color == c.Color {
				n++
			}
		}
		col := strings.ToLower(engine.ColorName(c.Color))
		switch {
		case hand == nil:
			return "Ademas se descartan todas las cartas de ese color de la mano."
		case n == 0:
			return "Descarta todas tus cartas " + col + ". Ahora no arrastra ninguna otra."
		case n == 1:
			return "Ademas descartas tu otra carta de color " + col + "."
		}
		return "Ademas descartas tus otras " + strconv.Itoa(n) + " cartas de color " + col + "."
	case engine.KindReverseDraw4, engine.KindReverseDraw8:
		return "Comodin: cambia el sentido y el siguiente en el nuevo sentido roba " +
			strconv.Itoa(v) + ", " + stackRule + ". Luego eliges el color."
	case engine.KindDraw6, engine.KindDraw10, engine.KindWildDraw4:
		return "Comodin: el siguiente roba " + strconv.Itoa(v) + " y pierde el turno, " +
			stackRule + ". Luego eliges el color."
	case engine.KindColorRoulette:
		return "Comodin: el siguiente elige un color y roba cartas hasta sacar una de ese color. Pierde el turno."
	case engine.KindWild:
		return "Comodin: se juega sobre cualquier carta y eliges el color."
	}
	return ""
}

// matchText describe con que se puede responder al tope: "Verde o un 9".
func matchText(g *engine.Game) string {
	col := engine.ColorName(g.CurrentColor)
	top := g.Top()
	switch {
	case top.ID == 0 || top.IsWild():
		return col
	case top.Kind == engine.KindNumber:
		return col + " o un " + strconv.Itoa(top.Number)
	}
	return col + " o otra carta " + strings.TrimPrefix(top.Name(), engine.ColorName(top.Color)+" ")
}

// stackText describe que se puede apilar sobre el acumulado.
func stackText(g *engine.Game) string {
	if g.GameMode() == engine.ModeClassic {
		return "cualquier carta de robo"
	}
	return "+" + strconv.Itoa(g.StackMin) + " o mas"
}

// cardHint dice si la carta se puede jugar ahora y, si no, por que.
func cardHint(g *engine.Game, seat int, c engine.Card, playable bool) string {
	if g.Phase == engine.PhaseFinished || g.Players[seat].Eliminated {
		return ""
	}
	if g.Actor() != seat {
		if g.OutOfTurnPenalty {
			return "No es tu turno: si la tiras, vuelve a tu mano y robas " + strconv.Itoa(engine.OutOfTurnPenal) + "."
		}
		return "Espera tu turno para jugarla."
	}
	if g.Phase != engine.PhasePlay {
		return ""
	}
	if !playable && g.ClosesWithSpecial(seat, c) {
		return "No se puede ganar con una carta especial: la ultima tiene que ser un numero."
	}
	if playable {
		if g.PendingDraw > 0 {
			return "Puedes apilarla sobre el +" + strconv.Itoa(g.PendingDraw) + "."
		}
		return "Puedes jugarla ahora."
	}
	if g.PendingDraw > 0 {
		return "Hay +" + strconv.Itoa(g.PendingDraw) + " acumulado: solo sirve " + stackText(g) + "."
	}
	return "No combina con el tope: necesitas " + matchText(g) + "."
}

// lastSpecial indica si a seat le queda una sola carta y es especial (no
// puede cerrar la partida con ella).
func lastSpecial(g *engine.Game, seat int) bool {
	h := g.Players[seat].Hand
	return len(h) == 1 && g.ClosesWithSpecial(seat, h[0])
}

// turnHint es la pista breve de que hacer en el propio turno de juego.
func turnHint(g *engine.Game, seat int, playable map[int]bool, canCallLast bool) string {
	var b strings.Builder
	if canCallLast && len(g.Players[seat].Hand) == 2 {
		b.WriteString("Te quedan 2: canta ULTIMA antes de jugar. ")
	}
	has := len(playable) > 0
	switch {
	case g.PendingDraw > 0 && has:
		b.WriteString("Te tiran +" + strconv.Itoa(g.PendingDraw) + ": apila " + stackText(g) +
			" o roba " + strconv.Itoa(g.PendingDraw) + ".")
	case g.PendingDraw > 0:
		b.WriteString("Te tiran +" + strconv.Itoa(g.PendingDraw) + " y no puedes apilar: roba " +
			strconv.Itoa(g.PendingDraw) + ".")
	case g.DrewThisTurn && has:
		b.WriteString("Ya robaste: juega una carta marcada o pasa.")
	case g.DrewThisTurn:
		b.WriteString("Ya robaste y nada combina: pasa el turno.")
	case has:
		b.WriteString("Juega " + matchText(g) + ", o roba.")
	case lastSpecial(g, seat):
		b.WriteString("Tu ultima carta es especial y no se puede ganar con ella: roba.")
	default:
		b.WriteString("Nada combina con " + matchText(g) + ": roba.")
	}
	return b.String()
}
