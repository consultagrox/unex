package web

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

func TestSocialRoom(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.newClient(), e.newClient(), e.newClient()
	code := a.createRoom("Ana")
	b.join("Beto", code)
	c.join("Caro", code)
	p := "/r/" + code
	expectBoard(t, a.post(p+"/start", nil))
	e.mutate(code, func(g *engine.Game) {
		g.Players[0].Hand = g.Players[0].Hand[:2]
		g.Players[0].Hand[0] = engine.Card{ID: 777, Kind: engine.KindNumber, Color: g.CurrentColor, Number: 3}
	})
	r := a.post(p+"/play", url.Values{"card": {"777"}})
	expectBoard(t, r)
	if !strings.Contains(r.body, "¡Te queda una!") || !strings.Contains(b.get(p).body, "¡UNO! +2") {
		t.Fatal("faltan avisos")
	}
	_, game, g := e.state(code)
	race := strconv.FormatInt(g.Race.Until, 10)
	expectBoard(t, b.post(p+"/accuse", url.Values{"race": {race}, "target": {"0"}}))
	_, _, g = e.state(code)
	if len(g.Players[0].Hand) != 3 {
		t.Fatal("faltan las dos cartas")
	}
	id := strconv.FormatInt(game.ID, 10)
	form := url.Values{"game": {id}, "target": {"1"}}
	expectBoard(t, a.post(p+"/vote", form))
	expectBoard(t, c.post(p+"/vote", form))
	if b.post(p+"/chat", url.Values{"text": {"hola"}}).status != 403 {
		t.Fatal("expulsado puede enviar mensajes")
	}
	expectBoard(t, c.post(p+"/resign", form))
	_, _, g = e.state(code)
	if g.Winner != 0 {
		t.Fatal("ganador")
	}
}

func TestVoiceRoom(t *testing.T) {
	var h voiceHub
	a, b := store.Player{ID: 1, Name: "Ana"}, store.Player{ID: 2, Name: "Beto"}
	now := time.Now()
	x := voiceRequest{Join: true, ID: strings.Repeat("a", 32), Key: strings.Repeat("k", 88)}
	y := x
	y.ID = strings.Repeat("b", 32)
	h.exchange(1, a, x, now)
	if out, _ := h.exchange(2, b, y, now); len(out.Members) != 0 {
		t.Fatal("sala ajena")
	}
	h.exchange(1, b, y, now)
	x.Join = false
	y.Join = false
	x.Packets = []voicePacket{{To: y.ID, Kind: "audio", Data: "frame", From: "spoof"}}
	h.exchange(1, a, x, now)
	out, _ := h.exchange(1, b, y, now)
	if len(out.Packets) != 1 || out.Packets[0].From != x.ID {
		t.Fatal("entrega")
	}
	x.Muted = true
	h.exchange(1, a, x, now)
	if out, _ = h.exchange(1, b, y, now); len(out.Packets) != 0 {
		t.Fatal("micrófono apagado")
	}
	if _, ok := h.exchange(1, a, x, now.Add(time.Minute)); ok {
		t.Fatal("sesión expirada")
	}
}
