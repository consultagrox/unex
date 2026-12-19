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

func TestEarlyUNORevision(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Ana")
	b.join("Beto", code)
	p := "/r/" + code
	expectBoard(t, a.post(p+"/start", nil))
	if !strings.Contains(b.get(p).body, "btn-uno-early") {
		t.Fatal("falta el boton de UNO antes del aviso")
	}
	_, game, g := e.state(code)
	beforeA, beforeB, actor := len(g.Players[0].Hand), len(g.Players[1].Hand), g.Actor()
	form := url.Values{"game": {strconv.FormatInt(game.ID, 10)}, "version": {strconv.FormatInt(game.Version, 10)}}
	expectBoard(t, b.post(p+"/uno-early", form))
	b.post(p+"/uno-early", form)
	_, _, g = e.state(code)
	if len(g.Players[0].Hand) != beforeA || len(g.Players[1].Hand) != beforeB+2 || g.Actor() != actor {
		t.Fatal("la penalizacion debe aplicarse exactamente una vez a quien canta")
	}
	e.mutate(code, func(g *engine.Game) {
		g.DrawPile = append(g.DrawPile, g.Players[0].Hand[2:]...)
		g.Players[0].Hand = g.Players[0].Hand[:2]
		g.Players[0].Hand[0] = engine.Card{ID: 777, Kind: engine.KindNumber, Color: g.CurrentColor, Number: 3}
	})
	_, game, _ = e.state(code)
	form.Set("version", strconv.FormatInt(game.Version, 10))
	expectBoard(t, a.post(p+"/play", url.Values{"card": {"777"}}))
	b.post(p+"/uno-early", form)
	_, game, g = e.state(code)
	if len(g.Players[1].Hand) != beforeB+2 || g.Race.Until == 0 {
		t.Fatal("un clic temprano atrasado no debe penalizar ni consumir el aviso")
	}
	form.Set("version", strconv.FormatInt(game.Version, 10))
	b.post(p+"/uno-early", form)
	_, _, g = e.state(code)
	if len(g.Players[1].Hand) != beforeB+2 || g.Race.Until == 0 {
		t.Fatal("la accion temprana tampoco es valida durante el aviso")
	}
	expectBoard(t, b.post(p+"/accuse", url.Values{"target": {"0"}, "race": {strconv.FormatInt(g.Race.Until, 10)}}))
	_, _, g = e.state(code)
	if len(g.Players[0].Hand) != 3 || len(g.Players[1].Hand) != beforeB+2 {
		t.Fatal("durante el aviso debe robar el rival acusado")
	}
}

func TestVoteRequiresStrictHumanMajority(t *testing.T) {
	e := newEnv(t)
	a, b, c, d := e.newClient(), e.newClient(), e.newClient(), e.newClient()
	code := a.createRoom("Ana")
	b.join("Beto", code)
	c.join("Caro", code)
	d.join("Dani", code)
	p := "/r/" + code
	expectBoard(t, a.post(p+"/bots", nil))
	expectBoard(t, a.post(p+"/start", nil))
	_, game, g := e.state(code)
	if len(g.Players) != 5 || !g.Players[4].IsBot || g.VotesNeeded() != 3 {
		t.Fatal("los cuatro humanos necesitan tres votos; el bot no cuenta")
	}
	form := url.Values{"game": {strconv.FormatInt(game.ID, 10)}, "target": {"3"}}
	expectBoard(t, a.post(p+"/vote", form))
	expectBoard(t, b.post(p+"/vote", form))
	_, _, g = e.state(code)
	if g.Players[3].Eliminated || g.Players[3].VoteCount() != 2 {
		t.Fatal("una mitad no constituye mayoría")
	}
	expectBoard(t, c.post(p+"/vote", form))
	_, _, g = e.state(code)
	if !g.Players[3].Eliminated || g.Players[3].Exit != engine.Expelled {
		t.Fatal("una mayoría debe expulsar al jugador")
	}
	if !strings.Contains(d.get(p).body, "data-expelled") {
		t.Fatal("el expulsado debe quedar como espectador")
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
