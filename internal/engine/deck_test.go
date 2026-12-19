package engine

import (
	"math/rand/v2"
	"testing"
)

func TestDeckComposicion(t *testing.T) {
	d := NewDeck(ModeNoMercy)
	if len(d) != 176 || DeckSize != 176 {
		t.Fatalf("mazo con %d cartas, se esperaban 176", len(d))
	}
	seen := map[int]bool{}
	for i, c := range d {
		if c.ID < 1 || c.ID > 176 || seen[c.ID] {
			t.Fatalf("ID invalido o repetido en posicion %d: %d", i, c.ID)
		}
		seen[c.ID] = true
	}
	type key struct {
		k Kind
		c Color
	}
	counts := map[key]int{}
	nums := map[Color]map[int]int{}
	for _, c := range d {
		counts[key{c.Kind, c.Color}]++
		if c.Kind == KindNumber {
			if nums[c.Color] == nil {
				nums[c.Color] = map[int]int{}
			}
			nums[c.Color][c.Number]++
		}
		if c.IsWild() != (c.Color == ColorNone) {
			t.Fatalf("carta %+v: IsWild no coincide con ausencia de color", c)
		}
	}
	for _, col := range Colors {
		for n := 0; n <= 10; n++ {
			if nums[col][n] != 2 {
				t.Errorf("%s %d: %d copias, se esperaban 2", col, n, nums[col][n])
			}
		}
		want := map[Kind]int{KindNumber: 22, KindSkip: 3, KindReverse: 3, KindDraw2: 2, KindDraw4: 2, KindSkipAll: 2, KindDiscardAll: 3}
		for k, w := range want {
			if got := counts[key{k, col}]; got != w {
				t.Errorf("%s %s: %d, se esperaban %d", col, k, got, w)
			}
		}
	}
	if len(nums[Red]) != 11 {
		t.Errorf("numeros distintos por color: %d, se esperaban 11 (0-10)", len(nums[Red]))
	}
	wilds := map[Kind]int{KindReverseDraw4: 8, KindDraw6: 4, KindReverseDraw8: 4, KindDraw10: 4, KindColorRoulette: 8}
	for k, w := range wilds {
		if got := counts[key{k, ColorNone}]; got != w {
			t.Errorf("comodin %s: %d, se esperaban %d", k, got, w)
		}
	}
}

func TestCartaValoresYNombres(t *testing.T) {
	cases := []struct {
		c     Card
		draw  int
		label string
		name  string
	}{
		{Card{Kind: KindNumber, Color: Red, Number: 7}, 0, "7", "Rojo 7"},
		{Card{Kind: KindNumber, Color: Blue, Number: 0}, 0, "0", "Azul 0"},
		{Card{Kind: KindSkip, Color: Green}, 0, "SALTA", "Salta verde"},
		{Card{Kind: KindDraw2, Color: Yellow}, 2, "+2", "Toma 2 amarillo"},
		{Card{Kind: KindDraw4, Color: Red}, 4, "+4", "Toma 4 rojo"},
		{Card{Kind: KindReverseDraw4}, 4, "R+4", "Comodin reversa toma 4"},
		{Card{Kind: KindDraw6}, 6, "+6", "Comodin toma 6"},
		{Card{Kind: KindReverseDraw8}, 8, "R+8", "Comodin reversa toma 8"},
		{Card{Kind: KindNumber, Color: Red, Number: 10}, 0, "10", "Rojo 10"},
		{Card{Kind: KindDraw10}, 10, "+10", "Comodin toma 10"},
		{Card{Kind: KindColorRoulette}, 0, "RULETA", "Comodin ruleta de color"},
	}
	for _, tc := range cases {
		if tc.c.DrawValue() != tc.draw || tc.c.Label() != tc.label || tc.c.Name() != tc.name {
			t.Errorf("%+v: draw=%d label=%q name=%q", tc.c, tc.c.DrawValue(), tc.c.Label(), tc.c.Name())
		}
	}
	if ColorName(Yellow) != "Amarillo" || ColorName(Green) != "Verde" {
		t.Error("ColorName incorrecto")
	}
}

func TestNewGame(t *testing.T) {
	for n := MinPlayers; n <= MaxPlayers; n++ {
		for seed := uint64(0); seed < 40; seed++ {
			inits := make([]PlayerInit, n)
			for i := range inits {
				inits[i] = PlayerInit{Name: testNames[i], IsBot: i > 0}
			}
			g, evs, err := NewGame(inits, Options{}, rand.New(rand.NewPCG(seed, 7)))
			if err != nil {
				t.Fatalf("NewGame(%d): %v", n, err)
			}
			if len(evs) == 0 || evs[0].Type != EvStart {
				t.Fatal("falta evento de inicio")
			}
			for i, p := range g.Players {
				if len(p.Hand) != HandSize || p.Seat != i || p.Name != testNames[i] || p.IsBot != (i > 0) {
					t.Fatalf("jugador %d mal inicializado: %+v", i, p)
				}
			}
			top := g.Top()
			if top.Kind != KindNumber || len(g.Discard) != 1 {
				t.Fatalf("carta inicial no es numero: %+v", top)
			}
			if g.CurrentColor != top.Color {
				t.Fatalf("color activo %s, tope %s", g.CurrentColor, top.Color)
			}
			if g.Turn != 0 || g.Direction != 1 || g.Phase != PhasePlay || g.Winner != NoSeat || g.RouletteSeat != NoSeat {
				t.Fatalf("estado inicial incorrecto: turn=%d dir=%d phase=%s", g.Turn, g.Direction, g.Phase)
			}
			if totalCards(g) != 176 || g.Mode != ModeNoMercy || g.GameMode() != ModeNoMercy || g.Clock.Enabled || g.OutOfTurnPenalty {
				t.Fatalf("total de cartas %d", totalCards(g))
			}
			checkUniqueIDs(t, g)
		}
	}
	for _, n := range []int{0, 1, MaxPlayers + 1} {
		if _, _, err := NewGame(make([]PlayerInit, n), Options{}, newRNG()); err != ErrPlayerCount {
			t.Errorf("NewGame con %d jugadores: %v, se esperaba ErrPlayerCount", n, err)
		}
	}
}

func checkUniqueIDs(t *testing.T, g *Game) {
	t.Helper()
	seen := map[int]bool{}
	check := func(cs []Card) {
		for _, c := range cs {
			if seen[c.ID] {
				t.Fatalf("ID repetido: %d", c.ID)
			}
			seen[c.ID] = true
		}
	}
	check(g.DrawPile)
	check(g.Discard)
	for _, p := range g.Players {
		check(p.Hand)
	}
}

func TestCardShort(t *testing.T) {
	cases := map[Card]string{
		{Kind: KindNumber, Color: Red, Number: 7}: "",
		{Kind: KindSkip, Color: Red}:              "SALTA",
		{Kind: KindDraw2, Color: Red}:             "TOMA 2",
		{Kind: KindDraw10}:                        "TOMA 10",
		{Kind: KindReverseDraw4}:                  "REVERSA +4",
		{Kind: KindReverseDraw8}:                  "REVERSA +8",
		{Kind: KindWildDraw4}:                     "COMODIN +4",
		{Kind: KindColorRoulette}:                 "RULETA",
	}
	for c, want := range cases {
		if got := c.Short(); got != want {
			t.Errorf("%s: Short() = %q, quiero %q", c.Kind, got, want)
		}
	}
}
