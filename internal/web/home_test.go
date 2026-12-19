package web

import (
	"strings"
	"testing"
)

// Portada "dos puertas": un solo campo de nombre que ambos formularios
// incluyen con hx-include, el resumen de ajustes con la opcion por defecto,
// todos los ajustes a mano y el remolino (fx.js) de fondo.
func TestHomeTwoDoors(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	page := a.get("/").body
	if n := strings.Count(page, `name="name"`); n != 1 {
		t.Errorf("campos de nombre: %d, quiero 1", n)
	}
	if n := strings.Count(page, `hx-include="#home-name"`); n != 2 {
		t.Errorf("formularios que incluyen el nombre: %d, quiero 2", n)
	}
	for _, want := range []string{
		`id="home-name"`,
		`hx-post="/join"`,
		`hx-post="/rooms"`,
		`data-sum="mode">Extremo<`,
		`name="timer"`, `name="turn"`, `name="penalty"`, `name="rule7"`, `name="rule0"`,
		`src="/static/fx.js?v=`,
		`src="/static/home.js?v=`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("la portada no contiene %s", want)
		}
	}
	if r := a.get("/static/home.js"); r.status != 200 || !strings.Contains(r.body, "code-cards") {
		t.Errorf("home.js: status %d", r.status)
	}
	if inv := a.get("/?code=ABCDE").body; !strings.Contains(inv, "door-join plate is-invited") || !strings.Contains(inv, `value="ABCDE"`) {
		t.Error("con codigo, la puerta de unirse debe destacarse y traer el codigo")
	}
}
