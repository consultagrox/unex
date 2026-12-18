package web

import (
	"bufio"
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

// ---------- v5: tiempo por turno ----------

func TestTurnTimerConfigForm(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	html := a.get("/").body
	for _, want := range []string{`name="turn"`, `value="30" checked`, `value="0"`, `value="60"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("home sin %q", want)
		}
	}
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "turn": {"15"}})
	if got := e.room(code).Config.TurnTimerSeconds; got != 15 {
		t.Fatalf("turno %d", got)
	}
	expectBoard(t, a.post("/r/"+code+"/config", url.Values{"turn": {"60"}}))
	if got := e.room(code).Config.TurnTimerSeconds; got != 60 {
		t.Fatalf("turno tras config %d", got)
	}
	r := a.post("/r/"+code+"/config", url.Values{"turn": {"45"}})
	if r.status != http.StatusBadRequest {
		t.Fatalf("turno 45: status %d", r.status)
	}
	if got := e.room(code).Config.TurnTimerSeconds; got != 60 {
		t.Fatalf("config invalida cambio el turno a %d", got)
	}
}

func TestTurnTimeoutByWatcher(t *testing.T) {
	e, fc := newFakeEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"classic"}, "timer": {"0"}})
	b.join("Bob", code)
	r := a.post("/r/"+code+"/start", nil)
	expectBoard(t, r)
	if !strings.Contains(r.body, `data-turn-deadline="`) || !strings.Contains(r.body, `data-turn-ms="30000"`) {
		t.Fatalf("board sin temporizador de turno")
	}
	_, _, g := e.state(code)
	actor := g.Actor()
	before := len(g.Players[actor].Hand)

	// A los 20 s no vence.
	fc.Advance(20 * time.Second)
	if n := e.srv.checkClocks(context.Background()); n != 0 {
		t.Fatalf("vencio antes de tiempo (%d)", n)
	}
	// A los 30 s vence: +1 carta y el turno pasa.
	fc.Advance(10 * time.Second)
	if n := e.srv.checkClocks(context.Background()); n != 1 {
		t.Fatalf("el vigilante cambio %d partidas", n)
	}
	_, _, g = e.state(code)
	if len(g.Players[actor].Hand) != before+engine.TurnTimeoutPenal || g.Actor() == actor {
		t.Fatalf("mano %d (antes %d), actor %d (antes %d)", len(g.Players[actor].Hand), before, g.Actor(), actor)
	}
	if g.TurnDeadlineMs != fc.ms()+30000 {
		t.Fatalf("plazo nuevo %d, se esperaba %d", g.TurnDeadlineMs, fc.ms()+30000)
	}
	// (El aviso destacado usa la hora real de los eventos; con reloj falso
	// solo se ve en el historial.)
	if html := a.get("/r/" + code).body; !strings.Contains(html, "se quedo sin tiempo") {
		t.Fatalf("falta el turno vencido en el historial")
	}
	if n := e.srv.checkClocks(context.Background()); n != 0 {
		t.Fatalf("segunda pasada cambio %d", n)
	}

	// Una accion despues del plazo no se aplica: primero vence el turno.
	fc.Advance(31 * time.Second)
	cur := a
	if g.Actor() == 1 {
		cur = b
	}
	r = cur.post("/r/"+code+"/draw", nil)
	if !strings.Contains(r.body, "Se acabo el tiempo del turno") {
		t.Fatalf("accion tardia: %q", r.body)
	}
	_, _, g2 := e.state(code)
	if g2.Actor() == g.Actor() {
		t.Fatalf("el turno no paso tras la accion tardia")
	}
}

func TestTurnTimeoutAlert(t *testing.T) {
	events := []store.GameEvent{{Seq: 3, Type: string(engine.EvTurnTimeout), Text: "Ana se quedo sin tiempo", CreatedAt: time.UnixMilli(10_000)}}
	if text, kind := alertFrom(events, "", 12_000); kind != "turn_timeout" || text != "Ana se quedo sin tiempo" {
		t.Fatalf("alerta %q %q", text, kind)
	}
	if _, kind := alertFrom(events, "", 16_000); kind != "" {
		t.Fatalf("alerta vencida %q", kind)
	}
}

func TestTurnTimeoutPassesToBot(t *testing.T) {
	e, fc := newFakeEnv(t)
	a := e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"classic"}, "timer": {"0"}, "turn": {"15"}})
	expectBoard(t, a.post("/r/"+code+"/bots", nil))
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	// Alice (asiento 0) no juega: vence y le toca al bot, que juega solo.
	fc.Advance(16 * time.Second)
	if n := e.srv.checkClocks(context.Background()); n != 1 {
		t.Fatalf("vigilante: %d", n)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, _, g := e.state(code)
		if g.Actor() == 0 || g.Phase == engine.PhaseFinished {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("el bot no jugo tras el turno vencido (actor %d fase %s)", g.Actor(), g.Phase)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// ---------- v5: chat ----------

func TestSanitizeChat(t *testing.T) {
	cases := map[string]string{
		"  hola   mundo  ":      "hola mundo",
		"linea1\r\nlinea2\tfin": "linea1 linea2 fin",
		"gg \U0001F602":         "gg \U0001F602",
		"a\u202Eb":              "ab",
		"x\xffy":                "xy",
	}
	for in, want := range cases {
		got, err := sanitizeChat(in)
		if err != nil || got != want {
			t.Errorf("sanitizeChat(%q) = %q %v, quiero %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   \n ", strings.Repeat("\u00e9", store.MaxChatText+1)} {
		if _, err := sanitizeChat(bad); err == nil {
			t.Errorf("sanitizeChat(%q) deberia fallar", bad)
		}
	}
	if !emojiOnly("\U0001F602\U0001F525") || !emojiOnly("\u2764\uFE0F") || emojiOnly("gg \U0001F602") || emojiOnly(strings.Repeat("\U0001F602", 9)) {
		t.Error("emojiOnly no clasifica bien")
	}
}

func TestChatLimiter(t *testing.T) {
	l := newChatLimiter()
	t0 := time.Unix(1000, 0)
	for i := 0; i < chatBurst; i++ {
		if !l.allow(1, t0) {
			t.Fatalf("mensaje %d rechazado dentro del cupo", i)
		}
	}
	if l.allow(1, t0) {
		t.Fatal("se paso del cupo")
	}
	if !l.allow(2, t0) {
		t.Fatal("el cupo debe ser por jugador")
	}
	if l.allow(1, t0.Add(chatRefill/2)) || !l.allow(1, t0.Add(chatRefill)) {
		t.Fatal("no recupera un mensaje por chatRefill")
	}
}

func TestChatEndpointAndSSE(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.newClient(), e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	p := "/r/" + code + "/chat"

	// La pagina de la sala trae el panel de chat, el selector y los botones de sonido.
	html := a.get("/r/" + code).body
	for _, want := range []string{`id="chat-list"`, `sse-swap="chat"`, `hx-post="` + p + `"`, `data-emoji="`, `data-sound="music"`, `data-sound="sfx"`, `sse-connect="/r/` + code + `/events"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("sala sin %q", want)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.ts.URL+"/r/"+code+"/events", nil)
	res, err := b.c.Do(req)
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	defer res.Body.Close()
	br := bufio.NewReader(res.Body)
	if ev, _ := readEvent(t, br); ev != "board" {
		t.Fatalf("primer evento %q", ev)
	}
	if ev, _ := readEvent(t, br); ev != "chat" {
		t.Fatalf("segundo evento %q", ev)
	}

	// Enviar: 204 y llega a Bob por SSE, escapado y marcado como ajeno.
	r := a.post(p, url.Values{"text": {"hola <b>bob</b> \U0001F602"}})
	if r.status != http.StatusNoContent || r.body != "" {
		t.Fatalf("enviar: %d %q", r.status, r.body)
	}
	ev, data := readEvent(t, br)
	body := strings.Join(data, "\n")
	if ev != "chat" || !strings.Contains(body, "hola &lt;b&gt;bob&lt;/b&gt; \U0001F602") || strings.Contains(body, "is-me") || !strings.Contains(body, ">Alice<") {
		t.Fatalf("chat por sse: %q %q", ev, body)
	}

	// Validaciones y limites.
	expectFlash(t, a.post(p, url.Values{"text": {"   "}}), "Escribe un mensaje")
	expectFlash(t, a.post(p, url.Values{"text": {strings.Repeat("x", 201)}}), "demasiado largo")
	if r := c.post(p, url.Values{"text": {"intruso"}}); r.status != http.StatusForbidden {
		t.Fatalf("no miembro: %d", r.status)
	}
	// Bob ve su propio mensaje marcado.
	if r := b.post(p, url.Values{"text": {"\U0001F525\U0001F525"}}); r.status != http.StatusNoContent {
		t.Fatalf("enviar bob: %d %q", r.status, r.body)
	}
	ev, data = readEvent(t, br)
	body = strings.Join(data, "\n")
	if ev != "chat" || !strings.Contains(body, "is-me") || !strings.Contains(body, "is-emoji") || strings.Contains(body, "hola") {
		t.Fatalf("mensaje propio: %q %q", ev, body)
	}
	cancel()

	// Una conexion nueva recibe el historial completo.
	room := e.room(code)
	msgs, err := e.st.ListChatMessages(context.Background(), room.ID, 0, 50)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("historial: %v %d", err, len(msgs))
	}
}
