package web

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"avalancha/internal/engine"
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

// Dos +4 suman ocho, pero el meteorito cuenta las dos cartas jugadas.
func TestMunecosStackDepth(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"no_mercy"}, "timer": {"0"}})
	b.join("Bob", code)
	path := "/r/" + code
	start := a.post(path+"/start", nil)
	expectBoard(t, start)
	expectMeta(t, "inicio", animMeta(t, start.body), "data-stack-depth", "0")
	var cards [2]int
	e.mutate(code, func(g *engine.Game) {
		g.Turn, g.Phase = 0, engine.PhasePlay
		for i := range cards {
			c := &g.Players[i].Hand[0]
			c.Kind, c.Color = engine.KindDraw4, g.CurrentColor
			cards[i] = c.ID
		}
	})
	for i, player := range []*client{a, b} {
		r := player.post(path+"/play", url.Values{"card": {strconv.Itoa(cards[i])}})
		expectBoard(t, r)
		expectMeta(t, "jugada", animMeta(t, r.body), "data-stack-depth", strconv.Itoa(i+1))
	}
	expectMeta(t, "recarga", animMeta(t, a.get(path).body), "data-stack-depth", "2")
	r := a.post(path+"/draw", nil)
	expectBoard(t, r)
	expectMeta(t, "robo", animMeta(t, r.body), "data-stack-depth", "0")
	if !strings.Contains(r.body, `data-event="stack_taken" data-player="0"`) {
		t.Fatal("falta el destinatario del acumulado")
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

func TestToyReactionCooldown(t *testing.T) {
	h := newToyHub()
	now := time.Unix(1000, 0)
	if !h.allowReaction(12, 0, 1, now) {
		t.Fatal("primera reaccion rechazada")
	}
	for _, pair := range [][2]int{{0, 2}, {2, 1}, {1, 3}, {3, 0}} {
		if h.allowReaction(12, pair[0], pair[1], now.Add(time.Second)) {
			t.Fatalf("muneco ocupado: %v", pair)
		}
	}
	if !h.allowReaction(13, 0, 1, now) || !h.allowReaction(12, 2, 2, now) {
		t.Fatal("bloqueo se extendio a otro muneco o partida")
	}
	if !h.allowReaction(12, 1, 0, now.Add(toyReactionCooldown)) {
		t.Fatal("bloqueo no vencio")
	}
}

func TestMunecoReaction(t *testing.T) {
	e, _ := newFakeEnv(t)
	a, b, spectator := e.newClient(), e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	path := "/r/" + code + "/muneco"
	act := func(cl *client, action, seat, game string, want int) {
		t.Helper()
		form := url.Values{"a": {action}, "s": {seat}, "p": {"0"}, "r": {"0"}, "c": {"tab1"}, "g": {game}}
		if r := cl.post(path, form); r.status != want {
			t.Fatalf("%v: %d, quiero %d (%q)", form, r.status, want, r.body)
		}
	}
	act(a, "laugh", "0", "1", http.StatusConflict)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	room, game, _ := e.state(code)
	gid := strconv.FormatInt(game.ID, 10)
	ch, _, cancel := e.srv.toys.Subscribe(room.ID, time.Now())
	defer cancel()

	act(a, "laugh", "1", gid, http.StatusBadRequest)
	act(a, "highfive", "0", gid, http.StatusBadRequest)
	act(a, "corral", "2", gid, http.StatusBadRequest)
	act(a, "corral", "1", "", http.StatusBadRequest)
	act(a, "corral", "1", strconv.FormatInt(game.ID+1, 10), http.StatusConflict)
	act(spectator, "corral", "1", gid, http.StatusForbidden)
	act(a, "corral", "1", gid, http.StatusNoContent)
	select {
	case data := <-ch:
		var m toyMsg
		if err := json.Unmarshal(data, &m); err != nil || m.A != "corral" || m.G != gid || m.B != 0 || m.S != 1 || m.C != "tab1" || m.N != "Alice" {
			t.Fatalf("evento %s: %+v, %v", data, m, err)
		}
	case <-time.After(time.Second):
		t.Fatal("falta el evento")
	}
	act(a, "dance", "0", gid, http.StatusTooManyRequests)
	act(b, "laugh", "1", gid, http.StatusTooManyRequests)
	select {
	case data := <-ch:
		t.Fatalf("evento no autorizado: %s", data)
	default:
	}
	_, after, _ := e.state(code)
	if after.Version != game.Version || string(after.State) != string(game.State) {
		t.Fatal("una reaccion cambio el estado de juego")
	}
	e.mutate(code, func(g *engine.Game) { g.Players[1].Eliminated = true })
	act(a, "corral", "1", gid, http.StatusBadRequest)
	act(b, "clap", "1", gid, http.StatusForbidden)
	e.mutate(code, func(g *engine.Game) { g.Phase = engine.PhaseFinished })
	act(a, "clap", "0", gid, http.StatusConflict)
}

// Ruleta: la ventana muestra las cartas en el orden en que salieron, con la
// ultima (la que trajo el color) marcada. La victima ve las caras y sus IDs
// en orden (para animar en ese orden); los demas solo dorsos.
func TestRuletaVentanaOrden(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.newClient(), e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))

	var want []int
	e.mutate(code, func(g *engine.Game) {
		var others []engine.Card
		var red *engine.Card
		var rest []engine.Card
		for _, cd := range g.DrawPile {
			switch {
			case cd.Kind == engine.KindNumber && cd.Color == engine.Red && red == nil:
				x := cd
				red = &x
			case cd.Kind == engine.KindNumber && cd.Color != engine.Red && len(others) < 5:
				others = append(others, cd)
			default:
				rest = append(rest, cd)
			}
		}
		// El tope es el ultimo: salen others[4], ..., others[0] y despues la roja.
		g.DrawPile = append(append(rest, *red), others...)
		for i := len(others) - 1; i >= 0; i-- {
			want = append(want, others[i].ID)
		}
		want = append(want, red.ID)
		g.Phase = engine.PhaseRoulette
		g.RouletteSeat = 1
		g.Turn = 0
	})
	if r := b.post("/r/"+code+"/color", url.Values{"color": {"red"}}); r.status != http.StatusOK {
		t.Fatalf("color: %d %q", r.status, r.body)
	}
	ids := make([]string, len(want))
	for i, id := range want {
		ids[i] = strconv.Itoa(id)
	}

	// Bob, la victima: caras en orden, IDs en orden y la ultima marcada.
	page := b.get("/r/" + code).body
	_, rv, ok := strings.Cut(page, `id="reveal-data"`)
	if !ok {
		t.Fatal("la victima no recibe la ventana de la ruleta")
	}
	rv, _, _ = strings.Cut(rv, `data-reveal-close`)
	if !strings.Contains(rv, `data-ids="`+strings.Join(ids, " ")+`"`) || !strings.Contains(rv, `data-count="6"`) {
		t.Fatalf("ids en orden: %s", rv)
	}
	if strings.Count(rv, `class="rv-item`) != 6 || strings.Count(rv, `rv-item is-last`) != 1 || strings.Contains(rv, "card-back") {
		t.Fatalf("items de la victima: %s", rv)
	}
	if !regexp.MustCompile(`rv-item is-last"><span class="rv-n">6</span><span class="card c-red k-number"`).MatchString(rv) {
		t.Fatalf("la ultima no es la roja: %s", rv)
	}
	if !strings.Contains(rv, "Tu ruleta") || !strings.Contains(rv, "sali&oacute; en la carta 6") {
		t.Fatalf("textos de la victima: %s", rv)
	}

	// Alice y un espectador: dorsos, sin IDs ni caras.
	for _, cl := range []*client{a, c} {
		page := cl.get("/r/" + code).body
		_, rv, ok := strings.Cut(page, `id="reveal-data"`)
		if !ok {
			t.Fatal("los demas no reciben la ventana")
		}
		rv, _, _ = strings.Cut(rv, `data-reveal-close`)
		if strings.Contains(rv, "data-ids") || strings.Contains(rv, "c-red k-") || strings.Count(rv, "card-back") != 6 || !strings.Contains(rv, "Ruleta de <strong>Bob</strong>") {
			t.Fatalf("vista ajena de la ruleta: %s", rv)
		}
	}
}
