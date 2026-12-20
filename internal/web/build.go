package web

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"avalancha/internal/engine"
	"avalancha/internal/store"
	"avalancha/internal/view"
)

const (
	logSize      = 24    // eventos del historial corto
	dangerMargin = 5     // peligro: a 5 cartas o menos del limite de Piedad
	clockLowMs   = 60000 // reloj en rojo con un minuto o menos
)

// Etiquetas de UI de los modos.
var modeLabels = map[string]string{
	store.ModeClassic: "Clasico",
	store.ModeNoMercy: "Extremo",
}

// modeOrder es el orden de los modos en los selectores.
var modeOrder = []string{store.ModeNoMercy, store.ModeClassic}

// modeLabel devuelve la etiqueta de UI de un modo (desconocido -> Extremo).
func modeLabel(m string) string {
	if l, ok := modeLabels[m]; ok {
		return l
	}
	return modeLabels[store.DefaultMode]
}

// timerLabel devuelve "Sin limite" o "N min".
func timerLabel(minutes int) string {
	if minutes <= 0 {
		return "Sin limite"
	}
	return strconv.Itoa(minutes) + " min"
}

// turnLabel devuelve "Sin limite" o "N s" (tiempo por turno).
func turnLabel(seconds int) string {
	if seconds <= 0 {
		return "Sin limite"
	}
	return strconv.Itoa(seconds) + " s"
}

// turnOptions arma el selector de tiempo por turno con selected marcado.
func turnOptions(selected int) []view.Option {
	out := make([]view.Option, 0, len(store.TurnTimerOptions))
	for _, n := range store.TurnTimerOptions {
		out = append(out, view.Option{Value: strconv.Itoa(n), Label: turnLabel(n), Selected: n == selected})
	}
	return out
}

// modeOptions arma el selector de modo con selected marcado.
func modeOptions(selected string) []view.Option {
	out := make([]view.Option, 0, len(modeOrder))
	for _, m := range modeOrder {
		out = append(out, view.Option{Value: m, Label: modeLabel(m), Selected: m == selected})
	}
	return out
}

// modeArt: cartas de muestra de cada tarjeta de modo del inicio (v8).
var modeArt = map[string][]engine.Card{
	string(engine.ModeClassic): {
		{Kind: engine.KindNumber, Color: engine.Green, Number: 3},
		{Kind: engine.KindNumber, Color: engine.Red, Number: 7},
		{Kind: engine.KindReverse, Color: engine.Blue},
	},
	string(engine.ModeNoMercy): {
		{Kind: engine.KindDraw4, Color: engine.Red},
		{Kind: engine.KindDraw10},
		{Kind: engine.KindReverse, Color: engine.Blue},
	},
}

// modeCards arma las tarjetas grandes de "Elige tu modo" con selected marcado.
func modeCards(selected string) []view.ModeCard {
	subs := map[string]string{
		string(engine.ModeClassic): "Partidas rapidas y divertidas",
		string(engine.ModeNoMercy): "Robos extremos y eliminacion",
	}
	out := make([]view.ModeCard, 0, len(modeOrder))
	for _, m := range []string{store.ModeClassic, store.ModeNoMercy} {
		mc := view.ModeCard{Value: m, Title: modeLabel(m), Sub: subs[m], Selected: m == selected}
		for _, c := range modeArt[m] {
			mc.Art = append(mc.Art, viewCard(c, false))
		}
		out = append(out, mc)
	}
	return out
}

// timerOptions arma el selector de temporizador con selected marcado.
func timerOptions(selected int) []view.Option {
	out := make([]view.Option, 0, len(store.TimerOptions))
	for _, n := range store.TimerOptions {
		out = append(out, view.Option{Value: strconv.Itoa(n), Label: timerLabel(n), Selected: n == selected})
	}
	return out
}

// viewConfig convierte la configuracion de sala para mostrarla/editarla.
func viewConfig(cfg store.RoomConfig) view.RoomConfig {
	limit := 0
	if cfg.GameMode != store.ModeClassic {
		limit = engine.MercyLimitNoMercy
	}
	return view.RoomConfig{
		Mode:             cfg.GameMode,
		ModeLabel:        modeLabel(cfg.GameMode),
		TimerMinutes:     cfg.MatchTimerMinutes,
		TimerLabel:       timerLabel(cfg.MatchTimerMinutes),
		OutOfTurnPenalty: cfg.OutOfTurnPenalty,
		Rule7Swap:        cfg.Rule7Swap,
		Rule0Rotate:      cfg.Rule0Rotate,
		TurnSeconds:      cfg.TurnTimerSeconds,
		TurnLabel:        turnLabel(cfg.TurnTimerSeconds),
		MercyLimit:       limit,
		ModeOptions:      modeOptions(cfg.GameMode),
		TimerOptions:     timerOptions(cfg.MatchTimerMinutes),
		TurnOptions:      turnOptions(cfg.TurnTimerSeconds),
		SpecialWin:       cfg.SpecialWin,
		MaxPlayers:       cfg.MaxPlayers,
		PlayersOptions:   playersOptions(cfg.MaxPlayers),
	}
}

// playersOptions son las capacidades de sala elegibles (v7).
func playersOptions(selected int) []view.Option {
	out := make([]view.Option, 0, store.MaxRoomPlayers-store.MinRoomPlayers+1)
	for n := store.MinRoomPlayers; n <= store.MaxRoomPlayers; n++ {
		out = append(out, view.Option{Value: strconv.Itoa(n), Label: strconv.Itoa(n), Selected: n == selected})
	}
	return out
}

// spectatorSeat es el asiento ficticio de quien mira la sala sin jugar (v7).
const spectatorSeat = -1

// spectator es el "jugador" de quien mira sin ser miembro (v7).
var spectator = store.Player{Seat: spectatorSeat}

// buildBoard arma el tablero personalizado para el jugador me: sala de espera
// o mesa de juego. Solo lee del store; nunca expone manos ajenas.
func (s *Server) buildBoard(ctx context.Context, room store.Room, me store.Player) (view.Board, error) {
	b := view.Board{RoomCode: room.Code}
	if room.Status == store.RoomLobby {
		players, err := s.st.ListPlayers(ctx, room.ID)
		if err != nil {
			return b, err
		}
		b.Lobby = buildLobby(room, players, me)
		b.Lobby.Theme = room.Theme
		b.Lobby.Themes = themeOpts(room.Theme)
		b.Lobby.CanTheme = me.ID == room.HostPlayerID
		if me.Seat == spectatorSeat {
			b.Lobby.Spectator = true
			b.Lobby.CanJoin = len(players) < store.MaxRoomPlayers
		}
		return b, nil
	}
	game, g, err := s.loadGame(ctx, room.ID)
	if err != nil {
		return b, err
	}
	events, err := s.st.ListRecentEvents(ctx, game.ID, logSize)
	if err != nil {
		return b, err
	}
	t, err := buildTable(room.Code, game.Version, g, me.Seat, me.ID == room.HostPlayerID, events, s.nowMs())
	if err != nil {
		return b, err
	}
	players, err := s.st.ListPlayers(ctx, room.ID)
	if err != nil {
		return b, err
	}
	applyAvatars(t, players)
	t.GameID = game.ID
	if t.Finished || t.Spectator {
		status, err := s.st.RoundStatus(ctx, game.ID, me.SessionID, me.ID)
		if err != nil {
			return b, err
		}
		t.RematchNeeded = rematchNeeded(g)
		t.RematchVotes = status.Votes
		t.RematchVoted = status.Voted
		t.Reserved = status.Reserved
		t.Waiting = status.Waiting
		t.CanReserve = t.Spectator && !status.Reserved && len(players)+status.Waiting < store.MaxRoomPlayers
	}
	t.Theme = room.Theme
	t.Themes = themeOpts(room.Theme)
	t.CanTheme = me.ID == room.HostPlayerID && !t.Spectator
	b.Table = t
	return b, nil
}

// themeLabels son los nombres visibles de store.Themes (v11).
var themeLabels = map[string]string{
	"pano":     "Pano",
	"aurora":   "Aurora",
	"nebulosa": "Nebulosa",
	"eclipse":  "Eclipse",
}

// themeOpts arma el selector de diseno de mesa con current marcado.
func themeOpts(current string) []view.ThemeOpt {
	out := make([]view.ThemeOpt, 0, len(store.Themes))
	for _, v := range store.Themes {
		out = append(out, view.ThemeOpt{Value: v, Label: themeLabels[v], Selected: v == current})
	}
	return out
}

// buildLobby arma la sala de espera.
func buildLobby(room store.Room, players []store.Player, me store.Player) *view.Lobby {
	isHost := me.ID == room.HostPlayerID
	l := &view.Lobby{
		RoomCode:   room.Code,
		Players:    make([]view.LobbyPlayer, 0, len(players)),
		IsHost:     isHost,
		CanStart:   isHost && len(players) >= engine.MinPlayers,
		CanAddBot:  isHost && len(players) < room.Config.MaxPlayers,
		MinPlayers: engine.MinPlayers,
		MaxPlayers: room.Config.MaxPlayers,
		Config:     viewConfig(room.Config),
		CanConfig:  isHost,
	}
	for _, p := range players {
		l.Players = append(l.Players, view.LobbyPlayer{
			Seat:   p.Seat,
			Name:   p.Name,
			IsBot:  p.IsBot,
			IsHost: p.ID == room.HostPlayerID,
			IsMe:   p.ID == me.ID,
			Av:     avatarFor(p),
		})
	}
	return l
}

// colorRank y kindRank definen el orden de la mano propia.
var colorRank = map[engine.Color]int{engine.Red: 0, engine.Yellow: 1, engine.Green: 2, engine.Blue: 3}

var kindRank = map[engine.Kind]int{
	engine.KindNumber: 0, engine.KindSkip: 1, engine.KindReverse: 2, engine.KindDraw2: 3,
	engine.KindDraw4: 4, engine.KindSkipAll: 5, engine.KindDiscardAll: 6,
	engine.KindReverseDraw4: 7, engine.KindDraw6: 8, engine.KindReverseDraw8: 9, engine.KindDraw10: 10,
	engine.KindColorRoulette: 11, engine.KindWild: 12, engine.KindWildDraw4: 13,
}

func cardColorRank(c engine.Card) int {
	if r, ok := colorRank[c.Color]; ok && !c.IsWild() {
		return r
	}
	return len(colorRank) // comodines al final
}

// compareCards ordena por color (rojo, amarillo, verde, azul, comodin), luego
// por tipo/numero y por ultimo por ID (orden estable).
func compareCards(a, b engine.Card) int {
	if d := cardColorRank(a) - cardColorRank(b); d != 0 {
		return d
	}
	if d := kindRank[a.Kind] - kindRank[b.Kind]; d != 0 {
		return d
	}
	if d := a.Number - b.Number; d != 0 {
		return d
	}
	return a.ID - b.ID
}

// viewCard convierte una carta visible (mano propia o tope).
func viewCard(c engine.Card, playable bool) view.Card {
	color := string(c.Color)
	if c.IsWild() || !c.Color.Valid() {
		color = "wild"
	}
	return view.Card{
		ID:       c.ID,
		Kind:     string(c.Kind),
		Color:    color,
		Label:    c.Label(),
		Name:     c.Name(),
		Short:    c.Short(),
		Wild:     c.IsWild(),
		Playable: playable,
	}
}

// viewSeat expone un asiento: de los rivales solo la cantidad de cartas.
func viewSeat(g *engine.Game, seat, me int) view.Seat {
	p := &g.Players[seat]
	finished := g.Phase == engine.PhaseFinished
	n := len(p.Hand)
	limit := g.MercyLimit()
	return view.Seat{
		Votes: p.VoteCount(), Voted: p.Voted(me),
		Seat:       seat,
		Name:       p.Name,
		IsBot:      p.IsBot,
		IsMe:       seat == me,
		CardCount:  n,
		IsTurn:     !finished && g.Turn == seat,
		IsActor:    g.Actor() == seat,
		Eliminated: p.Eliminated,
		Vulnerable: p.Vulnerable && !p.Eliminated,
		CalledLast: p.CalledLast,
		Danger:     !p.Eliminated && limit > 0 && n >= limit-dangerMargin,
		IsWinner:   finished && slices.Contains(winners(g), seat),
	}
}

// winners devuelve los asientos ganadores (varios si hubo empate por tiempo).
func winners(g *engine.Game) []int {
	if g.Phase != engine.PhaseFinished {
		return nil
	}
	if len(g.Winners) > 0 {
		return g.Winners
	}
	if g.Winner >= 0 && g.Winner < len(g.Players) {
		return []int{g.Winner}
	}
	return nil
}

// joinNames devuelve "Ana", "Ana y Beto" o "Ana, Beto y Caro".
func joinNames(names []string) string {
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " y " + names[len(names)-1]
}

// clockText formatea ms como "mm:ss" redondeando los segundos hacia arriba
// (la cuenta regresiva muestra 00:00 solo al llegar a cero).
func clockText(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	sec := (ms + 999) / 1000
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

// alertKinds son los eventos que se destacan como aviso para toda la sala.
var alertKinds = map[string]string{
	"vote": "vote", string(engine.EvCallLast): "uno", string(engine.EvAccuse): "uno",
	string(engine.EvOutOfTurn):  "out_of_turn",
	string(engine.EvEliminated): "eliminated",
	string(engine.EvTimeUp):     "time_up",
	// v5: turno vencido por tiempo.
	string(engine.EvTurnTimeout): "turn_timeout",
}

// alertWindowMs es cuanto tiempo se sigue mostrando un aviso despues de su
// evento (la UI lo desvanece a los 6 s).
const alertWindowMs = 5000

// alertFrom devuelve el aviso a destacar: el evento mas reciente (mayor Seq)
// de tipo castigo fuera de turno, eliminacion o fin por tiempo entre los
// eventos recientes, si su CreatedAt esta dentro de los ultimos alertWindowMs
// respecto a nowMs. Con la partida terminada por tiempo, el aviso time_up se
// muestra siempre (la partida ya no cambia).
func alertFrom(events []store.GameEvent, endReason string, nowMs int64) (text, kind string) {
	if endReason == engine.EndTimeUp {
		var best *store.GameEvent
		for i := range events {
			e := &events[i]
			if e.Type == string(engine.EvTimeUp) && (best == nil || e.Seq > best.Seq) {
				best = e
			}
		}
		if best != nil {
			return best.Text, "time_up"
		}
		return "Se acabo el tiempo", "time_up"
	}
	var best, pass *store.GameEvent
	for i := range events {
		e := &events[i]
		// El pase es breve y no desplaza avisos de castigo o eliminacion.
		if e.Type == string(engine.EvPass) && nowMs-e.CreatedAt.UnixMilli() < 2000 && (pass == nil || e.Seq > pass.Seq) {
			pass = e
		}
		if _, ok := alertKinds[e.Type]; !ok || nowMs-e.CreatedAt.UnixMilli() > alertWindowMs {
			continue
		}
		if best == nil || e.Seq > best.Seq {
			best = e
		}
	}
	if best == nil {
		if pass != nil {
			return pass.Text, "pass"
		}
		return "", ""
	}
	return best.Text, alertKinds[best.Type]
}

// buildAnim arma los metadatos de animacion v3 para el espectador mySeat.
//
// PlayFresh es true si la ultima accion aplicada (Apply) jugo una carta. Una
// mutacion de solo Tick no limpia LastPlay, asi que un board posterior puede
// repetir PlayFresh con otra Version: el cliente deduplica por Version y por
// PlayCardID ya animado.
//
// SEGURIDAD: PlayCardID solo se expone si es el tope actual (ya publico); el
// CardID de un castigo por precoz solo lo ve el propio castigado.
func buildAnim(g *engine.Game, version int64, mySeat int) view.Anim {
	n := len(g.Players)
	a := view.Anim{
		Version:       version,
		PlaySeat:      -1,
		OOTSeat:       -1,
		PausedUntilMs: g.Clock.PausedUntilMs,
	}
	if lp := g.LastPlay; lp != nil && lp.Seat >= 0 && lp.Seat < n {
		a.PlaySeat = lp.Seat
		a.PlayIsMe = lp.Seat == mySeat
		a.PlayExtra = len(lp.ExtraIDs)
		a.PlayFresh = true
		if len(g.Discard) > 0 && g.Top().ID == lp.CardID {
			a.PlayCardID = lp.CardID
		}
	}
	if pi := g.LastPenalty; pi != nil && pi.Seat >= 0 && pi.Seat < n {
		a.OOTSeat = pi.Seat
		a.OOTIsMe = pi.Seat == mySeat
		if a.OOTIsMe {
			a.OOTCardID = pi.CardID
		}
	}
	return a
}

// buildTable arma la mesa para el espectador mySeat a la hora nowMs (unix
// ms del servidor). Funcion pura.
//
// SEGURIDAD: de los rivales solo se copia CardCount; la unica mano que se
// convierte a view.Card es la de mySeat (y vacia si esta eliminado).
func buildTable(code string, version int64, g *engine.Game, mySeat int, isHost bool, events []store.GameEvent, nowMs int64) (*view.Table, error) {
	n := len(g.Players)
	spect := mySeat == spectatorSeat // v7: mira sin jugar (no ve ninguna mano)
	if !spect && (mySeat < 0 || mySeat >= n) {
		return nil, fmt.Errorf("web: asiento %d fuera de la partida (%d jugadores)", mySeat, n)
	}
	me := &engine.Player{Seat: spectatorSeat}
	if !spect {
		me = &g.Players[mySeat]
	}
	finished := g.Phase == engine.PhaseFinished
	alive := !spect && !me.Eliminated
	actor := g.Actor()
	isActor := alive && !finished && actor == mySeat

	t := &view.Table{
		RoomCode:       code,
		Version:        version,
		Phase:          string(g.Phase),
		Spectator:      spect,
		Top:            viewCard(g.Top(), false),
		CurrentColor:   string(g.CurrentColor),
		CurrentColorES: engine.ColorName(g.CurrentColor),
		Direction:      g.Direction,
		PendingDraw:    g.PendingDraw,
		StackDepth:     len(g.DrawStack),
		StackMin:       g.StackMin,
		DrawPileCount:  len(g.DrawPile),
		MercyLimit:     g.MercyLimit(),
		Finished:       finished,
		IAmEliminated:  !spect && me.Eliminated,
		IsHost:         isHost,

		Mode:             string(g.GameMode()),
		ModeLabel:        modeLabel(string(g.GameMode())),
		OutOfTurnPenalty: g.OutOfTurnPenalty,
		Rule7Swap:        g.Rule7Active(),
		Rule0Rotate:      g.Rule0Active(),
		SpecialWin:       g.SpecialWinAllowed(),
		ServerNowMs:      nowMs,
	}
	t.Exit = me.Exit
	t.Expelled = me.Exit == engine.Expelled
	t.TimedUNO = g.TimedUNO
	if alive && !finished && g.Humans() >= 3 {
		t.VotesNeeded = g.VotesNeeded()
	}
	if g.Race.Until > 0 && !finished {
		t.RaceUntil = g.Race.Until
		t.RaceLeft = max(0, g.Race.Until-nowMs)
		t.RaceSeat = g.Race.Seat
		t.RaceName = g.Players[g.Race.Seat].Name
		isActor = false
	}
	if actor >= 0 && actor < n {
		t.ActorName = g.Players[actor].Name
	}

	// Fin de partida.
	if finished {
		t.EndReason = g.EndReason
		for _, w := range winners(g) {
			if w >= 0 && w < n {
				t.WinnerNames = append(t.WinnerNames, g.Players[w].Name)
				t.WinnerSeats = append(t.WinnerSeats, viewSeat(g, w, mySeat))
				t.IWon = t.IWon || w == mySeat
			}
		}
		t.WinnerName = joinNames(t.WinnerNames)
	}

	// Reloj de partida.
	t.PausedUntilMs = g.Clock.PausedUntilMs
	t.Paused = g.Paused(nowMs)
	if g.Clock.Enabled {
		t.TimerEnabled = true
		t.RemainingMs = g.RemainingMs(nowMs)
		t.ClockText = clockText(t.RemainingMs)
		t.ClockLow = t.RemainingMs <= clockLowMs
	}
	if left := g.TurnLeftMs(nowMs); left >= 0 {
		t.TurnTimerOn = true
		t.TurnMs = g.TurnMs
		t.TurnLeftMs = left
		t.TurnDeadlineMs = g.TurnDeadlineMs
		t.TurnSecText = strconv.FormatInt((left+999)/1000, 10)
	}
	if d := g.LastDraw; d != nil && nowMs < d.UntilMs && d.Seat >= 0 && d.Seat < n {
		t.DrawAnim = &view.DrawAnim{
			Seat:      d.Seat,
			Name:      g.Players[d.Seat].Name,
			IsMe:      d.Seat == mySeat,
			Count:     d.Count,
			PerCardMs: engine.DrawPauseMsPerCard,
			DelayMs:   max(0, d.StartMs-nowMs),
			LeftMs:    d.UntilMs - nowMs,
		}
	}
	t.Reveal = buildReveal(g, mySeat, nowMs)
	t.Anim = buildAnim(g, version, mySeat)
	t.Alert, t.AlertKind = alertFrom(events, g.EndReason, nowMs)
	if t.Direction != -1 {
		t.Direction = 1
	}

	// Rivales en orden de asiento circular empezando despues de mi; el
	// espectador ve a todos desde el asiento 0.
	if spect {
		for i := 0; i < n; i++ {
			t.Opponents = append(t.Opponents, viewSeat(g, i, mySeat))
		}
	} else {
		t.Me = viewSeat(g, mySeat, mySeat)
		for i := 1; i < n; i++ {
			t.Opponents = append(t.Opponents, viewSeat(g, (mySeat+i)%n, mySeat))
		}
	}
	placeCrowd(t.Opponents)

	// Mano propia (vacia si estoy eliminado).
	if alive {
		hand := slices.Clone(me.Hand)
		slices.SortFunc(hand, compareCards)
		playable := g.PlayableIDs(mySeat)
		tips := isActor && g.Phase == engine.PhasePlay
		t.Hand = make([]view.Card, 0, len(hand))
		for _, c := range hand {
			vc := viewCard(c, playable[c.ID])
			if tips {
				vc.Tip = cardTip(g, mySeat, c, vc.Playable)
			}
			t.Hand = append(t.Hand, vc)
		}
	}

	// Acciones disponibles.
	t.MyTurn = isActor && g.Phase == engine.PhasePlay
	t.CanDraw = t.MyTurn && (g.PendingDraw > 0 || !g.DrewThisTurn)
	t.DrawLabel = "Robar 1"
	if g.PendingDraw > 0 {
		t.DrawLabel = fmt.Sprintf("Robar +%d", g.PendingDraw)
	}
	t.CanPass = t.MyTurn && g.DrewThisTurn && g.PendingDraw == 0
	// ULTIMA: con 1 carta, o con 2 en tu turno si tienes una carta jugable.
	t.CanEarlyUNO = g.TimedUNO && alive && g.Phase == engine.PhasePlay && g.Race.Until == 0
	t.CanCallLast = !g.TimedUNO && alive && !finished && !me.CalledLast && (len(me.Hand) == 1 || g.CanPreCall(mySeat))

	// Modales.
	t.ChooseColor = isActor && g.Phase == engine.PhaseChooseColor
	t.RouletteChoose = isActor && g.Phase == engine.PhaseRoulette
	t.ChooseSwap = isActor && g.Phase == engine.PhaseChooseSwap
	if t.ChooseSwap {
		for _, o := range t.Opponents {
			if !o.Eliminated {
				t.SwapTargets = append(t.SwapTargets, o)
			}
		}
	}
	t.Colors = make([]view.ColorOption, 0, len(engine.Colors))
	for _, c := range engine.Colors {
		t.Colors = append(t.Colors, view.ColorOption{Value: string(c), Label: engine.ColorName(c)})
	}

	for _, e := range events {
		t.Log = append(t.Log, view.LogEntry{
			Seq: e.Seq, Text: e.Text, Type: e.Type, Seat: e.Seat,
			RouletteResult: e.Type == string(engine.EvRoulette) && strings.HasPrefix(e.Text, "Ruleta: "),
		})
	}
	return t, nil
}

// revealShowMs: cuanto despues de la ruleta se sigue mandando la ventana (el
// cliente la abre una sola vez por ruleta y solo si llega a tiempo).
const revealShowMs = 20000

// buildReveal arma la ventana de la ultima ruleta. La victima ve las caras
// en el orden en que salieron; los demas (y los espectadores), dorsos y en
// cual aparecio el color, sin revelar cartas de la mano ajena.
func buildReveal(g *engine.Game, mySeat int, nowMs int64) *view.Reveal {
	rv := g.LastReveal
	if rv == nil || len(rv.Cards) == 0 || rv.Seat < 0 || rv.Seat >= len(g.Players) || nowMs-rv.AtMs > revealShowMs {
		return nil
	}
	r := &view.Reveal{
		Key:       strconv.Itoa(rv.Seat) + "-" + strconv.FormatInt(rv.AtMs, 10),
		Seat:      rv.Seat,
		Name:      g.Players[rv.Seat].Name,
		IsMe:      rv.Seat == mySeat,
		Color:     string(rv.Color),
		ColorName: engine.ColorName(rv.Color),
		Count:     len(rv.Cards),
		Found:     rv.Found,
		Mercy:     rv.Mercy,
	}
	if d := g.LastDraw; d != nil && d.Seat == rv.Seat && d.StartMs >= rv.AtMs {
		r.WaitMs = max(0, d.UntilMs-nowMs)
	}
	ids := make([]string, 0, len(rv.Cards))
	for i, c := range rv.Cards {
		it := view.RevealItem{N: i + 1, Last: i == len(rv.Cards)-1}
		if r.IsMe {
			vc := viewCard(c, false)
			it.Card = &vc
			ids = append(ids, strconv.Itoa(c.ID))
		}
		r.Items = append(r.Items, it)
	}
	r.IDs = strings.Join(ids, " ")
	return r
}
