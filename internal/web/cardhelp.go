package web

import (
	"strconv"

	"avalancha/internal/engine"
	"avalancha/internal/view"
)

// Ayuda de cartas (v6): el panel "?" con lo que hace cada carta y el texto
// que aparece al pasar el puntero por una carta de la mano en tu turno.

// helpCard arma una entrada de la ayuda con una carta de ejemplo.
func helpCard(k engine.Kind, c engine.Color, n int, title, text, modes string) view.HelpCard {
	tags := map[string]string{"all": "Ambos modos", "classic": "Clasico", "no_mercy": "Extremo", "house": "Regla opcional"}
	return view.HelpCard{
		Card:    viewCard(engine.Card{Kind: k, Color: c, Number: n}, false),
		Title:   title,
		Text:    text,
		Modes:   modes,
		ModeTag: tags[modes],
	}
}

// helpData es el contenido fijo del panel de ayuda.
var helpData = view.Help{Cards: []view.HelpCard{
	helpCard(engine.KindNumber, engine.Red, 5, "Numero",
		"Se juega sobre el mismo color o el mismo numero. No tiene efecto: le toca al siguiente. En Extremo hay numeros del 0 al 10.", "all"),
	helpCard(engine.KindSkip, engine.Blue, 0, "Salto",
		"El siguiente jugador pierde su turno.", "all"),
	helpCard(engine.KindReverse, engine.Green, 0, "Reversa",
		"Invierte el sentido de giro. Con 2 jugadores funciona como un salto: vuelves a jugar.", "all"),
	helpCard(engine.KindDraw2, engine.Yellow, 0, "+2",
		"El siguiente roba 2 cartas y pierde el turno, salvo que responda apilando otra carta de robo: el total se acumula hasta que alguien no pueda o no quiera apilar.", "all"),
	helpCard(engine.KindWild, engine.ColorNone, 0, "Comodin",
		"Se juega sobre cualquier carta. Eliges el nuevo color.", "classic"),
	helpCard(engine.KindWildDraw4, engine.ColorNone, 0, "Comodin +4",
		"Se juega sobre cualquier carta: eliges color y el siguiente roba 4 (o apila).", "classic"),
	helpCard(engine.KindDraw4, engine.Red, 0, "+4 de color",
		"Como el +2 pero suma 4. Tiene color: se juega sobre su color o sobre otro +4.", "no_mercy"),
	helpCard(engine.KindSkipAll, engine.Green, 0, "Salta a todos",
		"Saltas a todos los demas y vuelves a jugar enseguida.", "no_mercy"),
	helpCard(engine.KindDiscardAll, engine.Blue, 0, "Descartar todo",
		"Ademas de esta carta, descartas todas las cartas de ese color que tengas en la mano. Si te quedas sin cartas, ganas.", "no_mercy"),
	helpCard(engine.KindReverseDraw4, engine.ColorNone, 0, "Reversa +4",
		"Comodin: eliges color, se invierte el sentido y el nuevo siguiente roba 4 (o apila).", "no_mercy"),
	helpCard(engine.KindDraw6, engine.ColorNone, 0, "+6",
		"Comodin: eliges color y el siguiente roba 6 (o apila +6 o mas).", "no_mercy"),
	helpCard(engine.KindReverseDraw8, engine.ColorNone, 0, "Reversa +8",
		"Comodin: eliges color, se invierte el sentido y el nuevo siguiente roba 8 (o apila +8 o mas).", "no_mercy"),
	helpCard(engine.KindDraw10, engine.ColorNone, 0, "+10",
		"Comodin: eliges color y el siguiente roba 10 (o apila otro +10).", "no_mercy"),
	helpCard(engine.KindColorRoulette, engine.ColorNone, 0, "Ruleta de color",
		"Comodin: el siguiente elige un color y da vuelta cartas del mazo hasta encontrar una de ese color. Se queda con todas y pierde el turno.", "no_mercy"),
	helpCard(engine.KindNumber, engine.Yellow, 7, "7 intercambia",
		"Solo con la regla opcional activa: al jugar un 7 eliges a un rival y cambias tu mano por la suya.", "house"),
	helpCard(engine.KindNumber, engine.Green, 0, "0 rota",
		"Solo con la regla opcional activa: al jugar un 0 cada jugador pasa su mano al siguiente, en el sentido de giro.", "house"),
}}

// cardTip describe lo que hara la carta c de la mano de seat si la juega
// ahora (playable) o por que no puede jugarla. g esta en PhasePlay y es el
// turno de seat (lo garantiza buildTable).
func cardTip(g *engine.Game, seat int, c engine.Card, playable bool) string {
	if !playable {
		return blockedTip(g, seat, c)
	}
	dir := g.Direction
	if dir == 0 {
		dir = 1
	}
	next := g.NextAlive(seat, dir)
	prev := g.NextAlive(seat, -dir)
	alive := g.AliveCount()
	nextName := g.PlayerName(next)
	hand := g.Players[seat].Hand

	// Lo que queda en la mano tras jugarla (Descartar todo se lleva su color).
	left := len(hand) - 1
	if c.Kind == engine.KindDiscardAll {
		for _, h := range hand {
			if h.ID != c.ID && h.Color == c.Color {
				left--
			}
		}
	}
	if left == 0 {
		return "Es tu ultima carta: al jugarla ganas la partida!"
	}

	var tip string
	total := g.PendingDraw + c.DrawValue()
	stackTip := func(who string) string {
		if g.PendingDraw > 0 {
			return "Apilas +" + strconv.Itoa(c.DrawValue()) + ": el acumulado sube a +" + strconv.Itoa(total) + " y " + who + " debe robarlo o seguir apilando."
		}
		return who + " roba " + strconv.Itoa(total) + " cartas y pierde el turno, salvo que apile otra carta de robo."
	}
	switch c.Kind {
	case engine.KindNumber:
		switch {
		case c.Number == 7 && g.Rule7Active():
			tip = "Regla 7: eliges a un rival y cambias tu mano por la suya."
		case c.Number == 0 && g.Rule0Active():
			tip = "Regla 0: tu mano pasa a " + nextName + " y recibes la de " + g.PlayerName(prev) + "."
		case c.Color != g.CurrentColor:
			tip = "Cambia el color a " + engine.ColorName(c.Color) + ". Luego juega " + nextName + "."
		default:
			tip = "Sin efecto especial. Luego juega " + nextName + "."
		}
	case engine.KindSkip:
		after := g.NextAlive(next, dir)
		if after == seat {
			tip = nextName + " pierde el turno: vuelves a jugar."
		} else {
			tip = nextName + " pierde el turno; despues juega " + g.PlayerName(after) + "."
		}
	case engine.KindReverse:
		if alive == 2 {
			tip = "Cambia el sentido: con 2 jugadores vuelves a jugar."
		} else {
			tip = "Cambia el sentido de giro: ahora juega " + g.PlayerName(prev) + " en lugar de " + nextName + "."
		}
	case engine.KindDraw2, engine.KindDraw4:
		tip = stackTip(nextName)
	case engine.KindSkipAll:
		tip = "Saltas a todos y vuelves a jugar."
	case engine.KindDiscardAll:
		gone := len(hand) - 1 - left
		if gone == 0 {
			tip = "No tienes otras cartas " + engine.ColorName(c.Color) + ": solo cambia el color."
		} else {
			tip = "Descartas ademas " + cardsCount(gone) + " " + engine.ColorName(c.Color) + " de tu mano (te quedan " + strconv.Itoa(left) + ")."
		}
	case engine.KindReverseDraw4, engine.KindReverseDraw8:
		who := g.PlayerName(prev)
		if alive == 2 {
			who = nextName
		}
		tip = "Eliges color y se invierte el sentido. " + stackTip(who)
	case engine.KindDraw6, engine.KindDraw10, engine.KindWildDraw4:
		tip = "Eliges color. " + stackTip(nextName)
	case engine.KindColorRoulette:
		tip = nextName + " elige un color y da vuelta cartas hasta encontrarlo: se queda con todas y pierde el turno."
	case engine.KindWild:
		tip = "Eliges el nuevo color. Luego juega " + nextName + "."
	}
	if left == 1 && !g.Players[seat].CalledLast {
		tip += " Te quedara 1 carta: canta ULTIMA (U)."
	}
	if left == 1 && !g.SpecialWinAllowed() {
		for _, h := range hand {
			if h.ID != c.ID && !(c.Kind == engine.KindDiscardAll && h.Color == c.Color) && h.Kind != engine.KindNumber {
				tip += " Ojo: esa ultima carta es especial y no sirve para ganar."
			}
		}
	}
	return tip
}

// blockedTip explica por que una carta de la mano no se puede jugar ahora.
func blockedTip(g *engine.Game, seat int, c engine.Card) string {
	if g.SpecialLastBlocked(seat, c) {
		return "No se puede ganar con una carta especial: tu ultima carta debe ser un numero. Roba o juega otra antes."
	}
	if g.PendingDraw > 0 {
		p := "+" + strconv.Itoa(g.PendingDraw)
		if g.GameMode() == engine.ModeClassic {
			return "Hay " + p + " acumulado: solo puedes apilar otra carta de robo o robar."
		}
		return "Hay " + p + " acumulado: solo puedes apilar +" + strconv.Itoa(g.StackMin) + " o mas, o robar."
	}
	top := g.Top()
	what := engine.ColorName(g.CurrentColor)
	if top.Kind == engine.KindNumber {
		what += " ni con el " + strconv.Itoa(top.Number)
	} else if !top.IsWild() {
		what += " ni con " + top.Label()
	}
	return "No coincide con el color " + what + "."
}

// cardsCount devuelve "1 carta" o "N cartas".
func cardsCount(n int) string {
	if n == 1 {
		return "1 carta"
	}
	return strconv.Itoa(n) + " cartas"
}
