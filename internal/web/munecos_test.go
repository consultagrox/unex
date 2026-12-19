package web

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// Munecos (munecos.js): la sala carga el script y su CSS, el menu tiene el
// interruptor y la mesa expone solo datos publicos que el script lee.
func TestMunecosInRoom(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Ana"}, "mode": {"no_mercy"}, "quick": {"bots"}})
	html := a.get("/r/" + code).body
	for _, want := range []string{
		`/static/munecos.js?v=`, `/static/munecos.css?v=`,
		`data-munecos aria-pressed="true"`, "Mu&ntilde;ecos",
		`class="log-list"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("la sala no tiene %q", want)
		}
	}
	if !regexp.MustCompile(`<div id="me-seat" class="[^"]*" data-seat="0">`).MatchString(html) {
		t.Fatal("el asiento propio no expone data-seat")
	}
	// Los rivales llevan su asiento y la cantidad de cartas visible.
	if !regexp.MustCompile(`class="opp slot-0[^"]*" data-seat="\d+"`).MatchString(html) || !strings.Contains(html, `class="opp-count"`) {
		t.Fatal("los asientos rivales no exponen data-seat u opp-count")
	}
	for _, f := range []string{"/static/munecos.js", "/static/munecos.css"} {
		r := a.get(f)
		if r.status != 200 || len(r.body) < 500 {
			t.Fatalf("%s: codigo %d, %d bytes", f, r.status, len(r.body))
		}
	}
}

// El script y su CSS siguen la norma del proyecto: ASCII puro (las tildes de
// los globos van con escapes \uXXXX).
func TestMunecosASCII(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	for _, f := range []string{"/static/munecos.js", "/static/munecos.css"} {
		body := a.get(f).body
		for i, r := range body {
			if r > 0x7f {
				t.Fatalf("%s: caracter no ASCII %q en el byte %d", f, r, i)
			}
		}
	}
}
