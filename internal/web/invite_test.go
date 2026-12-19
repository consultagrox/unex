package web

import (
	"net/url"
	"strings"
	"testing"
)

// Invitacion: /?code=X muestra la sala (anfitrion, modo, quienes estan) y
// el selector de avatar; al unirse con av=1 se guarda el avatar elegido.
func TestInvitacionConAvatar(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice")

	page := b.get("/?code=" + code).body
	for _, want := range []string{
		"Te invitaron a jugar", "Sala de <strong>Alice</strong>", `class="inv-code">` + code,
		"1/6 jugadores", `name="av" value="1"`, `name="icon" value="fox"`, `name="color" value="teal"`,
		`type="hidden" name="code" value="` + code + `"`, "Entrar a la sala",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("invitacion sin %q", want)
		}
	}
	if strings.Contains(page, "inv-watch") {
		t.Fatal("sala con lugar no deberia avisar que se entra a mirar")
	}

	r := b.post("/join", url.Values{"name": {"Bob"}, "code": {code}, "av": {"1"}, "icon": {"fox"}, "color": {"teal"}})
	if r.header.Get("HX-Redirect") != "/r/"+code {
		t.Fatalf("unirse: %d %q", r.status, r.body)
	}
	room := b.get("/r/" + code).body
	if !strings.Contains(room, "avc-teal") || !strings.Contains(room, "\U0001F98A") {
		t.Fatal("el avatar elegido al unirse no se aplico")
	}
	// Recordado para la proxima invitacion.
	c := a.createRoom("Alice2")
	if p := b.get("/?code=" + c).body; !strings.Contains(p, `value="fox" data-emoji="`+"\U0001F98A"+`" checked`) {
		t.Fatal("el avatar elegido no queda recordado")
	}

	// Avatar invalido: error, no se une.
	d := e.newClient()
	r = d.post("/join", url.Values{"name": {"Dan"}, "code": {code}, "av": {"1"}, "icon": {"nope"}})
	expectFlash(t, r, "Avatar invalido")

	// Sala en juego: se avisa que se entra a mirar.
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	if p := d.get("/?code=" + code).body; !strings.Contains(p, "inv-watch") || !strings.Contains(p, "Entrar a mirar") {
		t.Fatal("sala en juego sin aviso de mirar")
	}
}
