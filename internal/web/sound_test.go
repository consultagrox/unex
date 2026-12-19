package web

import (
	"strings"
	"testing"
)

// Los audios se sirven embebidos como audio/mpeg (sin depender del
// mime.types del sistema) y la pagina de sala carga el reproductor y sus
// controles, fuera de #board para que sobrevivan a cada swap.
func TestSoundAssetsAndControls(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	for _, n := range []string{"jugar", "robar", "turno", "especial", "golpe", "acumulado", "ultima", "tic",
		"tiempo", "precoz", "eliminado", "victoria", "fin", "sala", "mesa", "urgente", "clic", "opcion", "entra", "sale", "empieza", "carta", "ficha", "roce", "mult", "fuego", "estallido", "sello"} {
		r := a.get("/static/audio/" + n + ".mp3")
		if r.status != 200 || r.header.Get("Content-Type") != "audio/mpeg" || len(r.body) < 1000 {
			t.Errorf("%s: status %d tipo %q %d bytes", n, r.status, r.header.Get("Content-Type"), len(r.body))
		}
	}
	code := a.createRoomWith(map[string][]string{"name": {"Ana"}})
	page := a.get("/r/" + code).body
	for _, want := range []string{`src="/static/sound.js?v=`, `data-sound="music"`, `data-sound="sfx"`, `aria-pressed=`} {
		if !strings.Contains(page, want) {
			t.Errorf("la sala no tiene %q", want)
		}
	}
	if i, j := strings.Index(page, `data-sound="music"`), strings.Index(page, `id="board"`); i < 0 || i > j {
		t.Error("los controles de sonido deben ir fuera de #board")
	}
	home := a.get("/").body
	for _, want := range []string{`src="/static/sound.js?v=`, `data-sound="music"`, `data-sound="sfx"`} {
		if !strings.Contains(home, want) {
			t.Errorf("la portada no tiene %q", want)
		}
	}
}
