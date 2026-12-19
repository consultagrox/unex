package web

import (
	"net/url"
	"strings"
	"testing"
)

func TestVictoryStageUsesWinningSeat(t *testing.T) {
	e, _ := newFakeEnv(t)
	host, rival := e.newClient(), e.newClient()
	code := host.createRoomWith(url.Values{"name": {"Ana"}, "mode": {"no_mercy"}})
	rival.join("Beto", code)
	path := "/r/" + code
	expectBoard(t, host.post(path+"/start", nil))
	_, game, _ := e.state(code)
	if strings.Contains(host.get(path).body, "data-victory-stage") {
		t.Fatal("no debe haber coronacion antes del final")
	}
	expectBoard(t, rival.post(path+"/resign", rematchForm(game.ID)))
	for _, tt := range []struct {
		name, html  string
		wantRematch bool
	}{
		{"anfitrion", host.get(path).body, true},
		{"rival", rival.get(path).body, false},
		{"espectador", e.newClient().get(path).body, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, marker := range []string{"data-victory-stage", `data-victory-seat="0"`, `class="victory-name">Ana</span>`, `aria-describedby="end-summary"`, "Volver al inicio"} {
				if !strings.Contains(tt.html, marker) {
					t.Errorf("falta %s", marker)
				}
			}
			if got := strings.Contains(tt.html, "/rematch"); got != tt.wantRematch {
				t.Errorf("revancha: %v, esperado %v", got, tt.wantRematch)
			}
		})
	}
}
