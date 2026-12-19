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

// Musica por pantalla: sound.js rota entre varias pistas (var PISTAS) y
// cada una existe. La portada tiene su propia musica.
func TestMusicPlaylists(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	js := a.get("/static/sound.js").body
	i := strings.Index(js, "var PISTAS = {")
	if i < 0 {
		t.Fatal("sound.js sin var PISTAS")
	}
	block := js[i : i+strings.Index(js[i:], "};")]
	want := map[string]int{"portada": 1, "sala": 2, "mesa": 4, "urgente": 2}
	for kind, min := range want {
		k := strings.Index(block, kind+":")
		if k < 0 {
			t.Errorf("sin pistas de %s", kind)
			continue
		}
		line := block[k : k+strings.Index(block[k:], "]")]
		names := strings.Split(line[strings.Index(line, "[")+1:], ",")
		if len(names) < min {
			t.Errorf("%s: %d pistas, quiero al menos %d", kind, len(names), min)
		}
		for _, n := range names {
			n = strings.Trim(strings.TrimSpace(n), "'")
			r := a.get("/static/audio/" + n + ".mp3")
			if r.status != 200 || r.header.Get("Content-Type") != "audio/mpeg" || len(r.body) < 100000 {
				t.Errorf("%s: pista %q no servida (%d, %d bytes)", kind, n, r.status, len(r.body))
			}
		}
	}
}
