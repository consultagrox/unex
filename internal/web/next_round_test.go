package web

import (
	"bufio"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"avalancha/internal/store"
)

func TestSpectatorJoinsNextDeal(t *testing.T) {
	e, _ := newFakeEnv(t)
	a, b, c, d := e.newClient(), e.newClient(), e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Ana"}, "players": {"2"}})
	b.join("Beto", code)
	path := "/r/" + code
	expectBoard(t, a.post(path+"/start", nil))
	original, game, _ := e.state(code)
	reserve := func(c *client, name string) resp {
		return c.post("/join", url.Values{"code": {code}, "next": {strconv.FormatInt(game.ID, 10)}, "name": {name}, "av": {"1"}, "icon": {"bull"}, "color": {"teal"}})
	}
	expectFlash(t, reserve(c, "beto"), msgNameTaken)
	for range 2 {
		if res := reserve(c, "Caro"); res.header.Get("HX-Redirect") != path {
			t.Fatalf("reserva: %s", res.body)
		}
	}
	expectFlash(t, reserve(d, "CARO"), msgNameTaken)
	if r := c.post(path+"/cancel-seat", rematchForm(game.ID)); r.header.Get("HX-Redirect") != path {
		t.Fatal("no canceló")
	}
	if strings.Contains(c.get(path).body, "Cancelar reserva") {
		t.Fatal("reserva aún activa")
	}
	reserve(c, "Caro")
	_, same, state := e.state(code)
	if same.Version != game.Version || len(state.Players) != 2 {
		t.Fatal("la reserva alteró la partida")
	}
	stream, err := c.c.Get(e.ts.URL + path + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	reader := bufio.NewReader(stream.Body)
	ev, lines := readEvent(t, reader)
	html := strings.Join(lines, "")
	if ev != "board" || !strings.Contains(html, "Cancelar reserva") || strings.Contains(html, "data-card=") {
		t.Fatal("vista privada del espectador incorrecta")
	}
	expectBoard(t, b.post(path+"/resign", rematchForm(game.ID)))
	if c.post(path+"/rematch", rematchForm(game.ID)).status != http.StatusForbidden {
		t.Fatal("el espectador votó")
	}
	// El resultado sigue admitiendo nuevas reservas hasta el voto decisivo.
	if reserve(d, "Dani").header.Get("HX-Redirect") != path {
		t.Fatal("no se pudo reservar después del final")
	}
	expectBoard(t, b.post(path+"/rematch", rematchForm(game.ID)))
	if !strings.Contains(a.get(path).body, "1 de 2 votos necesarios") {
		t.Fatal("faltó el recuento")
	}
	expectBoard(t, a.post(path+"/rematch", rematchForm(game.ID)))
	room, next, g := e.state(code)
	if room.ID != original.ID || room.Config.MaxPlayers != 4 || game.ID == next.ID || len(g.Players) != 4 || g.Players[2].Name != "Caro" || g.Players[3].Name != "Dani" {
		t.Fatal("reparto con reservas incorrecto")
	}
	for {
		ev, lines = readEvent(t, reader)
		html = strings.Join(lines, "")
		if ev == "board" && strings.Contains(html, `id="me-seat"`) {
			break
		}
	}
	if strings.Count(html, "data-card=") != 7 || !strings.Contains(html, `#bull"`) {
		t.Fatal("la nueva jugadora no recibió su mano y avatar")
	}
	expectNoForeignIDs(t, e, code, 2, html)
	if !strings.Contains(c.get(path).body, `id="chat-form"`) {
		t.Fatal("faltan controles al volver")
	}
	expectFlash(t, reserve(e.newClient(), "Tarde"), msgConflict)
}

func TestRematchMajorityWithoutHost(t *testing.T) {
	e, _ := newFakeEnv(t)
	host, b, c := e.newClient(), e.newClient(), e.newClient()
	code := host.createRoom("Ana")
	b.join("Beto", code)
	c.join("Caro", code)
	path := "/r/" + code
	expectBoard(t, host.post(path+"/start", nil))
	_, game, _ := e.state(code)
	form := rematchForm(game.ID)
	expectBoard(t, host.post(path+"/resign", form))
	expectBoard(t, c.post(path+"/resign", form))
	for range 2 {
		r := b.post(path+"/rematch", form)
		expectBoard(t, r)
		if !strings.Contains(r.body, "Retirar mi voto") || !strings.Contains(r.body, "1 de 2 votos necesarios") {
			t.Fatal("voto repetido o no registrado")
		}
	}
	withdraw := rematchForm(game.ID)
	withdraw.Set("withdraw", "1")
	expectBoard(t, b.post(path+"/rematch", withdraw))
	if !strings.Contains(c.get(path).body, "0 de 2 votos necesarios") {
		t.Fatal("no se retiró el voto")
	}
	expectBoard(t, c.post(path+"/rematch", form))
	expectBoard(t, b.post(path+"/rematch", form))
	_, next, _ := e.state(code)
	if next.ID == game.ID || next.Status != store.GamePlaying {
		t.Fatal("no se inició con mayoría sin el anfitrión")
	}
}

func TestReservationLimit(t *testing.T) {
	e, _ := newFakeEnv(t)
	host, b := e.newClient(), e.newClient()
	code := host.createRoom("Ana")
	b.join("Beto", code)
	expectBoard(t, host.post("/r/"+code+"/start", nil))
	room, game, _ := e.state(code)
	ctx := context.Background()
	for i := 2; i < store.MaxRoomPlayers; i++ {
		r := e.newClient().post("/join", url.Values{"code": {code}, "next": {strconv.FormatInt(game.ID, 10)}, "name": {"P" + strconv.Itoa(i)}})
		if r.header.Get("HX-Redirect") == "" {
			t.Fatal("reserva rechazada")
		}
	}
	last := e.newClient()
	expectFlash(t, last.post("/join", url.Values{"code": {code}, "next": {strconv.FormatInt(game.ID, 10)}, "name": {"Extra"}}), msgRoomFull)
	if strings.Contains(last.get("/r/"+code).body, "Jugar la siguiente") {
		t.Fatal("ofrece una plaza inexistente")
	}
	players, err := e.st.ListPlayers(ctx, room.ID)
	if err != nil || len(players) != 2 {
		t.Fatal("las reservas se sentaron antes de tiempo")
	}
}
