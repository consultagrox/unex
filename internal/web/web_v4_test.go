package web

import (
	"avalancha/internal/view"
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

// ---------- v4: reglas opcionales 7 intercambia / 0 rota ----------

const (
	badge7 = `<span class="badge badge-rule"`
	txt7   = `>7 intercambia</span>`
	txt0   = `>0 rota</span>`
)

// expectRules verifica las reglas guardadas en la sala.
func expectRules(t *testing.T, e *env, code string, r7, r0 bool) {
	t.Helper()
	cfg := e.room(code).Config
	if cfg.Rule7Swap != r7 || cfg.Rule0Rotate != r0 {
		t.Fatalf("reglas de la sala 7=%v 0=%v, quiero 7=%v 0=%v", cfg.Rule7Swap, cfg.Rule0Rotate, r7, r0)
	}
}

// expectBadges verifica la presencia de los badges de reglas en el HTML.
func expectBadges(t *testing.T, who, html string, r7, r0 bool) {
	t.Helper()
	if got := strings.Contains(html, txt7); got != r7 {
		t.Fatalf("%s: badge 7 presente=%v, quiero %v", who, got, r7)
	}
	if got := strings.Contains(html, txt0); got != r0 {
		t.Fatalf("%s: badge 0 presente=%v, quiero %v", who, got, r0)
	}
	if (r7 || r0) && !strings.Contains(html, badge7) {
		t.Fatalf("%s: badge sin clase badge-rule", who)
	}
}

func TestHomeRuleFields(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	html := a.get("/").body
	for _, want := range []string{
		`name="rule7" value="1"`, `name="rule0" value="1"`, `name="rules_present" value="1"`,
		`for="cfg-rule7"`, `for="cfg-rule0"`, "7 intercambia mano", "0 rota manos", "Mazo de 176",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("home sin %q", want)
		}
	}
	// Defaults apagados: sin checked.
	for _, bad := range []string{`name="rule7" value="1" checked`, `name="rule0" value="1" checked`, "7 intercambia, 0 rota", "Mazo de 164"} {
		if strings.Contains(html, bad) {
			t.Fatalf("home contiene %q", bad)
		}
	}
}

func TestCreateRoomRules(t *testing.T) {
	e := newEnv(t)

	// Sin campos: defaults false; el lobby sin badges y el formulario sin checked.
	a := e.newClient()
	code := a.createRoom("Alice")
	expectRules(t, e, code, false, false)
	if got, want := e.room(code).Config, store.DefaultRoomConfig(); got != want {
		t.Fatalf("config %+v, quiero %+v", got, want)
	}
	html := a.get("/r/" + code).body
	expectBadges(t, "lobby sin reglas", html, false, false)
	if strings.Contains(html, `name="rule7" value="1" checked`) || strings.Contains(html, `name="rule0" value="1" checked`) {
		t.Fatalf("formulario del lobby con reglas marcadas por defecto")
	}
	// Formulario completo sin checkboxes: apagadas.
	b := e.newClient()
	code = b.createRoomWith(url.Values{"name": {"Bob"}, "rules_present": {"1"}})
	expectRules(t, e, code, false, false)

	// Ambas.
	c := e.newClient()
	code = c.createRoomWith(url.Values{"name": {"Caro"}, "rule7": {"1"}, "rule0": {"1"}, "rules_present": {"1"}})
	expectRules(t, e, code, true, true)
	html = c.get("/r/" + code).body
	for _, want := range []string{`name="rule7" value="1" checked`, `name="rule0" value="1" checked`, "Regla 7 intercambia mano", "Regla 0 rota manos"} {
		if !strings.Contains(html, want) {
			t.Fatalf("lobby sin %q", want)
		}
	}
	// El invitado ve el resumen con ambos badges.
	g := e.newClient()
	g.join("Gabi", code)
	expectBadges(t, "resumen con ambas", g.get("/r/"+code).body, true, true)

	// Solo una (y en modo classic: son interruptores de sala).
	d := e.newClient()
	code = d.createRoomWith(url.Values{"name": {"Dani"}, "mode": {"classic"}, "rule0": {"1"}, "rules_present": {"1"}})
	expectRules(t, e, code, false, true)
	h := e.newClient()
	h.join("Hugo", code)
	expectBadges(t, "resumen solo 0", h.get("/r/"+code).body, false, true)

	// Invalidas: flash con htmx, 400 sin htmx; no se crea sala.
	for _, form := range []url.Values{
		{"name": {"Eva"}, "rule7": {"yes"}},
		{"name": {"Eva"}, "rule0": {"on"}, "rules_present": {"1"}},
		{"name": {"Eva"}, "rule7": {""}},
		{"name": {"Eva"}, "rules_present": {"0"}},
	} {
		r := a.post("/rooms", form)
		if r.header.Get("HX-Location") != "" {
			t.Fatalf("reglas invalidas aceptadas: %v", form)
		}
		expectFlash(t, r, "las reglas 7 y 0")
		r = a.do("POST", "/rooms", form, nil)
		if r.status != http.StatusBadRequest || !strings.Contains(r.body, "las reglas 7 y 0") {
			t.Fatalf("reglas invalidas sin htmx %v: status %d", form, r.status)
		}
	}
}

func TestConfigRulesEndpoint(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	p := "/r/" + code + "/config"

	// Host activa ambas.
	r := a.post(p, url.Values{"rule7": {"1"}, "rule0": {"1"}, "rules_present": {"1"}})
	expectBoard(t, r)
	expectRules(t, e, code, true, true)
	if !strings.Contains(r.body, `name="rule7" value="1" checked`) || !strings.Contains(r.body, `name="rule0" value="1" checked`) {
		t.Fatalf("board del host sin los checkbox marcados")
	}
	// Sin rules_present ni campos: se conservan.
	expectBoard(t, a.post(p, url.Values{"timer": {"10"}}))
	expectRules(t, e, code, true, true)
	// Con rules_present y solo rule7: 0 se apaga.
	expectBoard(t, a.post(p, url.Values{"rule7": {"1"}, "rules_present": {"1"}}))
	expectRules(t, e, code, true, false)
	expectBadges(t, "invitado tras cambio", b.get("/r/"+code).body, true, false)

	// No anfitrion: 403 y sin cambios.
	r = b.post(p, url.Values{"rules_present": {"1"}})
	if r.status != http.StatusForbidden {
		t.Fatalf("no anfitrion: status %d", r.status)
	}
	expectFlash(t, r, "Solo el anfitrion")
	expectRules(t, e, code, true, false)

	// Invalido: 400 y sin cambios.
	for _, form := range []url.Values{
		{"rule7": {"2"}, "rules_present": {"1"}},
		{"rule0": {"true"}},
		{"rules_present": {"yes"}},
	} {
		r = a.post(p, form)
		if r.status != http.StatusBadRequest {
			t.Fatalf("reglas invalidas %v: status %d", form, r.status)
		}
		expectFlash(t, r, "Configuracion de sala invalida")
		expectRules(t, e, code, true, false)
	}

	// Al iniciar, el estado del juego lleva House con las reglas y la mesa
	// muestra solo el badge activo.
	r = a.post("/r/"+code+"/start", nil)
	expectBoard(t, r)
	_, _, g := e.state(code)
	if g.House == nil || !g.House.Rule7Swap || g.House.Rule0Rotate {
		t.Fatalf("House %+v, quiero 7=true 0=false", g.House)
	}
	if !g.Rule7Active() || g.Rule0Active() {
		t.Fatalf("reglas activas 7=%v 0=%v", g.Rule7Active(), g.Rule0Active())
	}
	expectBadges(t, "mesa host", r.body, true, false)
	expectBadges(t, "mesa invitado", b.get("/r/"+code).body, true, false)
}

func TestTableRuleBadges(t *testing.T) {
	cases := []struct {
		name   string
		mode   string
		r7, r0 bool
	}{
		{"ninguna", "no_mercy", false, false},
		{"solo7", "classic", true, false},
		{"solo0", "no_mercy", false, true},
		{"ambas", "classic", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			a, b := e.newClient(), e.newClient()
			form := url.Values{"name": {"Alice"}, "mode": {tc.mode}, "timer": {"0"}, "rules_present": {"1"}}
			if tc.r7 {
				form.Set("rule7", "1")
			}
			if tc.r0 {
				form.Set("rule0", "1")
			}
			code := a.createRoomWith(form)
			b.join("Bob", code)
			r := a.post("/r/"+code+"/start", nil)
			expectBoard(t, r)
			expectBadges(t, "mesa", r.body, tc.r7, tc.r0)
			_, _, g := e.state(code)
			if g.House == nil || g.House.Rule7Swap != tc.r7 || g.House.Rule0Rotate != tc.r0 {
				t.Fatalf("House %+v", g.House)
			}
		})
	}
}

// Una partida guardada antes de v4 (House nil) muestra la verdad del motor:
// en no_mercy 7 y 0 activos aunque la sala no los tenga.
func TestTableRuleBadgesLegacy(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"no_mercy"}, "timer": {"0"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	expectBadges(t, "mesa v4", a.get("/r/"+code).body, false, false)
	e.mutate(code, func(g *engine.Game) { g.House = nil })
	expectBadges(t, "mesa legado", a.get("/r/"+code).body, true, true)
}

// La revancha usa las reglas vigentes de la sala (cambiadas tras terminar).
func TestRematchUsesRules(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"classic"}, "timer": {"5"}, "rule7": {"1"}, "rules_present": {"1"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	if _, _, g := e.state(code); g.House == nil || !g.House.Rule7Swap || g.House.Rule0Rotate {
		t.Fatalf("primera partida House %+v", g.House)
	}
	fc.Advance(5*time.Minute + time.Second)
	if n := e.srv.checkClocks(context.Background()); n != 1 {
		t.Fatalf("el vigilante termino %d partidas", n)
	}
	// Con la partida terminada el anfitrion cambia las reglas.
	expectBoard(t, a.post("/r/"+code+"/config", url.Values{"rule0": {"1"}, "rules_present": {"1"}}))
	expectRules(t, e, code, false, true)
	expectBoard(t, a.post("/r/"+code+"/rematch", nil))
	r := b.post("/r/"+code+"/rematch", nil) // aceptan los dos: empieza
	expectBoard(t, r)
	_, _, g := e.state(code)
	if g.Phase == engine.PhaseFinished || g.House == nil || g.House.Rule7Swap || !g.House.Rule0Rotate {
		t.Fatalf("revancha fase %s House %+v", g.Phase, g.House)
	}
	expectBadges(t, "mesa revancha", r.body, false, true)
}

// La revancha es una votacion: empieza cuando aceptan todos los humanos
// (los bots aceptan solos); cualquiera vota, y un voto se puede retirar.
func TestRematchVote(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "timer": {"5"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/bots", nil))
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	fc.Advance(5*time.Minute + time.Second)
	if n := e.srv.checkClocks(context.Background()); n != 1 {
		t.Fatalf("el vigilante termino %d partidas", n)
	}
	p := "/r/" + code

	// Al terminar: el bot ya acepto, faltan Alice y Bob. Bob (no anfitrion)
	// tambien puede votar.
	if h := b.get(p).body; !strings.Contains(h, `data-rematch="1/3"`) || !strings.Contains(h, `hx-post="`+p+`/rematch"`) {
		t.Fatalf("Bob no ve la votacion 1/3: %q", h)
	}
	r := b.post(p+"/rematch", nil)
	expectBoard(t, r)
	if !strings.Contains(r.body, `data-rematch="2/3"`) || !strings.Contains(r.body, "Falta Alice") {
		t.Fatalf("tras votar Bob: %q", r.body)
	}
	if room, _, g := e.state(code); room.Status != store.RoomFinished || g.Phase != engine.PhaseFinished {
		t.Fatalf("empezo sin el voto de Alice: sala %s", room.Status)
	}
	// Bob se arrepiente y vuelve a aceptar.
	if r = b.post(p+"/rematch", url.Values{"vote": {"no"}}); !strings.Contains(r.body, `data-rematch="1/3"`) {
		t.Fatalf("retirar voto: %q", r.body)
	}
	expectBoard(t, b.post(p+"/rematch", nil))
	// Alice ve quien acepto y acepta: empieza con los tres.
	if h := a.get(p).body; !strings.Contains(h, `data-rematch="2/3"`) {
		t.Fatalf("Alice no ve el voto de Bob")
	}
	r = a.post(p+"/rematch", nil)
	expectBoard(t, r)
	room, game, g := e.state(code)
	if room.Status != store.RoomPlaying || game.Status != store.GamePlaying || len(g.Players) != 3 || len(g.Rematch) != 0 {
		t.Fatalf("revancha: sala %s partida %s jugadores %d votos %v", room.Status, game.Status, len(g.Players), g.Rematch)
	}
	// En juego no se vota.
	expectFlash(t, a.post(p+"/rematch", nil), "aun no termino")
}

// Si el anfitrion cambia las reglas despues de terminar, los votos se
// reinician: cada uno acepta las reglas nuevas.
func TestRematchVotesResetOnConfig(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "timer": {"5"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	fc.Advance(5*time.Minute + time.Second)
	e.srv.checkClocks(context.Background())
	expectBoard(t, b.post("/r/"+code+"/rematch", nil))
	expectBoard(t, a.post("/r/"+code+"/config", url.Values{"mode": {"classic"}}))
	if _, _, g := e.state(code); g.RematchVoted(1) {
		t.Fatal("el voto de Bob siguio en pie tras cambiar las reglas")
	}
	if h := b.get("/r/" + code).body; !strings.Contains(h, `data-rematch="0/2"`) {
		t.Fatalf("Bob no ve la votacion reiniciada")
	}
}

// Al vencer el plazo de la votacion empieza la revancha solo con quienes
// aceptaron (y los bots): el resto sale de la sala. Si sale el anfitrion,
// lo hereda el primer humano que queda.
func TestRematchDeadlineKeepsVoters(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "timer": {"5"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/bots", nil))
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	fc.Advance(5*time.Minute + time.Second)
	e.srv.checkClocks(context.Background())
	p := "/r/" + code
	ctx := context.Background()
	room, _, _ := e.state(code)
	players, _ := e.st.ListPlayers(ctx, room.ID)
	alice, bob := players[0], players[1]

	r := b.post(p+"/rematch", nil)
	expectBoard(t, r)
	if !strings.Contains(r.body, `data-rematch-left="10000"`) {
		t.Fatalf("falta la cuenta atras de 10 s: %q", r.body)
	}
	fc.Advance(9 * time.Second)
	if n := e.srv.checkRematches(ctx); n != 0 {
		t.Fatalf("la revancha empezo antes del plazo")
	}
	fc.Advance(time.Second)
	if n := e.srv.checkRematches(ctx); n != 1 {
		t.Fatalf("el vigilante arranco %d revanchas, quiero 1", n)
	}
	room, game, g := e.state(code)
	if room.Status != store.RoomPlaying || game.Status != store.GamePlaying || len(g.Players) != 2 ||
		g.Players[0].Name != "Bob" || !g.Players[1].IsBot {
		t.Fatalf("revancha: sala %s jugadores %+v", room.Status, g.Players)
	}
	if room.HostPlayerID != bob.ID {
		t.Fatalf("anfitrion %d, quiero Bob", room.HostPlayerID)
	}

	// La conexion en vivo guarda al jugador de cuando se conecto: Alice
	// (fuera) ve el aviso; Bob (asiento 1 -> 0) ve SU mano, no la del bot.
	sn, err := e.srv.loadSnap(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	if bd, err := e.srv.boardFrom(sn, alice); err != nil || !bd.Left {
		t.Fatalf("Alice deberia ver que quedo fuera: %+v %v", bd, err)
	}
	bd, err := e.srv.boardFrom(sn, bob)
	if err != nil || bd.Left || bd.Table == nil || bd.Table.Me.Name != "Bob" {
		t.Fatalf("Bob con asiento viejo: %+v %v", bd.Table, err)
	}
	html, _ := e.srv.render("board", view.Board{RoomCode: code, Left: true})
	if !strings.Contains(string(html), "sin ti") || !strings.Contains(string(html), `hx-target="#app"`) {
		t.Fatalf("aviso de quedar fuera: %q", html)
	}
	// Alice ya no es de la sala.
	expectFlash(t, a.post(p+"/rematch", nil), "No formas parte")
}

// Si al vencer el plazo no hay dos jugadores que aceptaron, no hay revancha:
// la votacion se reinicia y nadie sale.
func TestRematchDeadlineTooFew(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "timer": {"5"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	fc.Advance(5*time.Minute + time.Second)
	e.srv.checkClocks(context.Background())
	expectBoard(t, b.post("/r/"+code+"/rematch", nil))
	fc.Advance(10 * time.Second)
	if n := e.srv.checkRematches(context.Background()); n != 1 {
		t.Fatalf("el vigilante cambio %d salas, quiero 1 (votacion reiniciada)", n)
	}
	room, _, g := e.state(code)
	players, _ := e.st.ListPlayers(context.Background(), room.ID)
	if room.Status != store.RoomFinished || len(players) != 2 || g.RematchVoted(1) || g.RematchUntilMs != 0 {
		t.Fatalf("sala %s jugadores %d votos %v plazo %d", room.Status, len(players), g.Rematch, g.RematchUntilMs)
	}
	if h := b.get("/r/" + code).body; !strings.Contains(h, "nadie mas acepto") {
		t.Fatalf("Bob no ve por que no hubo revancha")
	}
}
