package web

import (
	"bytes"
	"strings"
	"testing"

	"avalancha/internal/engine"
)

// tipGame arma una partida minima de 3 jugadores en turno del asiento 0 con
// el tope Verde 9.
func tipGame(mode engine.Mode, hand ...engine.Card) *engine.Game {
	return &engine.Game{
		Mode: mode,
		Players: []engine.Player{
			{Seat: 0, Name: "Yo", Hand: hand},
			{Seat: 1, Name: "Ana", Hand: []engine.Card{{ID: 90, Kind: engine.KindNumber, Color: engine.Red, Number: 1}}},
			{Seat: 2, Name: "Beto", Hand: []engine.Card{{ID: 91, Kind: engine.KindNumber, Color: engine.Red, Number: 2}}},
		},
		Discard:      []engine.Card{{ID: 99, Kind: engine.KindNumber, Color: engine.Green, Number: 9}},
		CurrentColor: engine.Green,
		Direction:    1,
		Phase:        engine.PhasePlay,
		RouletteSeat: engine.NoSeat,
		Winner:       engine.NoSeat,
		House:        &engine.HouseRules{},
	}
}

func TestCardTipDrawStackRuleByMode(t *testing.T) {
	d4 := engine.Card{ID: 1, Kind: engine.KindDraw4, Color: engine.Red}
	if got := cardTip(tipGame(engine.ModeNoMercy, d4), d4, nil); !strings.Contains(got, "roba 4") || !strings.Contains(got, "+4 o mas") {
		t.Fatalf("no_mercy +4: %q", got)
	}
	w4 := engine.Card{ID: 2, Kind: engine.KindWildDraw4}
	if got := cardTip(tipGame(engine.ModeClassic, w4), w4, nil); !strings.Contains(got, "otra carta de robo") || !strings.Contains(got, "eliges el color") {
		t.Fatalf("classic comodin +4: %q", got)
	}
}

func TestCardTipDiscardAllCountsSameColor(t *testing.T) {
	da := engine.Card{ID: 1, Kind: engine.KindDiscardAll, Color: engine.Red}
	hand := []engine.Card{da,
		{ID: 2, Kind: engine.KindNumber, Color: engine.Red, Number: 3},
		{ID: 3, Kind: engine.KindSkip, Color: engine.Red},
		{ID: 4, Kind: engine.KindNumber, Color: engine.Blue, Number: 3},
		{ID: 5, Kind: engine.KindDraw6},
	}
	if got := cardTip(tipGame(engine.ModeNoMercy, hand...), da, hand); !strings.Contains(got, "otras 2 cartas de color rojo") {
		t.Fatalf("descartar todo: %q", got)
	}
}

func TestCardTipNumbersOnlyWithHouseRule(t *testing.T) {
	seven := engine.Card{ID: 1, Kind: engine.KindNumber, Color: engine.Red, Number: 7}
	g := tipGame(engine.ModeNoMercy, seven)
	if got := cardTip(g, seven, nil); got != "" {
		t.Fatalf("7 sin regla deberia no tener ayuda: %q", got)
	}
	g.House.Rule7Swap = true
	if got := cardTip(g, seven, nil); !strings.Contains(got, "intercambias") {
		t.Fatalf("7 con regla: %q", got)
	}
}

func TestCardHintExplainsWhyNot(t *testing.T) {
	red3 := engine.Card{ID: 1, Kind: engine.KindNumber, Color: engine.Red, Number: 3}
	g := tipGame(engine.ModeNoMercy, red3)
	if got := cardHint(g, 0, red3, false); got != "No combina con el tope: necesitas Verde o un 9." {
		t.Fatalf("hint sin combinar: %q", got)
	}
	g.PendingDraw, g.StackMin = 6, 6
	if got := cardHint(g, 0, red3, false); !strings.Contains(got, "+6 acumulado") || !strings.Contains(got, "+6 o mas") {
		t.Fatalf("hint con acumulado: %q", got)
	}
	g.PendingDraw, g.StackMin = 0, 0
	g.Turn = 1
	g.OutOfTurnPenalty = true
	if got := cardHint(g, 0, red3, false); !strings.Contains(got, "No es tu turno") || !strings.Contains(got, "robas 2") {
		t.Fatalf("hint fuera de turno: %q", got)
	}
}

// Una especial como ultima carta no se puede jugar: la ayuda lo explica.
func TestHintLastSpecial(t *testing.T) {
	skip := engine.Card{ID: 1, Kind: engine.KindSkip, Color: engine.Green}
	g := tipGame(engine.ModeNoMercy, skip)
	if got := cardHint(g, 0, skip, false); got != "No se puede ganar con una carta especial: la ultima tiene que ser un numero." {
		t.Fatalf("hint de la carta: %q", got)
	}
	if got := turnHint(g, 0, g.PlayableIDs(0), false); got != "Tu ultima carta es especial y no se puede ganar con ella: roba." {
		t.Fatalf("hint del turno: %q", got)
	}
	g.DrewThisTurn = true
	if got := turnHint(g, 0, g.PlayableIDs(0), false); got != "Ya robaste y nada combina: pasa el turno." {
		t.Fatalf("hint tras robar: %q", got)
	}
}

func TestTurnHint(t *testing.T) {
	green5 := engine.Card{ID: 1, Kind: engine.KindNumber, Color: engine.Green, Number: 5}
	red3 := engine.Card{ID: 2, Kind: engine.KindNumber, Color: engine.Red, Number: 3}
	g := tipGame(engine.ModeNoMercy, green5, red3)
	if got := turnHint(g, 0, g.PlayableIDs(0), true); got != "Te quedan 2: canta ULTIMA antes de jugar. Juega Verde o un 9, o roba." {
		t.Fatalf("turno normal: %q", got)
	}
	g.PendingDraw, g.StackMin = 4, 4
	if got := turnHint(g, 0, g.PlayableIDs(0), false); got != "Te tiran +4 y no puedes apilar: roba 4." {
		t.Fatalf("turno con acumulado: %q", got)
	}
}

// La mano propia lleva la ayuda y las cartas no jugables siguen siendo
// enfocables (aria-disabled, no disabled) para poder leerla.
func TestTableRendersCardTips(t *testing.T) {
	skip := engine.Card{ID: 1, Kind: engine.KindSkip, Color: engine.Red}
	green5 := engine.Card{ID: 2, Kind: engine.KindNumber, Color: engine.Green, Number: 5}
	g := tipGame(engine.ModeNoMercy, skip, green5)
	tbl, err := buildTable("ABCDE", 1, g, 0, true, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if tbl.TurnHint == "" {
		t.Fatal("falta la pista de turno")
	}
	var buf bytes.Buffer
	if err := newEnv(t).srv.tmpl.ExecuteTemplate(&buf, "table", tbl); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-tip="El siguiente jugador pierde su turno."`,
		`data-tip-hint="No combina con el tope: necesitas Verde o un 9."`,
		`aria-describedby="tip-1"`,
		`aria-disabled="true"`,
		`data-tip-ok`,
		`class="turn-hint"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("falta %s en la mesa", want)
		}
	}
	if strings.Contains(html, ` disabled>`) {
		t.Error("las cartas de la mano no deben usar el atributo disabled")
	}
}
