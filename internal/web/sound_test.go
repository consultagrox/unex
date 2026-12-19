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
		"tiempo", "precoz", "eliminado", "victoria", "fin", "sala", "mesa", "urgente", "clic",
		"portada_b", "sala_b", "mesa_d", "mesa_f", "mesa_g", "urgente_b", "portada_c", "mesa_h", "mesa_i", "urgente_c", "opcion", "entra", "sale", "empieza", "carta", "ficha", "roce", "mult", "fuego", "estallido", "sello"} {
		r := a.get("/static/audio/" + n + ".mp3")
		if r.status != 200 || r.header.Get("Content-Type") != "audio/mpeg" || len(r.body) < 1000 {
			t.Errorf("%s: status %d tipo %q %d bytes", n, r.status, r.header.Get("Content-Type"), len(r.body))
		}
	}
	// Cada pantalla rota entre sus pistas (PISTAS en sound.js).
	js := a.get("/static/sound.js").body
	for _, want := range []string{"portada: ['portada_b', 'portada_c']", "sala: ['sala', 'sala_b']", "mesa: ['mesa', 'mesa_d', 'mesa_f', 'mesa_g', 'mesa_h', 'mesa_i']", "urgente: ['urgente', 'urgente_b', 'urgente_c']"} {
		if !strings.Contains(js, want) {
			t.Errorf("sound.js sin %q", want)
		}
	}
	code := a.createRoomWith(map[string][]string{"name": {"Ana"}})
	page := a.get("/r/" + code).body
	for _, want := range []string{`src="/static/sound.js?v=`, `data-sound="music"`, `data-sound="sfx"`, `aria-pressed=`} {
		if !strings.Contains(page, want) {
			t.Errorf("la sala no tiene %q", want)
		}
	}
	// UNOX coloca los interruptores en el menu despues del tablero.
	_, board, ok := strings.Cut(page, `id="board"`)
	inside, _, closed := strings.Cut(board, "</main>")
	if !ok || !closed || strings.Contains(inside, "data-sound=") {
		t.Error("los controles de sonido deben ir fuera de #board")
	}
	home := a.get("/").body
	for _, want := range []string{`src="/static/sound.js?v=`, `data-sound="music"`, `data-sound="sfx"`} {
		if !strings.Contains(home, want) {
			t.Errorf("la portada no tiene %q", want)
		}
	}
}
