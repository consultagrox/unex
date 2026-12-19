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
	"sync"
	"testing"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

// ---------- infraestructura v2 ----------

// fakeClock es un reloj del servidor controlado por el test.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.UnixMilli(1_800_000_000_000)}
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	f.now = f.now.Add(d)
	f.mu.Unlock()
}

func (f *fakeClock) ms() int64 { return f.Now().UnixMilli() }

// newFakeEnv crea un entorno con reloj falso y sin vigilante automatico (los
// tests llaman checkClocks directamente).
func newFakeEnv(t *testing.T) (*env, *fakeClock) {
	t.Helper()
	fc := newFakeClock()
	return newEnvOpts(t, Options{Now: fc.Now, ClockInterval: -1}), fc
}

// mutate modifica el estado de la partida de la sala (preparar escenarios).
func (e *env) mutate(code string, fn func(g *engine.Game)) {
	e.t.Helper()
	_, game, _ := e.state(code)
	_, err := e.st.UpdateGame(context.Background(), game.ID, func(state []byte) (store.MutateResult, error) {
		var g engine.Game
		if err := json.Unmarshal(state, &g); err != nil {
			return store.MutateResult{}, err
		}
		fn(&g)
		out, err := json.Marshal(&g)
		if err != nil {
			return store.MutateResult{}, err
		}
		return store.MutateResult{State: out, Winner: g.Winner, Clock: clockState(&g)}, nil
	})
	if err != nil {
		e.t.Fatalf("mutate: %v", err)
	}
}

// room devuelve la sala por codigo.
func (e *env) room(code string) store.Room {
	e.t.Helper()
	r, err := e.st.GetRoomByCode(context.Background(), code)
	if err != nil {
		e.t.Fatalf("GetRoomByCode: %v", err)
	}
	return r
}

var (
	reRemaining = regexp.MustCompile(`data-remaining-ms="(-?\d+)"`)
	rePaused    = regexp.MustCompile(`data-paused-until="(\d+)"`)
	reServerNow = regexp.MustCompile(`data-server-now="(\d+)"`)
	reDrawAnim  = regexp.MustCompile(`class="draw-anim[^"]*" data-seat="(\d+)" data-count="(\d+)" data-per-card-ms="(\d+)" data-delay-ms="(\d+)" data-left-ms="(\d+)"`)
)

func attrInt(t *testing.T, re *regexp.Regexp, html string) int64 {
	t.Helper()
	m := re.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("no se encontro %s en el HTML", re)
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	return n
}

// ---------- configuracion de sala ----------

func TestCreateRoomConfig(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()

	// Home ofrece los selectores con los defaults.
	html := a.get("/").body
	for _, want := range []string{`name="mode"`, `value="no_mercy" checked`, `name="timer"`, `value="15" checked`, `name="penalty" value="1" checked`, `name="penalty_present" value="1"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("home sin %q", want)
		}
	}

	// Sin campos de configuracion: defaults.
	code := a.createRoom("Alice")
	if got, want := e.room(code).Config, store.DefaultRoomConfig(); got != want {
		t.Fatalf("config por defecto %+v, quiero %+v", got, want)
	}

	// classic, sin reloj, castigo apagado (checkbox desmarcado + campo oculto).
	b := e.newClient()
	code = b.createRoomWith(url.Values{"name": {"Bob"}, "mode": {"classic"}, "timer": {"0"}, "penalty_present": {"1"}})
	want := store.RoomConfig{MaxPlayers: store.DefaultRoomPlayers, GameMode: store.ModeClassic, MatchTimerMinutes: 0, OutOfTurnPenalty: false, TurnTimerSeconds: store.DefaultTurnTimer}
	if got := e.room(code).Config; got != want {
		t.Fatalf("config %+v, quiero %+v", got, want)
	}
	// El lobby muestra la configuracion actual.
	html = b.get("/r/" + code).body
	for _, s := range []string{"Clasico", "Sin limite", "Sin eliminacion", `hx-post="/r/` + code + `/config"`} {
		if !strings.Contains(html, s) {
			t.Fatalf("lobby sin %q", s)
		}
	}

	// Con penalty marcado.
	c := e.newClient()
	code = c.createRoomWith(url.Values{"name": {"Caro"}, "mode": {"no_mercy"}, "timer": {"5"}, "penalty": {"1"}, "penalty_present": {"1"}})
	want = store.RoomConfig{MaxPlayers: store.DefaultRoomPlayers, GameMode: store.ModeNoMercy, MatchTimerMinutes: 5, OutOfTurnPenalty: true, TurnTimerSeconds: store.DefaultTurnTimer}
	if got := e.room(code).Config; got != want {
		t.Fatalf("config %+v, quiero %+v", got, want)
	}

	// Invalidas -> mensaje, sin crear sala.
	for _, form := range []url.Values{
		{"name": {"Dani"}, "mode": {"turbo"}},
		{"name": {"Dani"}, "mode": {""}},
		{"name": {"Dani"}, "timer": {"7"}},
		{"name": {"Dani"}, "timer": {"-5"}},
		{"name": {"Dani"}, "timer": {"x"}},
		{"name": {"Dani"}, "penalty": {"yes"}},
		{"name": {"Dani"}, "penalty_present": {"0"}},
	} {
		r := a.post("/rooms", form)
		if r.header.Get("HX-Redirect") != "" {
			t.Fatalf("config invalida aceptada: %v", form)
		}
		expectFlash(t, r, "Configuracion de sala invalida")
	}
	// Sin htmx: pagina home con 400.
	r := a.do("POST", "/rooms", url.Values{"name": {"Dani"}, "mode": {"turbo"}}, nil)
	if r.status != http.StatusBadRequest || !strings.Contains(r.body, "Configuracion de sala invalida") {
		t.Fatalf("config invalida sin htmx: %d", r.status)
	}
}

func TestConfigEndpoint(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	p := "/r/" + code + "/config"

	// El invitado no ve el formulario ni puede cambiar la configuracion.
	if html := b.get("/r/" + code).body; strings.Contains(html, `hx-post="/r/`+code+`/config"`) {
		t.Fatalf("el invitado ve el formulario de configuracion")
	}
	expectFlash(t, b.post(p, url.Values{"mode": {"classic"}}), "Solo el anfitrion")

	// Host en lobby: ok, devuelve board y conserva lo no enviado.
	r := a.post(p, url.Values{"mode": {"classic"}, "timer": {"10"}})
	expectBoard(t, r)
	if !strings.Contains(r.body, "Modo <strong>Clasico</strong> - Tiempo <strong>10 min</strong>") {
		t.Fatalf("board sin la config nueva: %q", r.body)
	}
	want := store.RoomConfig{MaxPlayers: store.DefaultRoomPlayers, GameMode: store.ModeClassic, MatchTimerMinutes: 10, OutOfTurnPenalty: true, TurnTimerSeconds: store.DefaultTurnTimer}
	if got := e.room(code).Config; got != want {
		t.Fatalf("config %+v, quiero %+v", got, want)
	}
	// Formulario completo con el checkbox desmarcado.
	expectBoard(t, a.post(p, url.Values{"mode": {"no_mercy"}, "timer": {"0"}, "penalty_present": {"1"}}))
	want = store.RoomConfig{MaxPlayers: store.DefaultRoomPlayers, GameMode: store.ModeNoMercy, MatchTimerMinutes: 0, OutOfTurnPenalty: false, TurnTimerSeconds: store.DefaultTurnTimer}
	if got := e.room(code).Config; got != want {
		t.Fatalf("config %+v, quiero %+v", got, want)
	}
	// Invalida.
	expectFlash(t, a.post(p, url.Values{"timer": {"25"}}), "Configuracion de sala invalida")
	if got := e.room(code).Config; got != want {
		t.Fatalf("config invalida cambio la sala: %+v", got)
	}

	// La partida usa la configuracion de la sala.
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	_, game, g := e.state(code)
	if g.GameMode() != engine.ModeNoMercy || g.OutOfTurnPenalty || g.Clock.Enabled || game.Clock.Enabled || game.GameMode != "no_mercy" {
		t.Fatalf("partida con config equivocada: modo %s castigo %v reloj %v/%v", g.GameMode(), g.OutOfTurnPenalty, g.Clock.Enabled, game.Clock.Enabled)
	}

	// En partida en curso: rechazado.
	expectFlash(t, a.post(p, url.Values{"mode": {"classic"}}), "La partida ya empezo")
}

// ---------- castigo por precoz ----------

func TestOutOfTurnPenalty(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice") // castigo activo por defecto
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))

	// Alice escucha el SSE.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.ts.URL+"/r/"+code+"/events", nil)
	res, err := a.c.Do(req)
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	defer res.Body.Close()
	br := bufio.NewReader(res.Body)
	readEvent(t, br) // board inicial

	_, game, g := e.state(code)
	if g.Actor() != 0 {
		t.Fatalf("actor inicial %d", g.Actor())
	}
	before := len(g.Players[1].Hand)
	card := g.Players[1].Hand[0].ID

	// Bob ve sus cartas clicables aunque no es su turno.
	if html := b.get("/r/" + code).body; !strings.Contains(html, `hx-vals='{"card": `+strconv.Itoa(card)+`}'`) {
		t.Fatalf("la carta de Bob no es clicable fuera de turno")
	}

	r := b.post("/r/"+code+"/play", url.Values{"card": {strconv.Itoa(card)}})
	expectBoard(t, r)
	if !strings.Contains(r.body, "fuera de turno") || !strings.Contains(r.body, `alert-out_of_turn`) {
		t.Fatalf("la respuesta no muestra el castigo: %q", r.body)
	}
	_, game2, g2 := e.state(code)
	if n := len(g2.Players[1].Hand); n != before+2 {
		t.Fatalf("mano de Bob %d, quiero %d", n, before+2)
	}
	found := false
	for _, c := range g2.Players[1].Hand {
		found = found || c.ID == card
	}
	if !found {
		t.Fatalf("la carta tirada fuera de turno no volvio a la mano")
	}
	if g2.Actor() != 0 || game2.Version != game.Version+1 {
		t.Fatalf("turno %d version %d", g2.Actor(), game2.Version)
	}
	evs, err := e.st.ListRecentEvents(context.Background(), game.ID, 5)
	if err != nil {
		t.Fatal(err)
	}
	last := evs[len(evs)-1]
	if last.Type != string(engine.EvOutOfTurn) || last.Seat != 1 || !strings.Contains(last.Text, "Bob tiro fuera de turno") {
		t.Fatalf("evento en BD: %+v", last)
	}

	// Alice recibe por SSE el board con el aviso.
	deadline := time.Now().Add(10 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatalf("no llego el aviso por SSE")
		}
		_, data := readEvent(t, br)
		html := strings.Join(data, "\n")
		if strings.Contains(html, `class="alert alert-out_of_turn"`) && strings.Contains(html, "Bob tiro fuera de turno! Carta devuelta y &#43;2 cartas de castigo") {
			// Alice no ve la carta de Bob.
			for _, id := range append(idsIn(reDataCard, html), idsIn(reValsCard, html)...) {
				if id == card {
					t.Fatalf("la carta de Bob aparece en el board de Alice")
				}
			}
			break
		}
	}
}

// ---------- reloj ----------

func TestClockTimeUpByWatcher(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	// Sin tiempo por turno: el test avanza minutos sin jugar.
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"classic"}, "timer": {"5"}, "turn": {"0"}})
	b.join("Bob", code)
	r := a.post("/r/"+code+"/start", nil)
	expectBoard(t, r)
	if got := attrInt(t, reRemaining, r.body); got != 300000 {
		t.Fatalf("restante inicial %d", got)
	}
	if !strings.Contains(r.body, ">05:00<") || attrInt(t, reServerNow, r.body) != fc.ms() {
		t.Fatalf("reloj inicial incorrecto")
	}
	_, game, _ := e.state(code)
	if !game.Clock.Enabled || game.Clock.RemainingMs != 300000 || game.Clock.RefMs != fc.ms() {
		t.Fatalf("columnas del reloj: %+v", game.Clock)
	}

	// A mitad de tiempo el vigilante no hace nada.
	fc.Advance(2 * time.Minute)
	if n := e.srv.checkClocks(context.Background()); n != 0 {
		t.Fatalf("el vigilante termino %d partidas antes de tiempo", n)
	}
	if html := a.get("/r/" + code).body; attrInt(t, reRemaining, html) != 180000 || !strings.Contains(html, ">03:00<") {
		t.Fatalf("restante a los 2 min incorrecto")
	}

	// Pasado el limite: el vigilante termina la partida.
	fc.Advance(3*time.Minute + time.Second)
	if n := e.srv.checkClocks(context.Background()); n != 1 {
		t.Fatalf("el vigilante termino %d partidas", n)
	}
	_, game, g := e.state(code)
	room := e.room(code)
	if g.Phase != engine.PhaseFinished || g.EndReason != engine.EndTimeUp || len(g.Winners) == 0 {
		t.Fatalf("fin: fase %s razon %q ganadores %v", g.Phase, g.EndReason, g.Winners)
	}
	if game.Status != store.GameFinished || room.Status != store.RoomFinished || game.Winner != g.Winners[0] {
		t.Fatalf("estados: partida %s sala %s ganador %d", game.Status, room.Status, game.Winner)
	}
	// Una segunda pasada no hace nada.
	if n := e.srv.checkClocks(context.Background()); n != 0 {
		t.Fatalf("segunda pasada termino %d", n)
	}

	// La vista muestra la razon, el ganador y el aviso.
	players, _ := e.st.ListPlayers(context.Background(), room.ID)
	board, err := e.srv.buildBoard(context.Background(), room, players[0])
	if err != nil {
		t.Fatal(err)
	}
	tb := board.Table
	if tb == nil || !tb.Finished || tb.EndReason != engine.EndTimeUp || len(tb.WinnerNames) == 0 || tb.WinnerName == "" ||
		tb.AlertKind != "time_up" || tb.Alert != "Se acabo el tiempo" || tb.RemainingMs != 0 || tb.ClockText != "00:00" {
		t.Fatalf("vista final: %+v", tb)
	}
	html := a.get("/r/" + code).body
	if !strings.Contains(html, `data-end="time_up"`) || !strings.Contains(html, "Se acabo el tiempo") || !strings.Contains(html, "/rematch") {
		t.Fatalf("el board final no muestra el fin por tiempo")
	}
	if !strings.Contains(html, tb.WinnerName) {
		t.Fatalf("el board final no muestra al ganador %q", tb.WinnerName)
	}
}

func TestClockTimeUpOnAction(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "timer": {"5"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	_, _, g := e.state(code)
	hand := len(g.Players[0].Hand)

	fc.Advance(5*time.Minute + time.Millisecond)
	r := a.post("/r/"+code+"/draw", nil)
	expectBoard(t, r)
	if !strings.Contains(r.body, `hx-swap-oob="innerHTML"`) || !strings.Contains(r.body, "Se acabo el tiempo.") {
		t.Fatalf("la respuesta no avisa el fin por tiempo: %q", r.body)
	}
	_, game, g := e.state(code)
	if g.Phase != engine.PhaseFinished || g.EndReason != engine.EndTimeUp || game.Status != store.GameFinished {
		t.Fatalf("fin: %s %q %s", g.Phase, g.EndReason, game.Status)
	}
	if len(g.Players[0].Hand) != hand {
		t.Fatalf("la accion se aplico despues del fin por tiempo")
	}
	// Acciones posteriores: partida terminada.
	expectFlash(t, a.post("/r/"+code+"/draw", nil), "La partida ya termino")
}

func TestClockPausesDuringDrawAnimation(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"classic"}, "timer": {"5"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))

	// Alice tiene que aceptar un acumulado de +8.
	e.mutate(code, func(g *engine.Game) {
		g.Turn, g.Phase, g.PendingDraw, g.StackMin = 0, engine.PhasePlay, 8, 0
	})
	fc.Advance(10 * time.Second)
	t0 := fc.ms()
	r := a.post("/r/"+code+"/draw", nil)
	expectBoard(t, r)
	_, game, g := e.state(code)
	if len(g.Players[0].Hand) != 15 {
		t.Fatalf("Alice tiene %d cartas", len(g.Players[0].Hand))
	}
	wantUntil := t0 + 8*engine.DrawPauseMsPerCard
	if g.Clock.PausedUntilMs != wantUntil || game.Clock.PausedUntilMs != wantUntil {
		t.Fatalf("pausa hasta %d / %d, quiero %d", g.Clock.PausedUntilMs, game.Clock.PausedUntilMs, wantUntil)
	}
	rem := attrInt(t, reRemaining, r.body)
	if rem != 290000 || attrInt(t, rePaused, r.body) != wantUntil || !strings.Contains(r.body, "clock is-paused") {
		t.Fatalf("board tras robar: restante %d pausa %d", rem, attrInt(t, rePaused, r.body))
	}
	m := reDrawAnim.FindStringSubmatch(r.body)
	if m == nil || m[1] != "0" || m[2] != "8" || m[3] != "350" || m[4] != "0" || m[5] != "2800" {
		t.Fatalf("draw-anim: %v", m)
	}

	// Bob ve la misma animacion (con el nombre de Alice) por GET.
	html := b.get("/r/" + code).body
	if !strings.Contains(html, "Alice roba 8 cartas") {
		t.Fatalf("Bob no ve la animacion")
	}

	// Dentro de la pausa el restante no baja.
	fc.Advance(2 * time.Second)
	html = a.get("/r/" + code).body
	if got := attrInt(t, reRemaining, html); got != rem {
		t.Fatalf("restante dentro de la pausa %d, quiero %d", got, rem)
	}
	if m := reDrawAnim.FindStringSubmatch(html); m == nil || m[5] != "800" {
		t.Fatalf("draw-anim dentro de la pausa: %v", m)
	}
	// Pasada la pausa descuenta solo lo posterior.
	fc.Advance(1800 * time.Millisecond) // 1000 ms despues del fin de la pausa
	html = a.get("/r/" + code).body
	if got := attrInt(t, reRemaining, html); got != rem-1000 {
		t.Fatalf("restante tras la pausa %d, quiero %d", got, rem-1000)
	}
	if strings.Contains(html, "is-paused") || reDrawAnim.MatchString(html) {
		t.Fatalf("la pausa/animacion sigue visible terminada")
	}
}

// ---------- bots y pausa ----------

func TestBotWait(t *testing.T) {
	cases := []struct {
		delay       time.Duration
		until, now  int64
		want        time.Duration
		explanation string
	}{
		{0, 0, 1000, 0, "sin pausa"},
		{700 * time.Millisecond, 0, 1000, 700 * time.Millisecond, "solo delay"},
		{0, 3800, 1000, 2800 * time.Millisecond, "pausa"},
		{700 * time.Millisecond, 1500, 1000, 700 * time.Millisecond, "delay mayor que la pausa"},
		{700 * time.Millisecond, 4000, 1000, 3 * time.Second, "pausa mayor que el delay"},
		{0, 500, 1000, 0, "pausa ya vencida"},
	}
	for _, c := range cases {
		if got := botWait(c.delay, c.until, c.now); got != c.want {
			t.Fatalf("%s: %v, quiero %v", c.explanation, got, c.want)
		}
	}
}

func TestBotsWaitForDrawPause(t *testing.T) {
	e, fc := newFakeEnv(t)
	a := e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"classic"}, "timer": {"5"}})
	expectBoard(t, a.post("/r/"+code+"/bots", nil))
	expectBoard(t, a.post("/r/"+code+"/start", nil))

	e.mutate(code, func(g *engine.Game) {
		g.Turn, g.Phase, g.PendingDraw, g.StackMin = 0, engine.PhasePlay, 10, 0
	})
	expectBoard(t, a.post("/r/"+code+"/draw", nil))
	_, game, g := e.state(code)
	if g.Actor() != 1 || !g.Paused(fc.ms()) {
		t.Fatalf("actor %d pausado %v", g.Actor(), g.Paused(fc.ms()))
	}
	v := game.Version

	// Con el reloj falso quieto dentro de la pausa, el bot no actua.
	time.Sleep(400 * time.Millisecond)
	if _, game, _ := e.state(code); game.Version != v {
		t.Fatalf("el bot actuo durante la pausa (version %d -> %d)", v, game.Version)
	}
	// Pasada la pausa, el bot actua.
	fc.Advance(time.Duration(10*engine.DrawPauseMsPerCard+1) * time.Millisecond)
	waitUntil(t, func() bool {
		_, game, _ := e.state(code)
		return game.Version > v
	})
}

// ---------- unidades ----------

func TestAlertFrom(t *testing.T) {
	const now = int64(1_800_000_010_000)
	ev := func(seq int64, typ engine.EventType, text string, ageMs int64) store.GameEvent {
		return store.GameEvent{Seq: seq, Type: string(typ), Text: text, CreatedAt: time.UnixMilli(now - ageMs)}
	}
	pass := ev(2, engine.EvPass, "Ana: Paso", 500)
	if txt, k := alertFrom([]store.GameEvent{pass}, "", now); txt != "Ana: Paso" || k != "pass" {
		t.Fatalf("pase reciente: %q %q", txt, k)
	}
	if _, k := alertFrom([]store.GameEvent{pass}, "", now+2000); k != "" {
		t.Fatal("el pase debe desaparecer")
	}
	// Un castigo reciente sigue visible aunque despues haya otras jugadas.
	if txt, k := alertFrom([]store.GameEvent{ev(1, engine.EvOutOfTurn, "x", 1000), pass, ev(3, engine.EvPlay, "y", 400)}, "", now); txt != "x" || k != "out_of_turn" {
		t.Fatalf("castigo reciente: %q %q", txt, k)
	}
	// Viejo (mas de 5 s): no se muestra.
	if txt, k := alertFrom([]store.GameEvent{ev(1, engine.EvOutOfTurn, "x", 5001), ev(2, engine.EvPlay, "y", 100)}, "", now); txt != "" || k != "" {
		t.Fatalf("aviso viejo mostrado: %q %q", txt, k)
	}
	// Varios: el mas reciente.
	if txt, k := alertFrom([]store.GameEvent{ev(1, engine.EvOutOfTurn, "x", 2000), ev(2, engine.EvEliminated, "Ana quedo ELIMINADO", 1000), ev(3, engine.EvPlay, "p", 0)}, "", now); k != "eliminated" || txt != "Ana quedo ELIMINADO" {
		t.Fatalf("eliminado: %q %q", txt, k)
	}
	// Fin por tiempo: siempre, aunque sea viejo.
	if txt, k := alertFrom([]store.GameEvent{ev(4, engine.EvTimeUp, "Se acabo el tiempo", 60000), ev(5, engine.EvWin, "Ana gana por tiempo", 60000)}, engine.EndTimeUp, now); k != "time_up" || txt != "Se acabo el tiempo" {
		t.Fatalf("fin por tiempo: %q %q", txt, k)
	}
	if _, k := alertFrom([]store.GameEvent{ev(4, engine.EvPlay, "p", 0), ev(5, engine.EvWin, "Ana gana", 0)}, engine.EndEmptyHand, now); k != "" {
		t.Fatalf("victoria normal con aviso %q", k)
	}
	if clockText(0) != "00:00" || clockText(1) != "00:01" || clockText(61000) != "01:01" || clockText(900000) != "15:00" {
		t.Fatalf("clockText")
	}
}

// TestAlertSurvivesNextPlay: el aviso de castigo sigue en el board aunque
// otro jugador actue despues, y desaparece pasados 6 s (reloj falso). El
// reloj falso arranca en la hora real porque el store sella CreatedAt con
// el reloj real.
func TestAlertSurvivesNextPlay(t *testing.T) {
	fc := &fakeClock{now: time.Now()}
	e := newEnvOpts(t, Options{Now: fc.Now, ClockInterval: -1})
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "timer": {"0"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	_, _, g := e.state(code)
	card := g.Players[1].Hand[0].ID

	expectBoard(t, b.post("/r/"+code+"/play", url.Values{"card": {strconv.Itoa(card)}}))
	// Alice (la del turno) roba: el ultimo evento ya no es el castigo.
	expectBoard(t, a.post("/r/"+code+"/draw", nil))
	if _, game, _ := e.state(code); game.Version != 3 {
		t.Fatalf("version %d", game.Version)
	}
	for _, cl := range []*client{a, b} {
		if html := cl.get("/r/" + code).body; !strings.Contains(html, `class="alert alert-out_of_turn"`) {
			t.Fatalf("el aviso de castigo desaparecio tras la jugada siguiente")
		}
	}
	fc.Advance(6 * time.Second)
	if html := b.get("/r/" + code).body; strings.Contains(html, `class="alert`) {
		t.Fatalf("el aviso sigue pasados 6 s")
	}
}

func TestBuildTableTieAndClassic(t *testing.T) {
	g := &engine.Game{
		Players: []engine.Player{
			{Seat: 0, Name: "Ana", Hand: []engine.Card{{ID: 1, Kind: engine.KindNumber, Color: engine.Red, Number: 3}}},
			{Seat: 1, Name: "Beto", Hand: []engine.Card{{ID: 2, Kind: engine.KindNumber, Color: engine.Blue, Number: 3}}},
			{Seat: 2, Name: "Caro", Hand: make([]engine.Card, 5)},
		},
		Discard:      []engine.Card{{ID: 9, Kind: engine.KindNumber, Color: engine.Green, Number: 1}},
		CurrentColor: engine.Green,
		Direction:    1,
		Phase:        engine.PhaseFinished,
		RouletteSeat: engine.NoSeat,
		Winner:       0,
		Winners:      []int{0, 1},
		EndReason:    engine.EndTimeUp,
		Mode:         engine.ModeClassic,
		Clock:        engine.Clock{Enabled: true, RemainingMs: 0, RefMs: 5000},
	}
	tb, err := buildTable("ABCDE", 3, g, 1, false, nil, 9000)
	if err != nil {
		t.Fatal(err)
	}
	if !tb.IWon || tb.WinnerName != "Ana y Beto" || len(tb.WinnerNames) != 2 || tb.EndReason != "time_up" ||
		tb.MercyLimit != 0 || tb.Mode != "classic" || !tb.TimerEnabled || tb.ClockText != "00:00" || !tb.ClockLow {
		t.Fatalf("vista: %+v", tb)
	}
	tb, _ = buildTable("ABCDE", 3, g, 2, false, nil, 9000)
	if tb.IWon || tb.Opponents[0].IsWinner != true || tb.Opponents[1].IsWinner != true {
		t.Fatalf("vista de Caro: %+v", tb.Opponents)
	}
}

// TestClockWatcherGoroutine comprueba que el vigilante automatico termina la
// partida por tiempo y avisa por SSE (sin llamadas directas).
func TestClockWatcherGoroutine(t *testing.T) {
	fc := newFakeClock()
	e := newEnvOpts(t, Options{Now: fc.Now, ClockInterval: 20 * time.Millisecond})
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "timer": {"5"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.ts.URL+"/r/"+code+"/events", nil)
	res, err := b.c.Do(req)
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	defer res.Body.Close()
	br := bufio.NewReader(res.Body)
	readEvent(t, br)

	fc.Advance(6 * time.Minute)
	for {
		_, data := readEvent(t, br)
		if html := strings.Join(data, "\n"); strings.Contains(html, `data-end="time_up"`) {
			break
		}
	}
	if _, _, g := e.state(code); g.EndReason != engine.EndTimeUp {
		t.Fatalf("razon %q", g.EndReason)
	}
}
