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
	"avalancha/internal/view"
	assets "avalancha/web"
)

// ---------- v6: ayuda y texto de las cartas ----------

func TestHelpDialogRendered(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	home := a.get("/").body
	for _, want := range []string{`id="help-dlg"`, `data-dlg-open="help-dlg"`, `/static/help.js`} {
		if !strings.Contains(home, want) {
			t.Fatalf("home sin %q", want)
		}
	}
	code := a.createRoom("Alice")
	room := a.get("/r/" + code).body
	for _, want := range []string{`id="help-dlg"`, `id="avatar-dlg"`, `id="card-tip"`, `data-modes="no_mercy"`, `data-modes="classic"`, `data-modes="house"`, "Comodin ruleta de color", "Tira un color"} {
		if !strings.Contains(room, want) {
			t.Fatalf("sala sin %q", want)
		}
	}
	// Cada tipo de carta del juego tiene su entrada en la ayuda.
	kinds := map[string]bool{}
	for _, h := range helpData.Cards {
		kinds[h.Card.Kind] = true
		if h.Text == "" || h.ModeTag == "" {
			t.Fatalf("entrada incompleta: %+v", h)
		}
	}
	for _, d := range []engine.Mode{engine.ModeClassic, engine.ModeNoMercy} {
		for _, c := range engine.NewDeck(d) {
			if !kinds[string(c.Kind)] {
				t.Fatalf("la ayuda no explica %s", c.Kind)
			}
		}
	}
}

// tipGame arma una partida de 3 en PhasePlay con el turno en el asiento 0.
func tipGame(hand ...engine.Card) *engine.Game {
	return &engine.Game{
		Players: []engine.Player{
			{Seat: 0, Name: "Ana", Hand: hand},
			{Seat: 1, Name: "Beto", Hand: make([]engine.Card, 5)},
			{Seat: 2, Name: "Cami", Hand: make([]engine.Card, 5)},
		},
		Discard:      []engine.Card{{ID: 99, Kind: engine.KindNumber, Color: engine.Red, Number: 3}},
		CurrentColor: engine.Red,
		Direction:    1,
		House:        &engine.HouseRules{},
		Phase:        engine.PhasePlay,
		RouletteSeat: engine.NoSeat,
		Winner:       engine.NoSeat,
	}
}

func TestCardTips(t *testing.T) {
	skip := engine.Card{ID: 1, Kind: engine.KindSkip, Color: engine.Red}
	rev := engine.Card{ID: 2, Kind: engine.KindReverse, Color: engine.Red}
	d2 := engine.Card{ID: 3, Kind: engine.KindDraw2, Color: engine.Red}
	blue := engine.Card{ID: 4, Kind: engine.KindNumber, Color: engine.Blue, Number: 8}
	d10 := engine.Card{ID: 5, Kind: engine.KindDraw10}
	disc := engine.Card{ID: 6, Kind: engine.KindDiscardAll, Color: engine.Red}
	red7 := engine.Card{ID: 7, Kind: engine.KindNumber, Color: engine.Red, Number: 7}
	roul := engine.Card{ID: 8, Kind: engine.KindColorRoulette}
	rd8 := engine.Card{ID: 9, Kind: engine.KindReverseDraw8}

	g := tipGame(skip, rev, d2, blue, d10, disc, red7, roul, rd8)
	cases := []struct {
		c    engine.Card
		want string
	}{
		{skip, "Beto pierde el turno; despues juega Cami."},
		{rev, "ahora juega Cami en lugar de Beto"},
		{d2, "Beto toma 2 cartas"},
		{d10, "Eliges color. Beto toma 10"},
		{disc, "Tiras ademas 4 cartas Rojo de tu mano (te quedan 4)"},
		{red7, "Sin efecto especial. Luego juega Beto."},
		{roul, "Beto elige un color"},
		{rd8, "se invierte el sentido. Cami toma 8"},
	}
	for _, tc := range cases {
		got := cardTip(g, 0, tc.c, true)
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q no contiene %q", tc.c.Kind, got, tc.want)
		}
	}
	if got := cardTip(g, 0, blue, false); !strings.Contains(got, "No coincide con el color Rojo ni con el 3.") {
		t.Errorf("bloqueada: %q", got)
	}

	// Regla 7 activa y acumulado pendiente.
	g.House = &engine.HouseRules{Rule7Swap: true}
	if got := cardTip(g, 0, red7, true); !strings.Contains(got, "cambias tu mano") {
		t.Errorf("regla 7: %q", got)
	}
	g.PendingDraw, g.StackMin = 4, 4
	if got := cardTip(g, 0, d10, true); !strings.Contains(got, "sube a +14") {
		t.Errorf("apilar: %q", got)
	}
	if got := cardTip(g, 0, d2, false); !strings.Contains(got, "apilar +4 o mas") {
		t.Errorf("bloqueada por acumulado: %q", got)
	}

	// Ultima carta y aviso de ULTIMA.
	g = tipGame(skip)
	if got := cardTip(g, 0, skip, true); !strings.Contains(got, "ganas la partida") {
		t.Errorf("ultima: %q", got)
	}
	g = tipGame(skip, blue)
	if got := cardTip(g, 0, skip, true); !strings.Contains(got, "canta ULTIMA") {
		t.Errorf("penultima: %q", got)
	}
	// Con 2 jugadores el salto y la reversa te devuelven el turno.
	g = tipGame(skip, rev, blue)
	g.Players = g.Players[:2]
	if got := cardTip(g, 0, skip, true); !strings.Contains(got, "vuelves a jugar") {
		t.Errorf("salto con 2: %q", got)
	}
	if got := cardTip(g, 0, rev, true); !strings.Contains(got, "vuelves a jugar") {
		t.Errorf("reversa con 2: %q", got)
	}
}

func TestTipsOnlyOnMyTurn(t *testing.T) {
	g := tipGame(engine.Card{ID: 1, Kind: engine.KindSkip, Color: engine.Red}, engine.Card{ID: 2, Kind: engine.KindNumber, Color: engine.Blue, Number: 8})
	tb, err := buildTable("ABCDE", 1, g, 0, true, nil, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range tb.Hand {
		if c.Tip == "" {
			t.Fatalf("sin texto en mi turno: %+v", c)
		}
	}
	g.Players[1].Hand = []engine.Card{{ID: 3, Kind: engine.KindSkip, Color: engine.Red}}
	tb, _ = buildTable("ABCDE", 1, g, 1, false, nil, 1000)
	for _, c := range tb.Hand {
		if c.Tip != "" {
			t.Fatalf("texto fuera de turno: %+v", c)
		}
	}
}

func TestBoardHasTips(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoomWith(url.Values{"name": {"Alice"}, "mode": {"classic"}})
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	_, _, g := e.state(code)
	actor, other := a, b
	if g.Actor() == 1 {
		actor, other = b, a
	}
	if body := actor.get("/r/" + code).body; !strings.Contains(body, `data-tip="`) || !strings.Contains(body, `aria-description="`) {
		t.Fatalf("mano del actor sin data-tip")
	}
	if body := other.get("/r/" + code).body; strings.Contains(body, `data-tip="`) {
		t.Fatalf("mano fuera de turno con data-tip")
	}
}

// ---------- v6: avatares ----------

func TestParseAvatar(t *testing.T) {
	for _, ok := range [][2]string{{"", ""}, {"fox", ""}, {"", "teal"}, {"snowman", "slate"}} {
		if _, _, err := parseAvatar(ok[0], ok[1]); err != nil {
			t.Fatalf("%v rechazado", ok)
		}
	}
	for _, bad := range [][2]string{{"zorro", ""}, {"", "#fff"}, {"fox", "teal\""}, {"<b>", ""}} {
		if _, _, err := parseAvatar(bad[0], bad[1]); err == nil {
			t.Fatalf("%v aceptado", bad)
		}
	}
	if av := viewAvatar("ghost-key", "nope"); av != (view.Avatar{}) {
		t.Fatalf("claves desconocidas: %+v", av)
	}
	if av := viewAvatar("fox", "teal"); av.Icon != "\U0001F98A" || av.Color != "teal" {
		t.Fatalf("fox/teal: %+v", av)
	}
}

func TestAvatarDrawings(t *testing.T) {
	sprite, err := assets.FS.ReadFile("static/avatars.svg")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range avatarIcons {
		if viewAvatar(a.key, "").Key != a.key || strings.Count(string(sprite), `id="`+a.key+`"`) != 1 {
			t.Errorf("dibujo ausente o duplicado: %s", a.key)
		}
	}
}

func TestBullAvatar(t *testing.T) {
	e := newEnv(t)
	a := e.newClient()
	code := a.createRoom("Alice")
	r := a.post("/r/"+code+"/avatar", url.Values{"icon": {"bull"}, "color": {"teal"}})
	if r.status != http.StatusNoContent {
		t.Fatalf("avatar: status %d", r.status)
	}
	page := a.get("/r/" + code).body
	for _, want := range []string{`title="Toro"`, `class="av-choice">Toro<`, `avc-teal`, `#bull"`} {
		if !strings.Contains(page, want) {
			t.Errorf("falta %s en el perfil", want)
		}
	}
}

func TestAvatarEndpoint(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)

	r := a.post("/r/"+code+"/avatar", url.Values{"icon": {"fox"}, "color": {"teal"}})
	if r.status != http.StatusNoContent {
		t.Fatalf("avatar: status %d body %q", r.status, r.body)
	}
	if !strings.Contains(r.header.Get("Set-Cookie"), avatarCookie+"=fox.teal") {
		t.Fatalf("sin cookie de avatar: %q", r.header.Get("Set-Cookie"))
	}
	r = a.post("/r/"+code+"/avatar", url.Values{"icon": {"zorro"}})
	expectFlash(t, r, "Avatar invalido")

	// Bob ve el avatar de Alice en la sala de espera.
	lobby := b.get("/r/" + code).body
	if !strings.Contains(lobby, "avc-teal") || !strings.Contains(lobby, "\U0001F98A") {
		t.Fatalf("lobby sin el avatar de Alice")
	}
	// Y en la mesa.
	expectBoard(t, a.post("/r/"+code+"/start", nil))
	tbl := b.get("/r/" + code).body
	if !strings.Contains(tbl, `seat-av av-0 avc-teal`) {
		t.Fatalf("mesa sin el avatar de Alice")
	}
	// El selector de Alice marca su eleccion.
	page := a.get("/r/" + code).body
	if !strings.Contains(page, `value="fox" data-emoji="`+"\U0001F98A"+`" checked`) || !strings.Contains(page, `value="teal" checked`) {
		t.Fatalf("selector sin la eleccion actual")
	}
	// Fuera de la sala: no autorizado.
	c := e.newClient()
	if r := c.post("/r/"+code+"/avatar", url.Values{"icon": {"fox"}}); r.status == http.StatusNoContent {
		t.Fatalf("extrano cambio un avatar")
	}
}

func TestAvatarChangesBoardWithoutNewTurn(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	expectBoard(t, a.post("/r/"+code+"/start", nil))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", e.ts.URL+"/r/"+code+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := b.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	stream := bufio.NewReader(res.Body)
	ev, data := readEvent(t, stream)
	old := strings.Join(data, "\n")
	if ev != "board" || !strings.Contains(old, `data-avatars="/;/"`) {
		t.Fatalf("tablero inicial: %q %q", ev, old)
	}
	if ev, _ := readEvent(t, stream); ev != "chat" {
		t.Fatalf("evento de chat inicial: %q", ev)
	}
	r := a.post("/r/"+code+"/avatar", url.Values{"icon": {"cat"}, "color": {"teal"}})
	if r.status != http.StatusNoContent {
		t.Fatalf("avatar: status %d body %q", r.status, r.body)
	}
	ev, data = readEvent(t, stream)
	updated := strings.Join(data, "\n")
	if ev != "board" || !strings.Contains(updated, `data-avatars="/;🐱/teal"`) ||
		!strings.Contains(updated, `seat-av av-0 avc-teal`) {
		t.Fatalf("tablero del rival sin avatar nuevo: %q %q", ev, updated)
	}
	if !strings.Contains(old, `data-version="1"`) || !strings.Contains(updated, `data-version="1"`) {
		t.Fatal("un cambio de avatar no debe cambiar la versión de la partida")
	}
	own := a.get("/r/" + code).body
	if !strings.Contains(own, `data-avatars="🐱/teal;/"`) ||
		!strings.Contains(own, `seat-av av-0 avc-teal`) {
		t.Fatal("el asiento propio tampoco recibió el avatar")
	}
}

func TestRememberedAvatarOnJoin(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient(), e.newClient()
	code := a.createRoom("Alice")
	b.join("Bob", code)
	if r := b.post("/r/"+code+"/avatar", url.Values{"icon": {"penguin"}, "color": {"violet"}}); r.status != http.StatusNoContent {
		t.Fatalf("avatar: %d", r.status)
	}
	// Bob crea otra sala: el avatar recordado se aplica solo.
	code2 := b.createRoom("Bob")
	room, err := e.st.GetRoomByCode(t.Context(), code2)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.st.ListPlayers(t.Context(), room.ID)
	if err != nil || len(ps) != 1 || ps[0].AvatarIcon != "penguin" || ps[0].AvatarColor != "violet" {
		t.Fatalf("crear: %v %+v", err, ps)
	}
	// Y al unirse a la sala de otro.
	code3 := a.createRoom("Alice")
	b.join("Bob", code3)
	room3, _ := e.st.GetRoomByCode(t.Context(), code3)
	ps, _ = e.st.ListPlayers(t.Context(), room3.ID)
	var bob store.Player
	for _, p := range ps {
		if p.Name == "Bob" {
			bob = p
		}
	}
	if bob.AvatarIcon != "penguin" || bob.AvatarColor != "violet" {
		t.Fatalf("unirse: %+v", bob)
	}
	// Alice nunca eligio: queda por defecto.
	for _, p := range ps {
		if p.Name == "Alice" && (p.AvatarIcon != "" || p.AvatarColor != "") {
			t.Fatalf("Alice con avatar %+v", p)
		}
	}
}

func TestChatShowsAvatar(t *testing.T) {
	msgs := []store.ChatMessage{{ID: 1, PlayerID: 7, Seat: 0, Name: "Ana", Text: "hola"}}
	out := viewChat(msgs, 7, map[int64]view.Avatar{7: {Icon: "\U0001F43C", Color: "pink"}})
	if out[0].Av.Color != "pink" || !out[0].IsMe {
		t.Fatalf("chat: %+v", out[0])
	}
	if out := viewChat(msgs, 1, nil); out[0].Av != (view.Avatar{}) {
		t.Fatalf("chat sin mapa: %+v", out[0])
	}
}
