package engine

import (
	"encoding/json"
	"testing"
)

func TestHistoryExplainsPublicStackAfterReload(t *testing.T) {
	b := newCB()
	d6, d10 := b.wild(KindDraw6), b.wild(KindDraw10)
	g := mkGame([][]Card{
		{d6, b.num(Red, 1)},
		{d10, b.num(Blue, 2)},
		{b.num(Yellow, 7), b.num(Yellow, 8)},
	}, b.num(Red, 5), b.many(22, Green, 9))
	mustApply(t, g, 0, play(d6.ID))
	mustApply(t, g, 0, Action{Type: ActChooseColor, Color: Blue})
	mustApply(t, g, 1, play(d10.ID))
	mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Green})
	var restored Game
	if err := json.Unmarshal([]byte(toJSON(t, g)), &restored); err != nil {
		t.Fatal(err)
	}
	copy := restored.Clone()
	copy.DrawStack[0].Value = 999
	if restored.DrawStack[0].Value != 6 {
		t.Fatal("clone comparte la acumulación")
	}
	events := mustApply(t, &restored, 2, Action{Type: ActDraw})
	for _, fragment := range []string{"Caro se lleva +16", "Acumulación:", "Ana — " + d6.Name() + " (+6)", "Beto — " + d10.Name() + " (+10)"} {
		if !hasEvent(events, EvStackTaken, fragment) {
			t.Fatalf("faltó %q: %+v", fragment, events)
		}
	}
	if restored.PendingDraw != 0 || len(restored.DrawStack) != 0 {
		t.Fatal("la acumulación pasó al turno siguiente")
	}
}

func TestHistoryRouletteResultExcludesCardFaces(t *testing.T) {
	b := newCB()
	roulette := b.wild(KindColorRoulette)
	g := mkGame([][]Card{{roulette, b.num(Red, 1)}, {b.num(Green, 6), b.num(Yellow, 2)}},
		b.num(Red, 5), []Card{b.num(Blue, 4), b.num(Red, 9)})
	mustApply(t, g, 0, play(roulette.ID))
	events := mustApply(t, g, 1, Action{Type: ActChooseColor, Color: Blue})
	if !hasEvent(events, EvRoulette, "Azul salió en la carta 2") || hasEvent(events, EvRoulette, "Rojo 9") || hasEvent(events, EvRoulette, "Azul 4") {
		t.Fatalf("resultado no público: %+v", events)
	}
}
