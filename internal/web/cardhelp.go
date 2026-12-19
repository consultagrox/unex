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

// group marca la carta como la primera de un grupo de la ayuda.
func group(title string, hc view.HelpCard) view.HelpCard {
	hc.Group = title
	return hc
}

// helpData es el contenido fijo del panel de ayuda.
var helpData = view.Help{Cards: []view.HelpCard{
	group("Cartas de numero", helpCard(engine.KindNumber, engine.Red, 5, "Numero",
		"Se juega sobre el mismo color o el mismo numero. No tiene efecto: le toca al siguiente. En Extremo hay numeros del 0 al 10.", "all")),
	// Cartas de accion (con color).
	group("Cartas de accion", helpCard(engine.KindDraw2, engine.Yellow, 0, "Toma 2",
		"El siguiente jugador en el orden actual toma 2 cartas y pierde su turno, salvo que apile otra carta de robo: el total se acumula hasta que alguien no pueda o no quiera apilar.", "all")),
	helpCard(engine.KindDraw4, engine.Red, 0, "Toma 4",
		"Al jugarla, el siguiente jugador toma 4 cartas y pierde su turno (o apila un +4 o mas). Tiene color: va sobre su color o sobre otro +4.", "no_mercy"),
	helpCard(engine.KindSkip, engine.Blue, 0, "Salta",
		"Al jugarla, el siguiente jugador en el orden actual pierde su turno.", "all"),
	helpCard(engine.KindReverse, engine.Green, 0, "Reversa",
		"Cambia el sentido del juego: si iba hacia la derecha ahora va hacia la izquierda, y al reves. Con solo 2 jugadores salta al otro y vuelves a jugar.", "all"),
	helpCard(engine.KindDiscardAll, engine.Blue, 0, "Tira un color",
		"Tiras todas las cartas de tu mano del mismo color que esta; quedan debajo de la carta Tira un color. Si te quedas sin cartas, ganas.", "no_mercy"),
	helpCard(engine.KindSkipAll, engine.Green, 0, "Salta a todos",
		"Saltas a todos los jugadores y vuelves a jugar enseguida.", "no_mercy"),
	// Comodines (sin color: se juegan sobre cualquier carta).
	group("Cartas comodin", helpCard(engine.KindReverseDraw4, engine.ColorNone, 0, "Comodin reversa toma 4",
		"Eliges color y se invierte el sentido; el siguiente jugador en el nuevo sentido toma 4 cartas y pierde su turno. Con 2 jugadores el otro toma 4 y vuelves a jugar. Se puede apilar para devolver el castigo.", "no_mercy")),
	helpCard(engine.KindReverseDraw8, engine.ColorNone, 0, "Comodin reversa toma 8",
		"Igual que la Reversa toma 4 pero el siguiente toma 8 cartas (o apila +8 o mas).", "no_mercy"),
	helpCard(engine.KindDraw6, engine.ColorNone, 0, "Comodin toma 6",
		"Eliges color y el siguiente jugador toma 6 cartas y pierde su turno (o apila +6 o mas).", "no_mercy"),
	helpCard(engine.KindDraw10, engine.ColorNone, 0, "Comodin toma 10",
		"Eliges color y el siguiente jugador toma 10 cartas y pierde su turno (o apila otro +10).", "no_mercy"),
	helpCard(engine.KindColorRoulette, engine.ColorNone, 0, "Comodin ruleta de color",
		"El siguiente jugador elige un color y da vuelta cartas del mazo de a una hasta sacar una de ese color (los comodines no cuentan). Se queda con todas las cartas que dio vuelta y pierde su turno.", "no_mercy"),
	helpCard(engine.KindWild, engine.ColorNone, 0, "Comodin",
		"La carta negra sin color: se juega sobre cualquier carta y eliges el color que sigue.", "classic"),
	helpCard(engine.KindWildDraw4, engine.ColorNone, 0, "Comodin toma 4",
		"Como el Comodin, y ademas el siguiente jugador toma 4 cartas y pierde su turno (o apila).", "classic"),
	// Reglas opcionales.
	group("Reglas opcionales", helpCard(engine.KindNumber, engine.Yellow, 7, "7 intercambia",
		"Solo con la regla opcional activa: al jugar un 7 eliges a un rival y cambias tu mano por la suya.", "house")),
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

	// Lo que queda en la mano tras jugarla (Tira un color se lleva su color).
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
			return "Apilas +" + strconv.Itoa(c.DrawValue()) + ": el acumulado sube a +" + strconv.Itoa(total) + " y " + who + " debe tomarlo o seguir apilando."
		}
		return who + " toma " + strconv.Itoa(total) + " cartas y pierde el turno, salvo que apile otra carta de robo."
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
			tip = "Tiras ademas " + cardsCount(gone) + " " + engine.ColorName(c.Color) + " de tu mano (te quedan " + strconv.Itoa(left) + ")."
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
		tip = nextName + " elige un color y da vuelta cartas hasta encontrarlo (los comodines no cuentan): se queda con todas y pierde el turno."
	case engine.KindWild:
		tip = "Eliges el nuevo color. Luego juega " + nextName + "."
	}
	if left == 1 && !g.Players[seat].CalledLast {
		if g.TimedUNO {
			tip += " Pulsa ¡UNO! (U) cuando aparezca el aviso."
		} else {
			tip += " Te quedara 1 carta: canta ULTIMA (U)."
		}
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
