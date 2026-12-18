package web

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"avalancha/internal/engine"
)

func renderTable(t *testing.T, g *engine.Game) string {
	t.Helper()
	tbl, err := buildTable("ABCDE", 1, g, 0, true, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := newEnv(t).srv.tmpl.ExecuteTemplate(&buf, "table", tbl); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// Al elegir color el modal tapa la mano: cada boton dice cuantas cartas de
// ese color tienes (sin contar comodines).
func TestColorModalShowsHandCounts(t *testing.T) {
	g := tipGame(engine.ModeNoMercy,
		engine.Card{ID: 1, Kind: engine.KindNumber, Color: engine.Red, Number: 3},
		engine.Card{ID: 2, Kind: engine.KindSkip, Color: engine.Red},
		engine.Card{ID: 3, Kind: engine.KindNumber, Color: engine.Blue, Number: 4},
		engine.Card{ID: 4, Kind: engine.KindWild},
	)
	g.Phase = engine.PhaseChooseColor
	html := renderTable(t, g)
	for _, want := range []string{"Tienes 2", "Tienes 1", "Tienes 0"} {
		if !strings.Contains(html, want) {
			t.Errorf("falta %q en el modal de color", want)
		}
	}
}

// El modal de intercambio muestra tu propia cuenta, ordena a los rivales de
// menos a mas cartas y no enfoca de entrada un boton (Enter cambiaria la
// mano sin querer).
func TestSwapModalSafe(t *testing.T) {
	g := tipGame(engine.ModeNoMercy,
		engine.Card{ID: 1, Kind: engine.KindNumber, Color: engine.Red, Number: 3},
		engine.Card{ID: 2, Kind: engine.KindNumber, Color: engine.Red, Number: 4},
	)
	g.Players[1].Hand = make([]engine.Card, 9) // Ana
	g.Players[2].Hand = make([]engine.Card, 3) // Beto
	g.Phase = engine.PhaseChooseSwap
	html := renderTable(t, g)
	k := strings.Index(html, `id="m-swap"`)
	if k < 0 {
		t.Fatal("falta el modal de intercambio")
	}
	if !strings.Contains(html[k:], "Tu mano: 2 cartas") {
		t.Error("falta la cuenta propia en el modal de intercambio")
	}
	modal := html[k:]
	i, j := strings.Index(modal, ">Beto"), strings.Index(modal, ">Ana")
	if i < 0 || j < 0 || i > j {
		t.Errorf("rivales sin ordenar por cartas (Beto %d, Ana %d)", i, j)
	}
	if regexp.MustCompile(`class="btn btn-swap"[^>]*autofocus`).MatchString(html) {
		t.Error("un boton de intercambio tiene autofocus")
	}
}
