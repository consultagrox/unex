package web

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

// ---------- infraestructura de tests ----------

type env struct {
	t   *testing.T
	ts  *httptest.Server
	srv *Server
	st  store.Store
}

// tlogWriter envia los logs del servidor a t.Log mientras el test vive.
type tlogWriter struct{ t *testing.T }

func (w tlogWriter) Write(p []byte) (int, error) {
	w.t.Helper()
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvOpts(t, Options{ClockInterval: 50 * time.Millisecond})
}

// newEnvOpts crea el entorno con opciones (Logger y BotDelay los fija el test).
func newEnvOpts(t *testing.T, opts Options) *env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	opts.BotDelay = 0
	opts.Logger = log.New(tlogWriter{t}, "", 0)
	if opts.Limits == (Limits{}) {
		// Los tests no prueban el cupo salvo que lo pidan (ratelimit_test.go).
		opts.Limits = Limits{CreatePerMinute: 1e6, CreateBurst: 1e6, ActionsPerSecond: 1e6, ActionsBurst: 1e6}
	}
	srv, err := NewServer(st, opts)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	t.Cleanup(srv.Close) // corre antes que ts.Close (orden LIFO): corta SSE y bots
	return &env{t: t, ts: ts, srv: srv, st: st}
}

type client struct {
	e *env
	c *http.Client
}

func (e *env) newClient() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, c: &http.Client{
		Jar:     jar,
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

type resp struct {
	status int
	header http.Header
	body   string
}

func (c *client) do(method, path string, form url.Values, hdr map[string]string) resp {
	c.e.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, c.e.ts.URL+path, body)
	if err != nil {
		c.e.t.Fatalf("request: %v", err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	r, err := c.c.Do(req)
	if err != nil {
		c.e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		c.e.t.Fatalf("leer cuerpo: %v", err)
	}
	return resp{status: r.StatusCode, header: r.Header, body: string(b)}
}

var htmx = map[string]string{"HX-Request": "true"}

func (c *client) get(path string) resp { return c.do("GET", path, nil, nil) }

func (c *client) post(path string, form url.Values) resp {
	if form == nil {
		form = url.Values{}
	}
	return c.do("POST", path, form, htmx)
}

// createRoom crea una sala con la configuracion por defecto y devuelve su codigo.
func (c *client) createRoom(name string) string {
	c.e.t.Helper()
	return c.createRoomWith(url.Values{"name": {name}})
}

// createRoomWith crea una sala con el formulario dado y devuelve su codigo.
func (c *client) createRoomWith(form url.Values) string {
	c.e.t.Helper()
	r := c.post("/rooms", form)
	loc := hxLocation(c.e.t, r)
	if r.status != 200 || !strings.HasPrefix(loc, "/r/") {
		c.e.t.Fatalf("crear sala: status %d HX-Location %q body %q", r.status, loc, r.body)
	}
	return strings.TrimPrefix(loc, "/r/")
}

func (c *client) join(name, code string) {
	c.e.t.Helper()
	r := c.post("/join", url.Values{"name": {name}, "code": {code}})
	if loc := hxLocation(c.e.t, r); loc != "/r/"+code {
		c.e.t.Fatalf("unirse: status %d HX-Location %q body %q", r.status, loc, r.body)
	}
}

// hxLocation devuelve el path de HX-Location ("" si no viene) y verifica que
// el cambio de pagina sea dentro del documento: solo se reemplaza #app (el
// remolino y las particulas, fuera de #app, siguen vivos).
func hxLocation(t *testing.T, r resp) string {
	t.Helper()
	raw := r.header.Get("HX-Location")
	if raw == "" {
		return ""
	}
	var loc struct {
		Path, Target, Select, Swap string
	}
	if err := json.Unmarshal([]byte(raw), &loc); err != nil {
		t.Fatalf("HX-Location no es JSON: %q", raw)
	}
	if loc.Target != "#app" || loc.Select != "#app > .page" || loc.Swap != "innerHTML" {
		t.Fatalf("HX-Location debe reemplazar solo #app: %q", raw)
	}
	if r.header.Get("HX-Redirect") != "" {
		t.Fatalf("no debe recargar la pagina (HX-Redirect %q)", r.header.Get("HX-Redirect"))
	}
	return loc.Path
}

// expectFlash verifica que la respuesta sea un flash con el texto dado.
func expectFlash(t *testing.T, r resp, want string) {
	t.Helper()
	if r.header.Get("HX-Retarget") != "#flash" || r.header.Get("HX-Reswap") != "innerHTML" {
		t.Fatalf("se esperaba flash %q; status %d headers %v body %q", want, r.status, r.header, r.body)
	}
	if !strings.Contains(r.body, want) {
		t.Fatalf("flash %q no contiene %q", r.body, want)
	}
}

// expectBoard verifica una respuesta exitosa con el fragmento board.
func expectBoard(t *testing.T, r resp) {
	t.Helper()
	if r.status != 200 || r.header.Get("HX-Retarget") != "" {
		t.Fatalf("se esperaba board; status %d retarget %q body %q", r.status, r.header.Get("HX-Retarget"), r.body)
	}
}

// state lee el estado actual de la partida de la sala.
func (e *env) state(code string) (store.Room, store.Game, *engine.Game) {
	e.t.Helper()
	ctx := context.Background()
	room, err := e.st.GetRoomByCode(ctx, code)
	if err != nil {
		e.t.Fatalf("GetRoomByCode: %v", err)
	}
	game, err := e.st.GetCurrentGame(ctx, room.ID)
	if err != nil {
		e.t.Fatalf("GetCurrentGame: %v", err)
	}
	var g engine.Game
	if err := json.Unmarshal(game.State, &g); err != nil {
		e.t.Fatalf("unmarshal: %v", err)
	}
	return room, game, &g
}

var (
	reDataCard = regexp.MustCompile(`data-card="(\d+)"`)
	reValsCard = regexp.MustCompile(`"card":\s*(\d+)`)
)

func idsIn(re *regexp.Regexp, html string) []int {
	var out []int
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		n, _ := strconv.Atoi(m[1])
		out = append(out, n)
	}
	return out
}

// ---------- tests ----------

func TestRoomFlow(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.newClient(), e.newClient(), e.newClient()

	// Cookie de sesion HttpOnly + SameSite=Lax.
	r := a.get("/")
	if r.status != 200 {
		t.Fatalf("GET /: %d", r.status)
	}
	sc := r.header.Get("Set-Cookie")
	if !strings.HasPrefix(sc, "avs=") || !strings.Contains(sc, "HttpOnly") || !strings.Contains(sc, "SameSite=Lax") {
		t.Fatalf("cookie de sesion incorrecta: %q", sc)
	}
	if r.header.Get("Content-Security-Policy") == "" || r.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("faltan cabeceras de seguridad: %v", r.header)
	}

	code := a.createRoom("Alice")
	if len(code) != 5 {
		t.Fatalf("codigo %q", code)
	}

	// Unirse sin htmx (303) y con el codigo en minusculas.
	r = b.do("POST", "/join", url.Values{"name": {"Bob"}, "code": {strings.ToLower(code)}}, nil)
	if r.status != http.StatusSeeOther || r.header.Get("Location") != "/r/"+code {
		t.Fatalf("join sin htmx: %d %q", r.status, r.header.Get("Location"))
	}
	// Nombre repetido en la sala.
	expectFlash(t, c.post("/join", url.Values{"name": {"alice"}, "code": {code}}), "nombre ya esta en uso")
	// Sala inexistente.
	expectFlash(t, c.post("/join", url.Values{"name": {"Carl"}, "code": {"ZZZZ"}}), "No existe una sala")

	// No miembro en lobby -> 303 a /?code=.
	r = c.get("/r/" + code)
	if r.status != http.StatusSeeOther || r.header.Get("Location") != "/?code="+code {
		t.Fatalf("no miembro: %d %q", r.status, r.header.Get("Location"))
	}
	r = c.get("/?code=" + code)
	if !strings.Contains(r.body, `value="`+code+`"`) {
		t.Fatalf("home no prellena el codigo")
	}

	// Solo el host agrega bots e inicia.
	expectFlash(t, b.post("/r/"+code+"/bots", nil), "Solo el anfitrion")
	r = a.post("/r/"+code+"/bots", nil)
	expectBoard(t, r)
	if !strings.Contains(r.body, "Bot Ana") {
		t.Fatalf("no aparece el bot: %q", r.body)
	}
	expectFlash(t, b.post("/r/"+code+"/start", nil), "Solo el anfitrion")
	// Accion de juego antes de empezar.
	expectFlash(t, a.post("/r/"+code+"/draw", nil), "aun no empezo")

	// Miembro ve la sala.
	r = b.get("/r/" + code)
	if r.status != 200 || !strings.Contains(r.body, `sse-connect="/r/`+code+`/events"`) {
		t.Fatalf("GET sala miembro: %d", r.status)
	}

	r = a.post("/r/"+code+"/start", nil)
	expectBoard(t, r)
	if !strings.Contains(r.body, "data-card=") {
		t.Fatalf("la mesa no muestra la mano")
	}
	expectFlash(t, a.post("/r/"+code+"/start", nil), "ya empezo")
	expectFlash(t, a.post("/r/"+code+"/rematch", nil), "aun no termino")

	// No miembro con partida empezada -> home con error.
	r = c.get("/r/" + code)
	if r.status != 200 || !strings.Contains(r.body, "La partida ya empezo") {
		t.Fatalf("no miembro en partida: %d %q", r.status, r.body)
	}
	expectFlash(t, c.post("/join", url.Values{"name": {"Carl"}, "code": {code}}), "ya empezo")
	// Codigo invalido en la ruta.
	if r := a.get("/r/ab"); r.status != http.StatusNotFound {
		t.Fatalf("codigo invalido: %d", r.status)
	}
	// Estaticos.
	if r := a.get("/static/htmx.min.js"); r.status != 200 || len(r.body) < 1000 {
		t.Fatalf("htmx.min.js: %d", r.status)
	}
	if r := a.get("/static/"); r.status != http.StatusNotFound {
		t.Fatalf("listado de estaticos: %d", r.status)
	}
}

func TestInvalidNames(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	cases := map[string]string{
		"":                   "entre 1 y 16",
		"   ":                "entre 1 y 16",
		"Jos\xc3\xa9":        "solo admite",
		"Nin\xc3\xb1o":       "solo admite",
		"<script>":           "solo admite",
		"abcdefghijklmnopq":  "entre 1 y 16",
		"a\tb":               "solo admite",
		"Robert'); DROP --":  "solo admite",
		"nombre-largo_12.34": "entre 1 y 16",
	}
	for name, want := range cases {
		r := a.post("/rooms", url.Values{"name": {name}})
		if r.header.Get("HX-Location") != "" {
			t.Fatalf("nombre %q aceptado", name)
		}
		expectFlash(t, r, want)
	}
	// Sin htmx: pagina home con el error y 400.
	r := a.do("POST", "/rooms", url.Values{"name": {"Jos\xc3\xa9"}}, nil)
	if r.status != http.StatusBadRequest || !strings.Contains(r.body, "solo admite") {
		t.Fatalf("nombre invalido sin htmx: %d", r.status)
	}
	// Valido, recortado.
	code := a.createRoom("  Ana_B.-1 ")
	room, err := e.st.GetRoomByCode(context.Background(), code)
	if err != nil {
		t.Fatal(err)
	}
	ps, _ := e.st.ListPlayers(context.Background(), room.ID)
	if len(ps) != 1 || ps[0].Name != "Ana_B.-1" {
		t.Fatalf("jugadores %+v", ps)
	}
}

func TestBoardDoesNotLeakOpponentHands(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/bots", nil))
	expectBoard(t, a.post("/r/"+code+"/start", nil))

	for _, cl := range []struct {
		c    *client
		seat int
	}{{a, 0}, {b, 1}} {
		html := cl.c.get("/r/" + code).body
		_, _, g := e.state(code)
		mine := map[int]bool{}
		for _, c := range g.Players[cl.seat].Hand {
			mine[c.ID] = true
		}
		others := map[int]bool{}
		for i, p := range g.Players {
			if i == cl.seat {
				continue
			}
			for _, c := range p.Hand {
				others[c.ID] = true
			}
		}
		dc := idsIn(reDataCard, html)
		if len(dc) != len(mine) {
			t.Fatalf("asiento %d: %d data-card, mano de %d", cl.seat, len(dc), len(mine))
		}
		// Con castigo por precoz activo (default), quien no es actor tiene
		// TODAS sus cartas clicables: hx-vals solo con IDs propios.
		if cl.seat != g.Actor() && len(idsIn(reValsCard, html)) != len(mine) {
			t.Fatalf("asiento %d fuera de turno: %d cartas clicables, mano de %d", cl.seat, len(idsIn(reValsCard, html)), len(mine))
		}
		for _, id := range append(dc, idsIn(reValsCard, html)...) {
			if others[id] || !mine[id] {
				t.Fatalf("asiento %d: la carta %d no es propia y aparece en el HTML", cl.seat, id)
			}
		}
		// v3: tampoco en data-play-card, data-oot-card ni data-top-card.
		expectNoForeignIDs(t, e, code, cl.seat, html)
	}
}

func TestInvalidActions(t *testing.T) {
	e := newEnv(t)
	a, b, d := e.newClient(), e.newClient(), e.newClient()
	// Sin castigo por precoz: jugar fuera de turno es "no es tu turno".
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "penalty_present": {"1"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	_, _, g := e.state(code)
	if g.Actor() != 0 {
		t.Fatalf("actor inicial %d", g.Actor())
	}
	bobCard := g.Players[1].Hand[0].ID
	p := "/r/" + code

	expectFlash(t, b.post(p+"/play", url.Values{"card": {strconv.Itoa(bobCard)}}), "No es tu turno")
	if _, _, g2 := e.state(code); len(g2.Players[1].Hand) != len(g.Players[1].Hand) {
		t.Fatalf("sin castigo la mano de Bob cambio: %d -> %d", len(g.Players[1].Hand), len(g2.Players[1].Hand))
	}
	expectFlash(t, b.post(p+"/draw", nil), "No es tu turno")
	expectFlash(t, a.post(p+"/play", url.Values{"card": {strconv.Itoa(bobCard)}}), "La carta no esta en tu mano")
	expectFlash(t, a.post(p+"/play", url.Values{"card": {"abc"}}), "Carta invalida")
	expectFlash(t, a.post(p+"/play", url.Values{"card": {"-3"}}), "Carta invalida")
	expectFlash(t, a.post(p+"/color", url.Values{"color": {"purple"}}), "Color invalido")
	expectFlash(t, a.post(p+"/color", url.Values{"color": {"red"}}), "Accion no valida en esta fase")
	expectFlash(t, a.post(p+"/swap", url.Values{"target": {"x"}}), "objetivo invalido")
	expectFlash(t, a.post(p+"/pass", nil), "puedes pasar")
	expectFlash(t, a.post(p+"/call", nil), "ULTIMA")
	expectFlash(t, a.post(p+"/accuse", url.Values{"target": {"1"}}), "no puede ser acusado")

	// Ninguna accion invalida cambio la version.
	_, game, _ := e.state(code)
	if game.Version != 1 {
		t.Fatalf("version cambio a %d con acciones invalidas", game.Version)
	}

	// No miembro -> 403.
	r := d.post(p+"/draw", nil)
	if r.status != http.StatusForbidden || !strings.Contains(r.body, "No formas parte") {
		t.Fatalf("no miembro: %d %q", r.status, r.body)
	}
	if r := d.get(p + "/events"); r.status != http.StatusForbidden {
		t.Fatalf("sse no miembro: %d", r.status)
	}

	// CSRF: Origin ajeno -> 403; mismo origen -> permitido.
	r = a.do("POST", p+"/draw", url.Values{}, map[string]string{"HX-Request": "true", "Origin": "http://evil.example"})
	if r.status != http.StatusForbidden {
		t.Fatalf("origin ajeno: %d", r.status)
	}
	r = a.do("POST", p+"/draw", url.Values{}, map[string]string{"HX-Request": "true", "Sec-Fetch-Site": "cross-site"})
	if r.status != http.StatusForbidden {
		t.Fatalf("sec-fetch-site cross-site: %d", r.status)
	}
	r = a.do("POST", p+"/draw", url.Values{}, map[string]string{"HX-Request": "true", "Origin": e.ts.URL})
	expectBoard(t, r)
	if !strings.Contains(r.body, `hx-swap-oob`) {
		t.Fatalf("la respuesta exitosa no limpia el flash")
	}
	_, game, _ = e.state(code)
	if game.Version != 2 {
		t.Fatalf("version %d tras robar", game.Version)
	}
}

// fastClock devuelve un reloj que avanza speed veces mas rapido que el real
// (las pausas por animacion de robo no alargan los tests).
func fastClock(speed int) func() time.Time {
	base := time.Now()
	return func() time.Time { return base.Add(time.Since(base) * time.Duration(speed)) }
}

// TestFullGameHumanVsBots juega partidas completas: 1 humano via HTTP y 3
// bots, en modo classic (sin reloj) y no_mercy (con reloj de 20 min).
func TestFullGameHumanVsBots(t *testing.T) {
	for _, tc := range []struct{ mode, timer string }{{"classic", "0"}, {"no_mercy", "20"}} {
		t.Run(tc.mode, func(t *testing.T) {
			e := newEnvOpts(t, Options{Now: fastClock(20), ClockInterval: 50 * time.Millisecond})
			a := e.newClient()
			code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {tc.mode}, "timer": {tc.timer}})
			playFullGame(t, e, a, code, engine.Mode(tc.mode))
		})
	}
}

func playFullGame(t *testing.T, e *env, a *client, code string, mode engine.Mode) {
	for range 3 {
		expectBoard(t, a.post("/r/"+code+"/bots", nil))
	}
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	p := "/r/" + code

	deadline := time.Now().Add(90 * time.Second)
	lastVersion, lastChange := int64(-1), time.Now()
	humanActions := 0
	for {
		if time.Now().After(deadline) {
			t.Fatalf("la partida no termino a tiempo (acciones humanas %d)", humanActions)
		}
		room, game, g := e.state(code)
		if game.Version != lastVersion {
			lastVersion, lastChange = game.Version, time.Now()
		} else if time.Since(lastChange) > 10*time.Second {
			t.Fatalf("partida trabada en version %d fase %s actor %d", game.Version, g.Phase, g.Actor())
		}
		if g.Phase == engine.PhaseFinished {
			// La sala se leyo antes que la partida: releerla.
			room, _ = e.st.GetRoomByCode(context.Background(), code)
			if game.Status != store.GameFinished || room.Status != store.RoomFinished {
				t.Fatalf("estados finales: game %s room %s", game.Status, room.Status)
			}
			if g.Winner < 0 || game.Winner != g.Winner {
				t.Fatalf("ganador invalido: %d / %d", g.Winner, game.Winner)
			}
			if g.GameMode() != mode || game.GameMode != string(mode) {
				t.Fatalf("modo %s / %s, quiero %s", g.GameMode(), game.GameMode, mode)
			}
			t.Logf("gano %s (asiento %d, fin %s) tras %d acciones humanas, version %d",
				g.Players[g.Winner].Name, g.Winner, g.EndReason, humanActions, game.Version)
			break
		}
		me := g.Players[0]
		var path string
		form := url.Values{}
		switch {
		case !me.Eliminated && len(me.Hand) == 1 && !me.CalledLast:
			path = "/call"
		case g.Actor() != 0 || me.Eliminated:
			time.Sleep(time.Millisecond)
			continue
		case g.Phase == engine.PhaseChooseColor || g.Phase == engine.PhaseRoulette:
			path = "/color"
			form.Set("color", string(engine.Colors[humanActions%4]))
		case g.Phase == engine.PhaseChooseSwap:
			path = "/swap"
			for i := 1; i < len(g.Players); i++ {
				if !g.Players[i].Eliminated {
					form.Set("target", strconv.Itoa(i))
					break
				}
			}
		case len(me.Hand) == 2 && !me.CalledLast:
			path = "/call"
		default:
			ids := g.PlayableIDs(0)
			if len(ids) > 0 {
				keys := make([]int, 0, len(ids))
				for id := range ids {
					keys = append(keys, id)
				}
				sort.Ints(keys)
				path = "/play"
				form.Set("card", strconv.Itoa(keys[0]))
			} else if g.PendingDraw > 0 || !g.DrewThisTurn {
				path = "/draw"
			} else {
				path = "/pass"
			}
		}
		r := a.post(p+path, form)
		if path == "/call" && r.header.Get("HX-Retarget") != "" {
			// Carrera aceptable: un bot pudo terminar la partida o acusar antes.
			continue
		}
		if r.header.Get("HX-Retarget") != "" && strings.Contains(r.body, msgAnimating) {
			// Robo multiple animandose: nadie juega hasta que termine.
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if r.header.Get("HX-Retarget") != "" {
			t.Fatalf("accion %s %v rechazada: %q", path, form, r.body)
		}
		expectBoard(t, r)
		animMeta(t, r.body) // v3: toda mesa trae #anim-meta
		humanActions++
		if humanActions > 3000 {
			t.Fatalf("demasiadas acciones humanas")
		}
	}

	// La mesa final muestra el fin de partida y la revancha al host.
	html := a.get(p).body
	if !strings.Contains(html, "/rematch") {
		t.Fatalf("no aparece la revancha")
	}
	r := a.post(p+"/rematch", nil)
	expectBoard(t, r)
	room, game, g := e.state(code)
	if room.Status != store.RoomPlaying || game.Status != store.GamePlaying || g.Phase == engine.PhaseFinished {
		t.Fatalf("revancha: sala %s partida %s fase %s", room.Status, game.Status, g.Phase)
	}
}

// readEvent lee un evento SSE completo (hasta la linea vacia), ignorando pings.
func readEvent(t *testing.T, br *bufio.Reader) (string, []string) {
	t.Helper()
	var event string
	var data []string
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("leer sse: %v", err)
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case line == "":
			if event == "" && data == nil {
				continue // fin de un comentario (ping)
			}
			return event, data
		case strings.HasPrefix(line, ":"):
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "), line == "data:":
			data = append(data, strings.TrimPrefix(line, "data: "))
		default:
			t.Fatalf("linea sse inesperada: %q", line)
		}
	}
}

func TestSSE(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice")

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.ts.URL+"/r/"+code+"/events", nil)
	res, err := a.c.Do(req)
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") ||
		res.Header.Get("Cache-Control") != "no-cache" || res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("cabeceras sse: %d %v", res.StatusCode, res.Header)
	}
	br := bufio.NewReader(res.Body)
	ev, data := readEvent(t, br)
	if ev != "board" || len(data) == 0 || !strings.Contains(strings.Join(data, "\n"), "Alice") {
		t.Fatalf("primer evento: %q %q", ev, data)
	}

	// Un cambio de otro jugador dispara un nuevo board.
	b.join("Bob", code)
	ev, data = readEvent(t, br)
	if ev != "board" || !strings.Contains(strings.Join(data, "\n"), "Bob") {
		t.Fatalf("segundo evento: %q %q", ev, data)
	}
	// Agregar bot e iniciar: llegan tableros con la mesa.
	expectBoard(t, a.post("/r/"+code+"/bots", nil))
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	deadline := time.Now().Add(10 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatalf("no llego la mesa por SSE")
		}
		_, data = readEvent(t, br)
		if strings.Contains(strings.Join(data, "\n"), "data-card=") {
			break
		}
	}
	room, _ := e.st.GetRoomByCode(context.Background(), code)
	if n := e.srv.hub.count(room.ID); n != 1 {
		t.Fatalf("suscriptores %d", n)
	}
	cancel()
	res.Body.Close()
	waitUntil(t, func() bool { return e.srv.hub.count(room.ID) == 0 })
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 500; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("condicion no alcanzada")
}

func TestWriteSSEFormat(t *testing.T) {
	var sb strings.Builder
	if err := writeSSE(&sb, "board", []byte("<a>\r\n\n<b>\n")); err != nil {
		t.Fatal(err)
	}
	want := "event: board\ndata: <a>\ndata: \ndata: <b>\n\n"
	if sb.String() != want {
		t.Fatalf("got %q want %q", sb.String(), want)
	}
}

func TestParseCodeAndName(t *testing.T) {
	for in, ok := range map[string]bool{"abcd": true, "ABCDE2": true, "ABC": false, "ABCDEFG": false, "ABCI": false, "AB0D": false, " wxyz ": true} {
		if _, got := parseCode(in); got != ok {
			t.Fatalf("parseCode(%q)=%v", in, got)
		}
	}
	for range 50 {
		c := newRoomCode()
		if _, ok := parseCode(c); !ok || len(c) != 5 {
			t.Fatalf("codigo generado invalido %q", c)
		}
	}
}

func TestBuildTableFlags(t *testing.T) {
	g := &engine.Game{
		Players: []engine.Player{
			{Seat: 0, Name: "A", Hand: []engine.Card{
				{ID: 5, Kind: engine.KindDraw10},
				{ID: 3, Kind: engine.KindNumber, Color: engine.Blue, Number: 1},
				{ID: 4, Kind: engine.KindNumber, Color: engine.Red, Number: 9},
				{ID: 2, Kind: engine.KindSkip, Color: engine.Red},
			}},
			{Seat: 1, Name: "B", Hand: make([]engine.Card, 25)},
			{Seat: 2, Name: "C", Eliminated: true},
		},
		Discard:      []engine.Card{{ID: 9, Kind: engine.KindDraw2, Color: engine.Green}},
		CurrentColor: engine.Green,
		Turn:         0,
		Direction:    -1,
		Phase:        engine.PhasePlay,
		PendingDraw:  2,
		StackMin:     2,
		RouletteSeat: engine.NoSeat,
		Winner:       engine.NoSeat,
	}
	tb, err := buildTable("ABCDE", 7, g, 0, true, nil, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var order []int
	for _, c := range tb.Hand {
		order = append(order, c.ID)
	}
	if want := []int{4, 2, 3, 5}; !equalInts(order, want) {
		t.Fatalf("orden de mano %v, quiero %v", order, want)
	}
	if !tb.MyTurn || !tb.CanDraw || tb.DrawLabel != "Robar +2" || tb.CanPass || tb.CanCallLast {
		t.Fatalf("flags: %+v", tb)
	}
	if !tb.Hand[3].Playable || tb.Hand[0].Playable || tb.Hand[3].Color != "wild" {
		t.Fatalf("jugables: %+v", tb.Hand)
	}
	if len(tb.Opponents) != 2 || tb.Opponents[0].Seat != 1 || !tb.Opponents[0].Danger || !tb.Opponents[1].Eliminated {
		t.Fatalf("rivales: %+v", tb.Opponents)
	}
	// Vista de B: ve a C y luego a A, solo cantidades.
	tb, _ = buildTable("ABCDE", 7, g, 1, false, nil, 1000)
	if tb.Opponents[0].Seat != 2 || tb.Opponents[1].Seat != 0 || tb.Opponents[1].CardCount != 4 || tb.MyTurn {
		t.Fatalf("vista B: %+v", tb.Opponents)
	}
	// C eliminado: sin mano ni acciones.
	tb, _ = buildTable("ABCDE", 7, g, 2, false, nil, 1000)
	if len(tb.Hand) != 0 || !tb.IAmEliminated || tb.CanDraw || tb.CanCallLast {
		t.Fatalf("vista eliminado: %+v", tb)
	}
	if _, err := buildTable("ABCDE", 7, g, 3, false, nil, 1000); err == nil {
		t.Fatalf("asiento fuera de rango aceptado")
	}
	// Estado sin modo = no_mercy: limite 30, peligro desde 25. En classic no hay peligro.
	if tb.MercyLimit != 30 || tb.ModeLabel != "Extremo" || tb.TimerEnabled {
		t.Fatalf("modo/limite: %d %q %v", tb.MercyLimit, tb.ModeLabel, tb.TimerEnabled)
	}
	g.Mode = engine.ModeClassic
	tb, _ = buildTable("ABCDE", 7, g, 0, true, nil, 1000)
	if tb.MercyLimit != 0 || tb.ModeLabel != "Clasico" || tb.Opponents[0].Danger {
		t.Fatalf("classic: limite %d etiqueta %q peligro %v", tb.MercyLimit, tb.ModeLabel, tb.Opponents[0].Danger)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestPagesShareShell: portada y sala tienen el mismo armazon (#app con la
// pagina en .page y los mismos scripts), para cambiar de una a otra sin
// recargar el documento.
func TestPagesShareShell(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	home := a.get("/").body
	code := a.createRoom("Ana")
	room := a.get("/r/" + code).body
	for name, page := range map[string]string{"portada": home, "sala": room} {
		if !strings.Contains(page, `<div id="app" hx-history-elt>`) || !strings.Contains(page, `class="page page-`) {
			t.Errorf("%s sin #app > .page como zona de historial", name)
		}
		// Atras/adelante tampoco recargan: htmx pide la pagina y cambia #app.
		if !strings.Contains(page, `"refreshOnHistoryMiss":false`) || !strings.Contains(page, `"historyCacheSize":0`) {
			t.Errorf("%s: atras/adelante deben cambiar #app sin recargar ni usar cache", name)
		}
		for _, js := range []string{"/static/htmx.min.js", "/static/sse.js", "/static/app.js", "/static/fx.js", "/static/anim.js", "/static/sound.js", "/static/home.js", "/static/feel.js", "/static/avatar.js"} {
			if !strings.Contains(page, `src="`+js) {
				t.Errorf("%s no carga %s", name, js)
			}
		}
	}
	if !strings.Contains(room, `hx-target="#app"`) {
		t.Error("el logo de la sala debe volver a la portada sin recargar")
	}
}
