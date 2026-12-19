package web

import (
	"bufio"
	"context"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
	"avalancha/internal/view"
)

// ---------- v7: ganar con especial, capacidad hasta 12 y espectadores ----------

func TestHomeV7Fields(t *testing.T) {
	e := newEnv(t)
	html := e.newClient().get("/").body
	for _, want := range []string{
		`name="special" value="1"`, `for="cfg-special"`, "Ganar con carta especial",
		`name="players" value="2"`, `name="players" value="12"`, `name="players" value="6" checked`,
		"Jugadores maximos",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("home sin %q", want)
		}
	}
	// Por defecto la regla esta apagada.
	if strings.Contains(html, `name="special" value="1" checked`) {
		t.Fatal("ganar con especial marcado por defecto")
	}
}

func TestCreateRoomSpecialAndCapacity(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()

	// Defaults: sin especial y 6 jugadores.
	code := a.createRoom("Alice")
	if cfg := e.room(code).Config; cfg.SpecialWin || cfg.MaxPlayers != store.DefaultRoomPlayers {
		t.Fatalf("config por defecto %+v", cfg)
	}

	code = a.createRoomWith(url.Values{"name": {"Alice"}, "special": {"1"}, "rules_present": {"1"}, "players": {"12"}})
	cfg := e.room(code).Config
	if !cfg.SpecialWin || cfg.MaxPlayers != 12 {
		t.Fatalf("config %+v", cfg)
	}
	html := a.get("/r/" + code).body
	for _, want := range []string{"Se puede ganar con carta especial", "Hasta 12 jugadores", `name="players" value="12" checked`, `name="special" value="1" checked`} {
		if !strings.Contains(html, want) {
			t.Fatalf("lobby del anfitrion sin %q", want)
		}
	}
	// Un invitado ve el resumen con el chip de capacidad y el badge.
	b := e.newClient()
	b.join("Bob", code)
	html = b.get("/r/" + code).body
	for _, want := range []string{"Gana con especial", "Hasta 12"} {
		if !strings.Contains(html, want) {
			t.Fatalf("lobby del invitado sin %q", want)
		}
	}

	// Capacidad fuera de rango o mal formada.
	for _, bad := range []string{"1", "13", "0", "x", "-3"} {
		expectFlash(t, a.post("/rooms", url.Values{"name": {"Alice"}, "players": {bad}}), msgBadCapacity)
	}
	expectFlash(t, a.post("/rooms", url.Values{"name": {"Alice"}, "special": {"si"}, "rules_present": {"1"}}), "reglas opcionales")
}

func TestConfigCapacityAndSpecial(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	p := "/r/" + code + "/config"

	// Solo el anfitrion.
	expectFlash(t, b.post(p, url.Values{"players": {"3"}}), "Solo el anfitrion")

	// Bajar a 2 con 2 jugadores: valido. Agregar bot ya no se puede.
	expectBoard(t, a.post(p, url.Values{"players": {"2"}}))
	if n := e.room(code).Config.MaxPlayers; n != 2 {
		t.Fatalf("capacidad %d", n)
	}
	expectFlash(t, a.post("/r/"+code+"/bots", nil), "llena")

	// Subir a 4, agregar 2 bots y luego intentar bajar a 3: error.
	expectBoard(t, a.post(p, url.Values{"players": {"4"}}))
	expectBoard(t, a.post("/r/"+code+"/bots", nil))
	expectBoard(t, a.post("/r/"+code+"/bots", nil))
	expectFlash(t, a.post(p, url.Values{"players": {"3"}}), msgCapacityLow)
	if n := e.room(code).Config.MaxPlayers; n != 4 {
		t.Fatalf("capacidad tras error %d", n)
	}

	// Activar la regla especial y llegar a la partida.
	expectBoard(t, a.post(p, url.Values{"special": {"1"}, "rules_present": {"1"}}))
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	_, _, g := e.state(code)
	if !g.SpecialWinAllowed() || len(g.Players) != 4 {
		t.Fatalf("partida: especial %v jugadores %d", g.SpecialWinAllowed(), len(g.Players))
	}
	if html := a.get("/r/" + code).body; !strings.Contains(html, "Gana con especial") {
		t.Fatal("mesa sin badge de ganar con especial")
	}
}

func TestTwelvePlayersRoom(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "players": {"12"}})
	for i := 0; i < 11; i++ {
		expectBoard(t, a.post("/r/"+code+"/bots", nil))
	}
	expectFlash(t, a.post("/r/"+code+"/bots", nil), "llena")
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	_, _, g := e.state(code)
	if len(g.Players) != 12 {
		t.Fatalf("jugadores %d", len(g.Players))
	}
	html := a.get("/r/" + code).body
	if !strings.Contains(html, "is-crowd") || !strings.Contains(html, `style="--seats: 12"`) || strings.Count(html, `class="zp zc-`) != 12 || strings.Count(html, "--seat-i: ") != 22 {
		t.Fatal("la mesa debe repartir 12 sectores y mostrar los 11 rivales y sus pilas")
	}
}

func TestSpecialBlockedTip(t *testing.T) {
	g, _, err := engine.NewGame([]engine.PlayerInit{{Name: "A"}, {Name: "B"}}, engine.Options{Mode: engine.ModeClassic}, rand.New(rand.NewPCG(3, 3)))
	if err != nil {
		t.Fatal(err)
	}
	cur := g.Turn
	skip := engine.Card{ID: 9001, Kind: engine.KindSkip, Color: g.CurrentColor}
	g.Players[cur].Hand = []engine.Card{skip}
	if g.CanPlay(cur, skip) {
		t.Fatal("con la regla apagada no deberia poder ganar con salto")
	}
	if tip := blockedTip(g, cur, skip); !strings.Contains(tip, "No se puede ganar con una carta especial") {
		t.Fatalf("tip bloqueado %q", tip)
	}
	// Con dos cartas: el tip advierte que la ultima seria especial.
	num := engine.Card{ID: 9002, Kind: engine.KindNumber, Color: g.CurrentColor, Number: 3}
	g.Players[cur].Hand = []engine.Card{num, skip}
	if !g.CanPlay(cur, num) {
		t.Fatal("el numero deberia poder jugarse")
	}
	if tip := cardTip(g, cur, num, true); !strings.Contains(tip, "no sirve para ganar") {
		t.Fatalf("tip sin aviso: %q", tip)
	}
}

func TestSpectatorFullRoom(t *testing.T) {
	e := newEnv(t)
	a, b, s := e.newClient(), e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "players": {"2"}})
	b.join("Bob", code)

	// Sala llena: unirse redirige a mirar, sin agregar al jugador.
	r := s.post("/join", url.Values{"name": {"Sara"}, "code": {code}})
	if r.header.Get("HX-Redirect") != "/r/"+code {
		t.Fatalf("unirse a sala llena: %d %v %q", r.status, r.header, r.body)
	}
	if ps, _ := e.st.ListPlayers(context.Background(), e.room(code).ID); len(ps) != 2 {
		t.Fatalf("jugadores %d", len(ps))
	}
	html := s.get("/r/" + code).body
	for _, want := range []string{"topbar-spect", "sala esta llena", "chat-spect", `sse-connect="/r/` + code + `/events"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("lobby espectador sin %q", want)
		}
	}
	for _, bad := range []string{`id="chat-form"`, `id="avatar-dlg"`, "Iniciar partida"} {
		if strings.Contains(html, bad) {
			t.Fatalf("lobby espectador con %q", bad)
		}
	}

	// Si se libera lugar, el tablero del espectador ofrece unirse y la
	// pagina de la sala lo manda al formulario de inicio.
	expectBoard(t, a.post("/r/"+code+"/config", url.Values{"players": {"3"}}))
	bd, err := e.srv.buildBoard(context.Background(), e.room(code), spectator)
	if err != nil {
		t.Fatal(err)
	}
	if bd.Lobby == nil || !bd.Lobby.Spectator || !bd.Lobby.CanJoin {
		t.Fatalf("lobby del espectador con lugar: %+v", bd.Lobby)
	}
	if r := s.get("/r/" + code); r.status != http.StatusSeeOther || r.header.Get("Location") != "/?code="+code {
		t.Fatalf("sala con lugar: %d %q", r.status, r.header.Get("Location"))
	}
	expectBoard(t, a.post("/r/"+code+"/config", url.Values{"players": {"2"}}))

	// SSE del espectador: tablero sin mano y chat de solo lectura.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.ts.URL+"/r/"+code+"/events", nil)
	res, err := s.c.Do(req)
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("sse espectador status %d", res.StatusCode)
	}
	br := bufio.NewReader(res.Body)
	if ev, _ := readEvent(t, br); ev != "board" {
		t.Fatalf("primer evento %q", ev)
	}
	if ev, _ := readEvent(t, br); ev != "chat" {
		t.Fatalf("segundo evento %q", ev)
	}

	expectBoard(t, a.post("/r/"+code+"/start", nil))
	deadline := time.Now().Add(10 * time.Second)
	var board string
	for board == "" {
		if time.Now().After(deadline) {
			t.Fatal("no llego la mesa al espectador")
		}
		ev, data := readEvent(t, br)
		if body := strings.Join(data, "\n"); ev == "board" && strings.Contains(body, "spect-banner") {
			board = body
		}
	}
	if strings.Contains(board, "data-card=") || strings.Contains(board, "data-tip=") || strings.Contains(board, "me-seat") {
		t.Fatal("el espectador recibe una mano")
	}
	if strings.Count(board, `class="opp`) < 2 || !strings.Contains(board, "Alice") || !strings.Contains(board, "Bob") {
		t.Fatal("el espectador no ve a los dos jugadores")
	}
	expectNoForeignIDs(t, e, code, -1, board)

	// El chat de los jugadores llega al espectador.
	if r := a.post("/r/"+code+"/chat", url.Values{"text": {"hola"}}); r.status != http.StatusNoContent {
		t.Fatalf("chat %d", r.status)
	}
	for {
		ev, data := readEvent(t, br)
		if ev == "chat" {
			if !strings.Contains(strings.Join(data, ""), "hola") {
				t.Fatalf("chat al espectador %q", data)
			}
			break
		}
	}

	// El espectador no puede actuar ni escribir.
	for _, path := range []string{"/chat", "/draw", "/pass", "/bots", "/start", "/avatar"} {
		if r := s.post("/r/"+code+path, url.Values{"text": {"x"}}); r.status != http.StatusForbidden {
			t.Fatalf("espectador POST %s: %d", path, r.status)
		}
	}
	// Unirse a una partida empezada tambien lleva a mirar.
	if r := s.post("/join", url.Values{"name": {"Sara"}, "code": {code}}); r.header.Get("HX-Redirect") != "/r/"+code {
		t.Fatalf("unirse a partida empezada: %v", r.header)
	}
	if html := s.get("/r/" + code).body; !strings.Contains(html, "Modo espectador") {
		t.Fatal("pagina de espectador sin aviso")
	}
}

func TestSpectatorNotFullRedirectsHome(t *testing.T) {
	e := newEnv(t)
	a, s := e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	r := s.get("/r/" + code)
	if r.status != http.StatusSeeOther || r.header.Get("Location") != "/?code="+code {
		t.Fatalf("sala con lugar: %d %q", r.status, r.header.Get("Location"))
	}
}

func TestArcSlots(t *testing.T) {
	for _, spec := range []arcSpec{arcWide, arcPhone} {
		for n := 2; n <= 11; n++ {
			pts := arcSlots(n, spec)
			if len(pts) != n {
				t.Fatalf("n=%d puntos %d", n, len(pts))
			}
			for i, p := range pts {
				if math.Abs(math.Hypot(p[0], p[1])-1) > 0.001 {
					t.Fatalf("punto %d fuera del circulo unidad: %v", i, p)
				}
			}
			// Simetria: el primero y el ultimo son espejo en x.
			if f, l := pts[0], pts[n-1]; math.Abs(f[0]+l[0]) > 0.01 || math.Abs(f[1]-l[1]) > 0.01 {
				t.Fatalf("n=%d arco asimetrico %v %v", n, f, l)
			}
			// Distancias consecutivas (en pixeles proporcionales) casi iguales.
			var min, max float64 = math.Inf(1), 0
			for i := 1; i < n; i++ {
				d := math.Hypot(spec.rx*(pts[i][0]-pts[i-1][0]), spec.ry*(pts[i][1]-pts[i-1][1]))
				min, max = math.Min(min, d), math.Max(max, d)
			}
			if n > 2 && max-min > 0.1*max { // cuerdas vs arco: tolerancia 10%
				t.Fatalf("n=%d separacion desigual %.3f..%.3f", n, min, max)
			}
		}
	}
	if got := arcSlots(1, arcWide); len(got) != 1 || got[0] != [2]float64{0, -1} {
		t.Fatalf("un solo rival: %v", got)
	}
	seats := make([]view.Seat, 5)
	placeCrowd(seats)
	if seats[0].Pos != nil {
		t.Fatal("con 5 rivales no se usa el arco")
	}
	seats = make([]view.Seat, 6)
	placeCrowd(seats)
	for i, st := range seats {
		if st.Pos == nil {
			t.Fatalf("asiento %d sin posicion", i)
		}
	}
}
