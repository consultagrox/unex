package web

import (
	"strings"
	"testing"
)

// Efectos de particulas: la sala carga el cargador fx.js (que importa la
// capa fx3d.js solo cuando hace falta) y three.js se sirve desde el propio
// servidor, como modulo JavaScript, para no abrir la CSP a terceros.
func TestFxLayerAssets(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	code := a.createRoomWith(map[string][]string{"name": {"Ana"}})
	page := a.get("/r/" + code).body
	if !strings.Contains(page, `src="/static/fx.js?v=`) {
		t.Error("la sala no carga fx.js")
	}
	for _, p := range []string{"fx.js", "fx3d.js", "vendor/three-0.187.0/three.webgpu.js", "vendor/three-0.187.0/three.core.js", "vendor/three-0.187.0/three.tsl.js", "vendor/three-0.187.0/LICENSE.txt"} {
		r := a.get("/static/" + p)
		if r.status != 200 || len(r.body) < 100 {
			t.Errorf("%s: status %d, %d bytes", p, r.status, len(r.body))
			continue
		}
		if strings.HasSuffix(p, ".js") && !strings.Contains(r.header.Get("Content-Type"), "javascript") {
			t.Errorf("%s: tipo %q", p, r.header.Get("Content-Type"))
		}
	}
	if r := a.get("/static/fx3d.js"); !strings.Contains(r.body, "/static/vendor/three-0.187.0/three.webgpu.js") {
		t.Error("fx3d.js debe importar three.js local")
	}
}
