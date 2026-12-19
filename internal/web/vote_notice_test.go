package web

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestVoteEligibilityNoticeAndLiveTally(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	botRoom := a.createRoom("Ana")
	expectBoard(t, a.post("/r/"+botRoom+"/bots", nil))
	expectBoard(t, a.post("/r/"+botRoom+"/start", nil))
	html := a.get("/r/" + botRoom).body
	if !strings.Contains(html, "3 jugadores humanos activos") || strings.Contains(html, `popovertarget="kick-votes"`) {
		t.Fatal("en una sala contra bots se explica por qué no se puede votar")
	}
	a, b, c := e.newClient(), e.newClient(), e.newClient()
	code := a.createRoom("Ana")
	b.join("Beto", code)
	c.join("Caro", code)
	p := "/r/" + code
	expectBoard(t, a.post(p+"/start", nil))
	_, game, _ := e.state(code)
	form := url.Values{"game": {strconv.FormatInt(game.ID, 10)}, "target": {"2"}}
	expectBoard(t, a.post(p+"/vote", form))
	if !strings.Contains(b.get(p).body, "Votación sobre Caro: <strong>1/2 votos") || !strings.Contains(c.get(p).body, "Votación sobre ti: <strong>1/2 votos") {
		t.Fatal("el marcador debe aparecer en la mesa y para el jugador afectado")
	}
	expectBoard(t, a.post(p+"/vote", form))
	if strings.Contains(b.get(p).body, "Votación sobre Caro:") {
		t.Fatal("al retirar el único voto no debe quedar aviso")
	}
}
