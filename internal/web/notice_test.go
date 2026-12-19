package web

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"avalancha/internal/engine"
)

const nAt = int64(1_000_000)

// noticeGame es tipGame (Yo, Ana, Beto) con un aviso en AtMs = nAt.
func noticeGame(k engine.NoticeKind, actor, target, n int, c engine.Color) *engine.Game {
	g := tipGame(engine.ModeNoMercy)
	g.LastNotice = &engine.NoticeInfo{Kind: k, Actor: actor, Target: target, N: n, Color: c, AtMs: nAt}
	return g
}

func TestNoticeTextsByTone(t *testing.T) {
	const ns = engine.NoSeat
	cases := []struct {
		kind          engine.NoticeKind
		actor, target int
		n             int
		color         engine.Color
		me            int
		text, tone    string
		seat          int
	}{
		{engine.NoticeSkip, 1, 0, 0, "", 0, "Ana te salto: pierdes el turno", "me", 0},
		{engine.NoticeSkip, 0, 1, 0, "", 0, "Saltaste a Ana", "mine", 1},
		{engine.NoticeSkip, 1, 0, 0, "", 2, "Ana salto a Yo", "other", 0},
		{engine.NoticeSkipAll, 0, ns, 0, "", 0, "Saltaste a todos: vuelves a jugar", "mine", 0},
		{engine.NoticeSkipAll, 1, ns, 0, "", 0, "Ana salta a todos y vuelve a jugar", "other", 1},
		{engine.NoticeReverse, 0, ns, 0, "", 0, "Cambiaste el sentido de giro", "mine", 0},
		{engine.NoticeReverse, 1, ns, 0, "", 0, "Ana cambio el sentido de giro", "other", 1},
		{engine.NoticeStack, 1, 0, 6, engine.Blue, 0, "Te tiran +6: apila o roba 6", "me", 0},
		{engine.NoticeStack, 0, 1, 4, "", 0, "Le tiras +4 a Ana", "mine", 1},
		{engine.NoticeStack, 1, 2, 4, "", 0, "Ana le tira +4 a Beto", "other", 2},
		{engine.NoticeStackTaken, 0, ns, 8, "", 0, "Robaste 8 cartas del acumulado", "mine", 0},
		{engine.NoticeStackTaken, 2, ns, 8, "", 0, "Beto roba 8 cartas del acumulado", "other", 2},
		{engine.NoticeDiscardAll, 0, ns, 3, "", 0, "Descartaste 3 cartas mas", "mine", 0},
		{engine.NoticeDiscardAll, 1, ns, 3, "", 0, "Ana descarta 3 cartas mas", "other", 1},
		{engine.NoticeRoulette, 1, 0, 0, "", 0, "Ruleta: elige un color", "me", 0},
		{engine.NoticeRoulette, 0, 1, 0, "", 0, "Ruleta para Ana", "mine", 1},
		{engine.NoticeRoulette, 1, 2, 0, "", 0, "Ana juega la ruleta: Beto elige color", "other", 2},
		{engine.NoticeRouletteReveal, 0, ns, 3, engine.Green, 0, "Ruleta: robaste 3 hasta sacar Verde", "mine", 0},
		{engine.NoticeRouletteReveal, 1, ns, 3, engine.Green, 0, "Ruleta: Ana roba 3 hasta sacar Verde", "other", 1},
		{engine.NoticeSwap, 1, 0, 0, "", 0, "Ana te cambio la mano", "me", 0},
		{engine.NoticeSwap, 0, 2, 0, "", 0, "Cambiaste tu mano con Beto", "mine", 2},
		{engine.NoticeSwap, 1, 2, 0, "", 0, "Ana cambio su mano con Beto", "other", 2},
		{engine.NoticeRotate, 1, ns, 0, "", 0, "Todas las manos rotan: tienes otra mano", "me", -1},
		{engine.NoticeRotate, 0, ns, 0, "", 0, "Todas las manos rotan: tienes otra mano", "me", -1},
		{engine.NoticeAccuse, 1, 0, 2, "", 0, "Ana te acuso: robas 2", "me", 0},
		{engine.NoticeAccuse, 0, 1, 2, "", 0, "Acusaste a Ana: roba 2", "mine", 1},
		{engine.NoticeAccuse, 1, 2, 2, "", 0, "Ana acuso a Beto: roba 2", "other", 2},
		{engine.NoticeCallLast, 0, ns, 0, "", 0, "Cantaste ULTIMA", "mine", 0},
		{engine.NoticeCallLast, 1, ns, 0, "", 0, "Ana canta ULTIMA: le queda 1", "other", 1},
		{engine.NoticeColor, 0, ns, 0, engine.Blue, 0, "Elegiste Azul", "mine", 0},
		{engine.NoticeColor, 1, ns, 0, engine.Blue, 0, "Ana elige Azul", "other", 1},
		{engine.NoticeOutOfTurn, 0, ns, 2, "", 0, "Tiraste fuera de turno: +2", "mine", 0},
		{engine.NoticeOutOfTurn, 1, ns, 2, "", 0, "Ana tiro fuera de turno: +2", "other", 1},
		{engine.NoticeEliminated, 0, ns, 30, "", 0, "Quedaste eliminado (Piedad)", "mine", 0},
		{engine.NoticeEliminated, 1, ns, 30, "", 0, "Ana queda eliminado (Piedad)", "other", 1},
	}
	for _, c := range cases {
		g := noticeGame(c.kind, c.actor, c.target, c.n, c.color)
		got := buildNotice(g, c.me, nAt)
		if got == nil {
			t.Fatalf("%s visto por %d: nil", c.kind, c.me)
		}
		if got.Text != c.text || got.Tone != c.tone || got.Seat != c.seat || got.Kind != string(c.kind) || got.ID != nAt {
			t.Errorf("%s visto por %d: %+v; quiero %q %s seat %d", c.kind, c.me, *got, c.text, c.tone, c.seat)
		}
	}
}

func TestNoticeExpires(t *testing.T) {
	g := noticeGame(engine.NoticeReverse, 1, engine.NoSeat, 0, "")
	if n := buildNotice(g, 0, nAt+3499); n == nil || n.LeftMs != 1 {
		t.Fatalf("other a 3499 ms: %+v", n)
	}
	if n := buildNotice(g, 0, nAt+3500); n != nil {
		t.Fatalf("other vencido sigue: %+v", *n)
	}
	g = noticeGame(engine.NoticeSkip, 1, 0, 0, "")
	if n := buildNotice(g, 0, nAt+5999); n == nil || n.LeftMs != 1 {
		t.Fatalf("me a 5999 ms: %+v", n)
	}
	if n := buildNotice(g, 0, nAt+6000); n != nil {
		t.Fatalf("me vencido sigue: %+v", *n)
	}
}

func TestNoticeIDStable(t *testing.T) {
	g := noticeGame(engine.NoticeSkip, 1, 0, 0, "")
	a, b := buildNotice(g, 2, nAt+10), buildNotice(g, 2, nAt+2000)
	if a == nil || b == nil || a.ID != b.ID {
		t.Fatalf("ID cambia entre redibujados: %+v %+v", a, b)
	}
}

func TestNoticeTimeUpWins(t *testing.T) {
	g := noticeGame(engine.NoticeSkip, 1, 0, 0, "")
	g.Phase = engine.PhaseFinished
	g.EndReason = engine.EndTimeUp
	n := buildNotice(g, 0, nAt+60000)
	if n == nil || n.Kind != "time_up" || n.Text != "Se acabo el tiempo" || n.Seat != -1 {
		t.Fatalf("fin por tiempo: %+v", n)
	}
}

func TestNoticeEliminatedViewerRotate(t *testing.T) {
	g := noticeGame(engine.NoticeRotate, 1, engine.NoSeat, 0, "")
	g.Players[0].Eliminated = true
	n := buildNotice(g, 0, nAt)
	if n == nil || n.Text != "Todas las manos rotan" || n.Tone != "other" {
		t.Fatalf("eliminado ve rotate: %+v", n)
	}
}

func TestNoticeBadSeats(t *testing.T) {
	g := noticeGame(engine.NoticeSkip, 7, -5, 0, "")
	n := buildNotice(g, 0, nAt)
	if n == nil || n.Seat != -1 {
		t.Fatalf("asientos invalidos: %+v", n)
	}
}

func TestNoticeNil(t *testing.T) {
	g := tipGame(engine.ModeNoMercy)
	if n := buildNotice(g, 0, nAt); n != nil {
		t.Fatalf("sin aviso: %+v", *n)
	}
}

// La mesa dibuja el aviso con su tono y resalta el chip del afectado; el
// aviso no lleva cartas (solo nombres y cantidades publicas).
func TestNoticeRendered(t *testing.T) {
	g := noticeGame(engine.NoticeSkip, 1, 0, 0, "")
	g.Players[0].Hand = []engine.Card{{ID: 5, Kind: engine.KindNumber, Color: engine.Green, Number: 3}}
	tbl, err := buildTable("ABCDE", 1, g, 0, true, nil, nAt+100)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := newEnv(t).srv.tmpl.ExecuteTemplate(&buf, "table", tbl); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-notice-kind="skip"`,
		`data-notice="1000000"`,
		`data-notice-left-ms="5900"`,
		`tone-me`,
		`Ana te salto: pierdes el turno`,
		// Avatares: quien provoca el aviso y a quien afecta, y la cara de
		// cada asiento con sus cartas y el limite (desgaste).
		`data-notice-actor="1"`,
		`data-notice-seat="0"`,
		`data-face="Ana" data-face-seat="1"`,
		`data-face-seat="0" data-face-cards="1"`,
		`<span class="av-letter">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("falta %s en la mesa", want)
		}
	}
	if strings.Contains(html, `class="alert`) {
		t.Error("queda el aviso viejo .alert")
	}
	if !regexp.MustCompile(`class="me-seat[^"]*\bis-hit\b`).MatchString(html) {
		t.Error("el chip propio no lleva is-hit")
	}
	if regexp.MustCompile(`class="opp [^"]*\bis-hit\b`).MatchString(html) {
		t.Error("un rival lleva is-hit sin ser el afectado")
	}
	notice := html[strings.Index(html, `class="notice`):]
	notice = notice[:strings.Index(notice, "</div>")]
	if strings.Contains(notice, "data-card") || strings.Contains(notice, "cf-") {
		t.Errorf("el aviso contiene cartas: %s", notice)
	}
}

// El aviso de fin por tiempo no vence (LeftMs 0): no debe llevar --left 0ms,
// que haria que el fundido de salida ya hubiera terminado al pintarse.
func TestNoticeTimeUpRenderedVisible(t *testing.T) {
	g := noticeGame(engine.NoticeSkip, 1, 0, 0, "")
	g.Players[0].Hand = []engine.Card{{ID: 5, Kind: engine.KindNumber, Color: engine.Green, Number: 3}}
	g.Phase = engine.PhaseFinished
	g.EndReason = engine.EndTimeUp
	g.Winners = []int{1}
	g.Winner = 1
	tbl, err := buildTable("ABCDE", 1, g, 0, true, nil, nAt+60000)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := newEnv(t).srv.tmpl.ExecuteTemplate(&buf, "table", tbl); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.Contains(html, `data-notice-kind="time_up"`) {
		t.Fatal("falta el aviso de fin por tiempo")
	}
	if strings.Contains(html, "--left: 0ms") {
		t.Fatal("el aviso de fin por tiempo nace invisible (--left: 0ms)")
	}
}
