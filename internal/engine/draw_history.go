package engine

import (
	"strconv"
	"strings"
)

// stackExplanation permanece legible aunque las jugadas previas ya no
// entren en el historial visible. No usa la identidad de cartas robadas.
func (g *Game) stackExplanation() string {
	if len(g.DrawStack) == 0 {
		return ""
	}
	var parts []string
	sum := 0
	for _, play := range g.DrawStack {
		sum += play.Value
		parts = append(parts, g.name(play.Seat)+" — "+play.Card+" (+"+strconv.Itoa(play.Value)+")")
	}
	if remaining := g.PendingDraw - sum; remaining > 0 {
		parts = append([]string{"+" + strconv.Itoa(remaining) + " de jugadas anteriores"}, parts...)
	}
	return " · Acumulación: " + strings.Join(parts, " + ")
}
