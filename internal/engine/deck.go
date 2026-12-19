package engine

import (
	"math/rand/v2"
	"strconv"
	"strings"
)

// Composicion del mazo no_mercy por color (cartas con color) segun
// docs/ARQUITECTURA.md, seccion v3 (176 cartas).
const (
	perNumber        = 2  // copias de cada numero 0..maxNumberNoMercy por color
	maxNumberNoMercy = 10 // v3: el mazo no_mercy incluye el 10
	perSkip          = 3
	perReverse       = 3
	perDraw2         = 2
	perDraw4         = 2
	perSkipAll       = 2
	perDiscardAll    = 3

	numReverseDraw4  = 8
	numDraw6         = 4
	numReverseDraw8  = 4
	numDraw10        = 4
	numColorRoulette = 8

	// DeckSize es el total de cartas del mazo no_mercy (v3). Los estados v2
	// guardados conservan sus 164 cartas: no usar esta constante para validar
	// una partida ya creada.
	DeckSize = 176
)

// Composicion del mazo classic.
const (
	classicPerZero    = 1 // un 0 por color
	classicPerNumber  = 2 // dos de cada 1-9 por color
	classicPerSkip    = 2
	classicPerReverse = 2
	classicPerDraw2   = 2
	classicWild       = 4
	classicWildDraw4  = 4

	// DeckSizeClassic es el total de cartas del mazo classic.
	DeckSizeClassic = 108
)

// DeckSizeFor devuelve el tamano del mazo del modo (vacio o desconocido ->
// DefaultMode).
func DeckSizeFor(m Mode) int {
	if m == ModeClassic {
		return DeckSizeClassic
	}
	return DeckSize
}

// NewDeck devuelve el mazo completo del modo, sin barajar, con IDs 1..N
// (176 en no_mercy, 108 en classic). Modo vacio o desconocido -> DefaultMode.
func NewDeck(mode Mode) []Card {
	deck := make([]Card, 0, DeckSizeFor(mode))
	id := 0
	add := func(k Kind, c Color, n int, count int) {
		for i := 0; i < count; i++ {
			id++
			deck = append(deck, Card{ID: id, Kind: k, Color: c, Number: n})
		}
	}
	if mode == ModeClassic {
		for _, c := range Colors {
			add(KindNumber, c, 0, classicPerZero)
			for n := 1; n <= 9; n++ {
				add(KindNumber, c, n, classicPerNumber)
			}
			add(KindSkip, c, 0, classicPerSkip)
			add(KindReverse, c, 0, classicPerReverse)
			add(KindDraw2, c, 0, classicPerDraw2)
		}
		add(KindWild, ColorNone, 0, classicWild)
		add(KindWildDraw4, ColorNone, 0, classicWildDraw4)
		return deck
	}
	for _, c := range Colors {
		for n := 0; n <= maxNumberNoMercy; n++ {
			add(KindNumber, c, n, perNumber)
		}
		add(KindSkip, c, 0, perSkip)
		add(KindReverse, c, 0, perReverse)
		add(KindDraw2, c, 0, perDraw2)
		add(KindDraw4, c, 0, perDraw4)
		add(KindSkipAll, c, 0, perSkipAll)
		add(KindDiscardAll, c, 0, perDiscardAll)
	}
	add(KindReverseDraw4, ColorNone, 0, numReverseDraw4)
	add(KindDraw6, ColorNone, 0, numDraw6)
	add(KindReverseDraw8, ColorNone, 0, numReverseDraw8)
	add(KindDraw10, ColorNone, 0, numDraw10)
	add(KindColorRoulette, ColorNone, 0, numColorRoulette)
	return deck
}

// shuffleCards baraja in situ con el rng inyectado.
func shuffleCards(cards []Card, rng *rand.Rand) {
	rng.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
}

// IsWild indica si la carta es un comodin (no tiene color propio).
func (c Card) IsWild() bool {
	switch c.Kind {
	case KindReverseDraw4, KindReverseDraw8, KindDraw6, KindDraw10, KindColorRoulette, KindWild, KindWildDraw4:
		return true
	}
	return false
}

// DrawValue devuelve el valor de robo de la carta (0 si no es carta de robo).
func (c Card) DrawValue() int {
	switch c.Kind {
	case KindDraw2:
		return 2
	case KindDraw4, KindReverseDraw4, KindWildDraw4:
		return 4
	case KindDraw6:
		return 6
	case KindReverseDraw8:
		return 8
	case KindDraw10:
		return 10
	}
	return 0
}

// Points devuelve el valor en puntos de la carta (desempate por tiempo):
// numero = su valor (0-10); accion con color = 20; comodin = 50.
func (c Card) Points() int {
	switch c.Kind {
	case KindNumber:
		return c.Number
	case KindSkip, KindReverse, KindDraw2, KindDraw4, KindSkipAll, KindDiscardAll:
		return 20
	case KindWild, KindWildDraw4, KindReverseDraw4, KindReverseDraw8, KindDraw6, KindDraw10, KindColorRoulette:
		return 50
	}
	return 0
}

// Label devuelve el texto corto ASCII de la cara de la carta (v9: nombres
// de las cartas especiales como en el reglamento: Salta, Reversa, Toma N,
// Salta a todos, Tira un color, Ruleta de color).
func (c Card) Label() string {
	switch c.Kind {
	case KindNumber:
		return strconv.Itoa(c.Number)
	case KindSkip:
		return "SALTA"
	case KindReverse:
		return "REVERSA"
	case KindDraw2:
		return "+2"
	case KindDraw4:
		return "+4"
	case KindSkipAll:
		return "A TODOS"
	case KindDiscardAll:
		return "TIRA COLOR"
	case KindReverseDraw4:
		return "R+4"
	case KindReverseDraw8:
		return "R+8"
	case KindDraw6:
		return "+6"
	case KindDraw10:
		return "+10"
	case KindColorRoulette:
		return "RULETA"
	case KindWild:
		return "COMODIN"
	case KindWildDraw4:
		return "+4"
	}
	return "?"
}

// Short devuelve el nombre corto ASCII de la cinta de la cara: vacio en
// los numeros; en las especiales su nombre del reglamento ("SALTA",
// "TOMA 2", "REVERSA +4", "COMODIN +4"...), para saber que carta es.
func (c Card) Short() string {
	switch c.Kind {
	case KindNumber:
		return ""
	case KindDraw2, KindDraw4, KindDraw6, KindDraw10:
		return "TOMA " + strconv.Itoa(c.DrawValue())
	case KindWildDraw4:
		return "COMODIN +4"
	case KindReverseDraw4:
		return "REVERSA +4"
	case KindReverseDraw8:
		return "REVERSA +8"
	}
	return c.Label()
}

// kindName es el nombre legible del tipo de carta (sin "Comodin").
func kindName(c Card) string {
	switch c.Kind {
	case KindNumber:
		return strconv.Itoa(c.Number)
	case KindSkip:
		return "Salta"
	case KindReverse:
		return "Reversa"
	case KindDraw2:
		return "Toma 2"
	case KindDraw4, KindWildDraw4:
		return "Toma 4"
	case KindSkipAll:
		return "Salta a todos"
	case KindDiscardAll:
		return "Tira un color"
	case KindReverseDraw4:
		return "Reversa toma 4"
	case KindReverseDraw8:
		return "Reversa toma 8"
	case KindDraw6:
		return "Toma 6"
	case KindDraw10:
		return "Toma 10"
	case KindColorRoulette:
		return "Ruleta de color"
	case KindWild:
		return "Comodin"
	}
	return "Desconocida"
}

// Name devuelve el nombre accesible ASCII de la carta: "Rojo 7",
// "Toma 2 azul", "Comodin toma 10".
func (c Card) Name() string {
	switch {
	case c.Kind == KindWild:
		return "Comodin"
	case c.IsWild():
		return "Comodin " + strings.ToLower(kindName(c))
	case c.Kind == KindNumber, kindName(c) == "Desconocida":
		return ColorName(c.Color) + " " + kindName(c)
	}
	return kindName(c) + " " + strings.ToLower(ColorName(c.Color))
}

// ColorName devuelve el nombre en espanol ASCII del color.
func ColorName(c Color) string {
	switch c {
	case Red:
		return "Rojo"
	case Yellow:
		return "Amarillo"
	case Green:
		return "Verde"
	case Blue:
		return "Azul"
	}
	return "Sin color"
}
