package web

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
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
		`class="log-list"`, `id="muneco-feed" sse-swap="muneco"`,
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

// Munecos en vivo: lo que un jugador le hace a un muneco llega por SSE
// (evento "muneco") a todas las conexiones de la sala, espectadores
// incluidos; quien no juega no puede mandar.
func TestMunecoLive(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.newClient(), e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	p := "/r/" + code + "/muneco"
	ok := url.Values{"a": {"tap"}, "s": {"1"}, "p": {"1.25"}, "r": {"1"}, "c": {"abc123"}}

	// En la sala de espera no se reparte nada (no hay mesa).
	if r := a.post(p, ok); r.status != http.StatusNoContent {
		t.Fatalf("en espera: %d %q", r.status, r.body)
	}
	expectBoard(t, a.post("/r/"+code+"/start", nil))

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// toy lee el proximo evento "muneco" (salta tableros que lleguen en el medio).
	toy := func(br *bufio.Reader) (string, []string) {
		for {
			ev, data := readAnyEvent(t, br)
			if ev != "board" && ev != "chat" {
				return ev, data
			}
		}
	}
	open := func(cl *client) *bufio.Reader {
		req, _ := http.NewRequestWithContext(ctx, "GET", e.ts.URL+"/r/"+code+"/events", nil)
		res, err := cl.c.Do(req)
		if err != nil {
			t.Fatalf("sse: %v", err)
		}
		t.Cleanup(func() { res.Body.Close() })
		br := bufio.NewReader(res.Body)
		for _, want := range []string{"board", "chat"} {
			if ev, _ := readAnyEvent(t, br); ev != want {
				t.Fatalf("evento %q, quiero %q", ev, want)
			}
		}
		// Al conectar llega la hora del servidor.
		ev, data := toy(br)
		var m toyMsg
		if ev != "muneco" || json.Unmarshal([]byte(strings.Join(data, "\n")), &m) != nil || m.A != "clock" || m.T == 0 {
			t.Fatalf("reloj: %q %q", ev, data)
		}
		return br
	}
	bb := open(b) // Bob juega
	cc := open(c) // un espectador mira

	before := time.Now().UnixMilli()
	if r := a.post(p, ok); r.status != http.StatusNoContent {
		t.Fatalf("tap: %d %q", r.status, r.body)
	}
	for _, br := range []*bufio.Reader{bb, cc} {
		ev, data := toy(br)
		var m toyMsg
		if ev != "muneco" || json.Unmarshal([]byte(strings.Join(data, "\n")), &m) != nil {
			t.Fatalf("muneco por sse: %q %q", ev, data)
		}
		if m.A != "tap" || m.S != 1 || m.P != 1.25 || m.R != 1 || m.N != "Alice" || m.B != 0 || m.C != "abc123" || m.T < before {
			t.Fatalf("mensaje: %+v", m)
		}
	}

	// Validaciones.
	for _, bad := range []url.Values{
		{"a": {"bailar"}, "s": {"1"}, "p": {"1"}, "r": {"1"}},
		{"a": {"tap"}, "s": {"12"}, "p": {"1"}, "r": {"1"}},
		{"a": {"tap"}, "s": {"-1"}, "p": {"1"}, "r": {"1"}},
		{"a": {"move"}, "s": {"1"}, "p": {"13"}, "r": {"1"}},
		{"a": {"move"}, "s": {"1"}, "p": {"NaN"}, "r": {"1"}},
		{"a": {"move"}, "s": {"1"}, "p": {"1"}, "r": {"4"}},
		{"a": {"tap"}, "s": {"1"}, "p": {"1"}, "r": {"1"}, "c": {"<x>"}},
	} {
		if r := a.post(p, bad); r.status != http.StatusBadRequest {
			t.Fatalf("%v: %d", bad, r.status)
		}
	}
	if r := c.post(p, ok); r.status != http.StatusForbidden {
		t.Fatalf("espectador: %d", r.status)
	}

	// Un "drop" se recuerda: quien se conecta despues ve donde quedo.
	drop := url.Values{"a": {"drop"}, "s": {"0"}, "p": {"2.5"}, "r": {"0.4"}, "c": {"zz"}}
	if r := b.post(p, drop); r.status != http.StatusNoContent {
		t.Fatalf("drop: %d", r.status)
	}
	if ev, data := toy(bb); ev != "muneco" || !strings.Contains(strings.Join(data, ""), `"a":"drop"`) {
		t.Fatalf("drop en vivo: %q %q", ev, data)
	}
	late := open(e.newClient())
	if ev, data := toy(late); ev != "muneco" || !strings.Contains(strings.Join(data, ""), `"a":"drop","s":0,"p":2.5`) {
		t.Fatalf("drop repetido: %q %q", ev, data)
	}
}

func TestToyLimiter(t *testing.T) {
	l := newToyLimiter()
	t0 := time.Unix(1000, 0)
	for i := 0; i < toyBurst; i++ {
		if !l.allow(1, t0) {
			t.Fatalf("mensaje %d rechazado dentro del cupo", i)
		}
	}
	if l.allow(1, t0) || !l.allow(2, t0) {
		t.Fatal("cupo por jugador mal aplicado")
	}
	if !l.allow(1, t0.Add(toyRefill)) {
		t.Fatal("no recupera un mensaje por toyRefill")
	}
}
