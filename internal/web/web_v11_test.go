package web

import (
	"net/url"
	"strings"
	"testing"
)

// ---------- v11: cartas de Extremo y disenos de mesa ----------

func TestTableThemes(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Ana")
	b.join("Beto", code)

	// Sala de espera: solo el anfitrion ve el selector; arranca en pano.
	if html := a.get("/r/" + code).body; !strings.Contains(html, `class="theme-sw th-pano" hx-post="/r/`+code+`/theme"`) ||
		!strings.Contains(html, `aria-pressed="true" title="Mesa Pano"`) {
		t.Fatal("el anfitrion no ve el selector de mesa con Pano marcado")
	}
	if html := b.get("/r/" + code).body; strings.Contains(html, "theme-pick") {
		t.Fatal("un invitado no debe ver el selector de mesa")
	}
	expectFlash(t, b.post("/r/"+code+"/theme", url.Values{"theme": {"aurora"}}), "Solo el anfitrion")
	expectFlash(t, a.post("/r/"+code+"/theme", url.Values{"theme": {"lava"}}), "no existe")

	r := a.post("/r/"+code+"/theme", url.Values{"theme": {"nebulosa"}})
	expectBoard(t, r)
	if !strings.Contains(r.body, `aria-pressed="true" title="Mesa Nebulosa"`) {
		t.Fatal("el selector no marca Nebulosa")
	}
	if e.room(code).Theme != "nebulosa" {
		t.Fatalf("tema guardado %q", e.room(code).Theme)
	}

	// En partida: la mesa lleva la clase del tema y se puede cambiar.
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	if html := b.get("/r/" + code).body; !strings.Contains(html, `class="table theme-nebulosa mode-no_mercy deck-dark"`) {
		t.Fatal("la mesa del invitado no usa el tema nebulosa con cartas oscuras")
	}
	expectBoard(t, a.post("/r/"+code+"/theme", url.Values{"theme": {"eclipse"}}))
	html := b.get("/r/" + code).body
	if !strings.Contains(html, "theme-eclipse") || strings.Contains(html, "theme-pick") {
		t.Fatal("el invitado debe ver eclipse sin selector")
	}
}

func TestClassicCardsNotDark(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Ana"}, "mode": {"classic"}, "quick": {"bots"}})
	html := a.get("/r/" + code).body
	if !strings.Contains(html, `class="table theme-pano mode-classic"`) || strings.Contains(html, `class="table theme-pano mode-classic deck-dark"`) {
		t.Fatal("en Clasico la mesa no lleva cartas oscuras")
	}
	if home := a.get("/").body; !strings.Contains(home, `class="mh-art deck-dark"`) {
		t.Fatal("la tarjeta de Extremo del inicio debe mostrar cartas oscuras")
	}
}

// Las especiales con emblema muestran su nombre corto en una cinta
// (cf-lbl) para saber que carta es; los numeros y los robos +N no.
func TestEmblemCardsShowName(t *testing.T) {
	e := newEnv(t)
	home := e.newClient().get("/").body
	for _, name := range []string{"SALTA", "REVERSA", "A TODOS", "TIRA COLOR", "RULETA", "COMODIN"} {
		want := `<span class="cf-lbl" aria-hidden="true">` + name + `</span>`
		if !strings.Contains(home, want) {
			t.Fatalf("falta la cinta del nombre %q", name)
		}
	}
	if n := strings.Count(home, `class="cf-mid cf-num"`); n == 0 {
		t.Fatal("la ayuda deberia tener cartas de numero")
	}
	for _, bad := range []string{`cf-lbl" aria-hidden="true">+`, `cf-lbl" aria-hidden="true">0<`, `cf-lbl" aria-hidden="true">R+`} {
		if strings.Contains(home, bad) {
			t.Fatalf("cinta de nombre donde no va: %q", bad)
		}
	}
}
