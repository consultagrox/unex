package web

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"avalancha/internal/store"
)

// ---------- v8: inicio con tarjetas de modo y "Jugar contra bots" ----------

func TestHomeV8Layout(t *testing.T) {
	e := newEnv(t)
	html := e.newClient().get("/").body
	for _, want := range []string{
		"Elige tu modo", "<title>UNOX</title>", `src="/static/unox.svg"`,
		`class="mh mh-classic"`, `class="mh mh-no_mercy"`,
		`id="cfg-mode-classic"`, `id="cfg-mode-no_mercy" type="radio" name="mode" value="no_mercy" checked`,
		"Partidas rapidas y divertidas", "Robos extremos y eliminacion",
		`data-dlg-open="join-dlg"`, `id="join-dlg"`, `action="/join"`,
		`name="quick" value="bots"`, "Jugar contra bots",
		"Mas opciones de la sala",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("inicio sin %q", want)
		}
	}
	// Clasico va primero; el selector compacto de modo no se repite.
	if strings.Index(html, "mh-classic") > strings.Index(html, "mh-no_mercy") {
		t.Fatal("la tarjeta Clasico deberia ir primero")
	}
	if strings.Contains(html, `class="mode-pick"`) {
		t.Fatal("el inicio repite el selector compacto de modo")
	}
	// Cada tarjeta muestra 3 cartas de muestra.
	if n := strings.Count(html, `<span class="card c-`); n < 6 {
		t.Fatalf("cartas de muestra: %d", n)
	}
	// Sin codigo el dialogo de unirse no se abre solo; con codigo si.
	if strings.Contains(html, "data-autoopen") {
		t.Fatal("dialogo de unirse abierto sin codigo")
	}
	html = e.newClient().get("/?code=ABCDE").body
	if !strings.Contains(html, `data-autoopen`) || !strings.Contains(html, `value="ABCDE"`) {
		t.Fatal("con codigo el dialogo deberia abrirse con el codigo escrito")
	}
}

func TestQuickPlayBots(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Ana"}, "mode": {"classic"}, "quick": {"bots"}})
	room, _, g := e.state(code)
	if room.Status != store.RoomPlaying || len(g.Players) != 1+quickBots {
		t.Fatalf("jugar contra bots: sala %s jugadores %d", room.Status, len(g.Players))
	}
	if string(g.GameMode()) != "classic" {
		t.Fatalf("modo %s", g.GameMode())
	}
	for i, p := range g.Players {
		if p.IsBot != (i != 0) {
			t.Fatalf("asiento %d bot=%v", i, p.IsBot)
		}
	}
	if html := a.get("/r/" + code).body; !strings.Contains(html, "data-card=") {
		t.Fatal("la mesa no muestra la mano del anfitrion")
	}

	// Con capacidad 2 solo entra un bot.
	code = a.createRoomWith(url.Values{"name": {"Ana"}, "players": {"2"}, "quick": {"bots"}})
	room, _, g = e.state(code)
	if room.Status != store.RoomPlaying || len(g.Players) != 2 {
		t.Fatalf("capacidad 2: sala %s jugadores %d", room.Status, len(g.Players))
	}

	// Sin quick la sala queda en espera y sin bots.
	code = a.createRoom("Ana")
	ps, _ := e.st.ListPlayers(context.Background(), e.room(code).ID)
	if r := e.room(code); r.Status != store.RoomLobby || len(ps) != 1 {
		t.Fatalf("crear normal: %s %d", r.Status, len(ps))
	}
}
