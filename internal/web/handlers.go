package web

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"avalancha/internal/engine"
	"avalancha/internal/store"
	"avalancha/internal/view"
)

// Mensajes para el usuario (ASCII).
const (
	msgInternal      = "Ocurrio un error interno, intenta de nuevo."
	msgBadCode       = "El codigo de sala debe tener 4 a 6 caracteres validos."
	msgNoRoom        = "No existe una sala con ese codigo."
	msgNotMember     = "No formas parte de esta sala."
	msgStarted       = "La partida ya empezo."
	msgNotStarted    = "La partida aun no empezo."
	msgNotFinished   = "La partida aun no termino."
	msgOnlyHost      = "Solo el anfitrion puede hacer eso."
	msgBadTheme      = "Ese diseno de mesa no existe."
	msgRoomFull      = "La sala esta llena."
	msgNameTaken     = "Ese nombre ya esta en uso en la sala."
	msgFewPlayers    = "Se necesitan al menos 2 jugadores."
	msgBadCard       = "Carta invalida."
	msgBadColor      = "Color invalido."
	msgBadTarget     = "Jugador objetivo invalido."
	msgConflict      = "La partida cambio mientras tanto, intenta de nuevo."
	msgNameLen       = "El nombre debe tener entre 1 y 16 caracteres."
	msgNameChars     = "El nombre solo admite letras sin tilde, numeros, espacio y _ - ."
	msgNoBotNames    = "No quedan nombres de bot disponibles."
	msgBadForm       = "Formulario invalido."
	msgBadConfig     = "Configuracion de sala invalida: elige un modo y un tiempo de la lista."
	msgBadRules      = "Configuracion de sala invalida: las reglas opcionales solo se activan con el valor 1."
	msgBadCapacity   = "Capacidad invalida: elige entre 2 y 12 jugadores."
	msgCapacityLow   = "Ya hay mas jugadores que esa capacidad."
	msgTimeUp        = "Se acabo el tiempo."
	msgTurnTimeout   = "Se acabo el tiempo del turno: la jugada no se aplico."
	msgChatEmpty     = "Escribe un mensaje."
	msgChatLong      = "El mensaje es demasiado largo (maximo 200 caracteres)."
	msgChatFast      = "Vas muy rapido: espera un momento antes de enviar otro mensaje."
	maxNameLen       = 16
	roomCodeLen      = 5
	roomCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
)

// botNames son los nombres de bots, en orden de uso.
var botNames = []string{
	"Bot Ana", "Bot Beto", "Bot Carla", "Bot Dani", "Bot Eva",
	"Bot Fede", "Bot Gina", "Bot Hugo", "Bot Ines", "Bot Juan",
	"Bot Kiko", "Bot Luz", "Bot Mia", "Bot Nico",
}

// flashClear se agrega a las respuestas exitosas de los POST para limpiar el
// mensaje de error anterior (swap out-of-band de htmx sobre #flash).
// quickBots: bots que agrega "Jugar contra bots" antes de empezar (v8).
const quickBots = 3

const flashClear = "\n<div id=\"flash\" hx-swap-oob=\"innerHTML\"></div>\n"

// ---------- validacion de entrada ----------

// parseName recorta y valida un nombre: 1-16 caracteres ASCII de
// [A-Za-z0-9 _-.].
func parseName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", errors.New(msgNameLen)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == ' ' || c == '_' || c == '-' || c == '.'
		if !ok {
			return "", errors.New(msgNameChars)
		}
	}
	if len(name) > maxNameLen {
		return "", errors.New(msgNameLen)
	}
	return name, nil
}

// parseCode normaliza (mayusculas, sin espacios) y valida un codigo de sala.
func parseCode(raw string) (string, bool) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if len(code) < 4 || len(code) > 6 {
		return "", false
	}
	for i := 0; i < len(code); i++ {
		if !strings.ContainsRune(roomCodeAlphabet, rune(code[i])) {
			return "", false
		}
	}
	return code, true
}

// newRoomCode genera un codigo aleatorio de 5 caracteres (crypto/rand, sin sesgo).
func newRoomCode() string {
	n := uint64(len(roomCodeAlphabet))
	limit := (^uint64(0) / n) * n
	var b [8]byte
	out := make([]byte, roomCodeLen)
	for i := range out {
		for {
			_, _ = rand.Read(b[:])
			v := binary.LittleEndian.Uint64(b[:])
			if v < limit {
				out[i] = roomCodeAlphabet[v%n]
				break
			}
		}
	}
	return string(out)
}

// newRNG crea un generador por accion con semilla de crypto/rand.
func newRNG() *mrand.Rand {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return mrand.New(mrand.NewPCG(binary.LittleEndian.Uint64(b[:8]), binary.LittleEndian.Uint64(b[8:])))
}

// formInt lee un entero del formulario (solo cuerpo POST).
func formInt(r *http.Request, key string) (int, bool) {
	v := strings.TrimSpace(r.PostFormValue(key))
	if v == "" || len(v) > 9 {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// ---------- paginas ----------

// handleHome muestra la pantalla de inicio (crear o unirse).
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	data := homeData(r, "", "")
	if code, ok := parseCode(r.URL.Query().Get("code")); ok {
		data.Code = code
		s.addInvite(r, &data)
	}
	s.renderPage(w, r, http.StatusOK, "home", data)
}

// addInvite completa la sala del enlace de invitacion (si existe) y ajusta
// el asiento de la vista previa del avatar al que tocaria.
func (s *Server) addInvite(r *http.Request, data *view.Home) {
	ctx := r.Context()
	room, err := s.st.GetRoomByCode(ctx, data.Code)
	if err != nil {
		return
	}
	players, err := s.st.ListPlayers(ctx, room.ID)
	if err != nil {
		s.log.Printf("web: invitacion: %v", err)
		return
	}
	inv := &view.Invite{
		ModeLabel: modeLabel(room.Config.GameMode),
		Count:     len(players),
		Max:       room.Config.MaxPlayers,
		Watch:     room.Status != store.RoomLobby || len(players) >= store.MaxRoomPlayers,
	}
	for _, p := range players {
		if p.ID == room.HostPlayerID {
			inv.Host = p.Name
		}
		inv.Players = append(inv.Players, view.InvitePlayer{Name: p.Name, Seat: p.Seat, Av: avatarFor(p), IsBot: p.IsBot})
	}
	if room.Status != store.RoomLobby && len(players) < store.MaxRoomPlayers {
		game, err := s.st.GetCurrentGame(ctx, room.ID)
		if err != nil {
			s.log.Printf("web: invitacion: %v", err)
			return
		}
		status, err := s.st.RoundStatus(ctx, game.ID, sessionFrom(r).ID, 0)
		if err != nil {
			s.log.Printf("web: reservas: %v", err)
			return
		}
		if !status.Reserved && len(players)+status.Waiting < store.MaxRoomPlayers {
			inv.NextGame = game.ID
		}
		inv.Reserved = status.Reserved
	}
	data.Invite = inv
	data.Avatar = homeAvatar(r, data.Name, len(players)%12)
}

// homeData arma la pantalla de inicio con las opciones por defecto para
// crear sala.
func homeData(r *http.Request, errMsg, code string) view.Home {
	cfg := store.DefaultRoomConfig()
	return view.Home{
		Help:             helpData,
		Error:            errMsg,
		Name:             rememberedName(r),
		Code:             code,
		ModeOptions:      modeOptions(cfg.GameMode),
		TimerOptions:     timerOptions(cfg.MatchTimerMinutes),
		TurnOptions:      turnOptions(cfg.TurnTimerSeconds),
		OutOfTurnPenalty: cfg.OutOfTurnPenalty,
		Rule7Swap:        cfg.Rule7Swap,
		Rule0Rotate:      cfg.Rule0Rotate,
		SpecialWin:       cfg.SpecialWin,
		PlayersOptions:   playersOptions(cfg.MaxPlayers),
		ModeCards:        modeCards(cfg.GameMode),
		Avatar:           homeAvatar(r, rememberedName(r), 0),
	}
}

// parseRoomConfig lee la configuracion de sala del formulario sobre base:
//
//	mode    "classic" | "no_mercy" (ausente -> base)
//	timer   uno de store.TimerOptions (ausente -> base)
//	turn    uno de store.TurnTimerOptions, segundos por turno (ausente -> base)
//	penalty "1" activa el castigo por precoz. Un checkbox desmarcado no se
//	        envia: el castigo se apaga solo si viene penalty_present=1 sin
//	        penalty; si no viene ninguno de los dos se conserva base.
//	rule7   "1" activa la regla opcional "7 intercambia mano" (v4).
//	rule0   "1" activa la regla opcional "0 rota manos" (v4). Igual que
//	        penalty: con rules_present=1 el campo ausente apaga la regla;
//	        sin rules_present se conserva base.
//	special "1" activa la regla opcional "ganar con carta especial" (v7),
//	        con el mismo tratamiento que rule7/rule0.
//	players capacidad de la sala, store.MinRoomPlayers..MaxRoomPlayers (v7).
//
// Cualquier valor fuera de esas opciones es un error (validacion estricta).
func parseRoomConfig(r *http.Request, base store.RoomConfig) (store.RoomConfig, error) {
	cfg := base
	bad := errors.New(msgBadConfig)
	if err := r.ParseForm(); err != nil {
		return base, errors.New(msgBadForm)
	}
	if _, ok := r.PostForm["mode"]; ok {
		switch m := strings.TrimSpace(r.PostFormValue("mode")); m {
		case store.ModeClassic, store.ModeNoMercy:
			cfg.GameMode = m
		default:
			return base, bad
		}
	}
	if _, ok := r.PostForm["timer"]; ok {
		n, ok := formInt(r, "timer")
		if !ok || !slices.Contains(store.TimerOptions, n) {
			return base, bad
		}
		cfg.MatchTimerMinutes = n
	}
	if _, ok := r.PostForm["turn"]; ok {
		n, ok := formInt(r, "turn")
		if !ok || !slices.Contains(store.TurnTimerOptions, n) {
			return base, bad
		}
		cfg.TurnTimerSeconds = n
	}
	_, hasPenalty := r.PostForm["penalty"]
	_, hasPresent := r.PostForm["penalty_present"]
	if hasPresent && r.PostFormValue("penalty_present") != "1" {
		return base, bad
	}
	switch {
	case hasPenalty:
		if r.PostFormValue("penalty") != "1" {
			return base, bad
		}
		cfg.OutOfTurnPenalty = true
	case hasPresent:
		cfg.OutOfTurnPenalty = false
	}
	_, hasRules := r.PostForm["rules_present"]
	if hasRules && r.PostFormValue("rules_present") != "1" {
		return base, errors.New(msgBadRules)
	}
	var ok bool
	if cfg.Rule7Swap, ok = parseRuleFlag(r, "rule7", hasRules, cfg.Rule7Swap); !ok {
		return base, errors.New(msgBadRules)
	}
	if cfg.Rule0Rotate, ok = parseRuleFlag(r, "rule0", hasRules, cfg.Rule0Rotate); !ok {
		return base, errors.New(msgBadRules)
	}
	if cfg.SpecialWin, ok = parseRuleFlag(r, "special", hasRules, cfg.SpecialWin); !ok {
		return base, errors.New(msgBadRules)
	}
	if _, has := r.PostForm["players"]; has {
		n, ok := formInt(r, "players")
		if !ok || n < store.MinRoomPlayers || n > store.MaxRoomPlayers {
			return base, errors.New(msgBadCapacity)
		}
		cfg.MaxPlayers = n
	}
	return cfg, nil
}

// parseRuleFlag lee un checkbox de regla opcional: presente con "1" -> true;
// ausente con present -> false; ausente sin present -> prev. Cualquier otro
// valor es invalido (ok false).
func parseRuleFlag(r *http.Request, field string, present, prev bool) (val, ok bool) {
	if _, has := r.PostForm[field]; has {
		if r.PostFormValue(field) != "1" {
			return prev, false
		}
		return true, true
	}
	if present {
		return false, true
	}
	return prev, true
}

// homeError responde un error de los formularios de inicio: flash para htmx
// o la pagina home con el error para navegadores sin JS.
func (s *Server) homeError(w http.ResponseWriter, r *http.Request, msg, code string) {
	if isHTMX(r) {
		s.flash(w, r, http.StatusOK, msg)
		return
	}
	if c, ok := parseCode(code); ok {
		code = c
	} else {
		code = ""
	}
	data := homeData(r, msg, code)
	if code != "" {
		s.addInvite(r, &data)
	}
	s.renderPage(w, r, http.StatusBadRequest, "home", data)
}

// handleCreateRoom crea una sala con la sesion como anfitrion.
func (s *Server) handleCreateRoom(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.homeError(w, r, msgBadForm, "")
		return
	}
	name, err := parseName(r.PostFormValue("name"))
	if err != nil {
		s.homeError(w, r, err.Error(), "")
		return
	}
	cfg, err := parseRoomConfig(r, store.DefaultRoomConfig())
	if err != nil {
		s.homeError(w, r, err.Error(), "")
		return
	}
	sess := sessionFrom(r)
	for range 10 {
		room, host, err := s.st.CreateRoom(r.Context(), newRoomCode(), sess.ID, name, cfg)
		if errors.Is(err, store.ErrConflict) {
			continue
		}
		if errors.Is(err, store.ErrInvalidConfig) {
			s.homeError(w, r, msgBadConfig, "")
			return
		}
		if err != nil {
			s.log.Printf("web: crear sala: %v", err)
			s.homeError(w, r, msgInternal, "")
			return
		}
		s.applyRememberedAvatar(r, room.ID, host.ID)
		s.rememberName(w, name)
		if r.PostFormValue("quick") == "bots" {
			s.quickPlay(r.Context(), room)
		}
		redirect(w, r, "/r/"+room.Code)
		return
	}
	s.log.Printf("web: crear sala: no se encontro un codigo libre")
	s.homeError(w, r, msgInternal, "")
}

// quickPlay ("Jugar contra bots", v8): completa la sala recien creada con
// quickBots bots (sin pasar la capacidad) y empieza la partida. Si algo
// falla, la sala queda en espera y el anfitrion sigue desde el lobby.
func (s *Server) quickPlay(ctx context.Context, room store.Room) {
	for range min(quickBots, room.Config.MaxPlayers-1) {
		players, err := s.st.ListPlayers(ctx, room.ID)
		if err != nil {
			s.log.Printf("web: jugar contra bots: %v", err)
			return
		}
		if msg, err := s.addBot(ctx, room, players); err != nil || msg != "" {
			s.log.Printf("web: jugar contra bots: %v %s", err, msg)
			return
		}
	}
	if msg, err := s.beginGame(ctx, room, store.RoundVote{}); err != nil || msg != "" {
		s.log.Printf("web: jugar contra bots: %v %s", err, msg)
	}
}

// handleJoin incorpora al jugador en espera o reserva plaza para la próxima ronda.
func (s *Server) handleJoin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.homeError(w, r, msgBadForm, "")
		return
	}
	rawCode := r.PostFormValue("code")
	name, err := parseName(r.PostFormValue("name"))
	if err != nil {
		s.homeError(w, r, err.Error(), rawCode)
		return
	}
	// El dialogo de unirse trae el avatar elegido (av=1); sin el se usa el
	// recordado.
	pickAv := r.PostFormValue("av") == "1"
	icon, color, err := parseAvatar(r.PostFormValue("icon"), r.PostFormValue("color"))
	if pickAv && err != nil {
		s.homeError(w, r, err.Error(), rawCode)
		return
	}
	code, ok := parseCode(rawCode)
	if !ok {
		s.homeError(w, r, msgBadCode, "")
		return
	}
	ctx := r.Context()
	room, err := s.st.GetRoomByCode(ctx, code)
	if errors.Is(err, store.ErrNotFound) {
		s.homeError(w, r, msgNoRoom, code)
		return
	}
	if err != nil {
		s.log.Printf("web: unirse: %v", err)
		s.homeError(w, r, msgInternal, code)
		return
	}
	sess := sessionFrom(r)
	if _, err := s.st.GetPlayerBySession(ctx, room.ID, sess.ID); err == nil {
		redirect(w, r, "/r/"+room.Code) // ya es miembro
		return
	}
	if next := r.PostFormValue("next"); next != "" {
		id, err := strconv.ParseInt(next, 10, 64)
		if err != nil || id <= 0 {
			s.homeError(w, r, msgConflict, code)
			return
		}
		if !pickAv {
			icon, color, _ = rememberedAvatar(r)
		}
		p := store.Player{RoomID: room.ID, SessionID: sess.ID, Name: name, AvatarIcon: icon, AvatarColor: color}
		err = s.st.ReserveSeat(ctx, id, p, false)
		switch {
		case errors.Is(err, store.ErrNameTaken):
			s.homeError(w, r, msgNameTaken, code)
			return
		case errors.Is(err, store.ErrRoomFull):
			s.homeError(w, r, msgRoomFull, code)
			return
		case errors.Is(err, store.ErrConflict):
			s.homeError(w, r, msgConflict, code)
			return
		case err != nil:
			s.internalError(w, r, err)
			return
		}
		s.rememberName(w, name)
		s.rememberAvatar(w, icon, color)
		s.hub.Notify(room.ID)
		redirect(w, r, "/r/"+room.Code)
		return
	}
	joined, err := s.st.AddPlayer(ctx, room.ID, sess.ID, name, false, store.MaxRoomPlayers)
	switch {
	case err == nil && pickAv:
		if err := s.st.SetPlayerAvatar(ctx, room.ID, joined.ID, icon, color); err != nil {
			s.log.Printf("web: avatar al unirse: %v", err)
		}
		s.rememberAvatar(w, icon, color)
	case err == nil:
		s.applyRememberedAvatar(r, room.ID, joined.ID)
	case errors.Is(err, store.ErrConflict):
		redirect(w, r, "/r/"+room.Code)
		return
	case errors.Is(err, store.ErrRoomFull):
		redirect(w, r, "/r/"+room.Code) // v7: llena: se mira como espectador
		return
	case errors.Is(err, store.ErrNameTaken):
		s.homeError(w, r, msgNameTaken, code)
		return
	case errors.Is(err, store.ErrRoomStarted):
		s.rememberName(w, name)
		if pickAv {
			s.rememberAvatar(w, icon, color)
		}
		redirect(w, r, "/r/"+room.Code)
		return
	default:
		s.log.Printf("web: unirse: %v", err)
		s.homeError(w, r, msgInternal, code)
		return
	}
	s.rememberName(w, name)
	s.hub.Notify(room.ID)
	redirect(w, r, "/r/"+room.Code)
}

// handleRoom muestra la pagina de la sala a sus miembros.
func (s *Server) handleRoom(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	code, ok := parseCode(r.PathValue("code"))
	if !ok {
		s.renderPage(w, r, http.StatusNotFound, "home", homeData(r, msgBadCode, ""))
		return
	}
	room, err := s.st.GetRoomByCode(ctx, code)
	if errors.Is(err, store.ErrNotFound) {
		s.renderPage(w, r, http.StatusNotFound, "home", homeData(r, msgNoRoom, ""))
		return
	}
	if err != nil {
		s.pageError(w, r, err)
		return
	}
	me, err := s.st.GetPlayerBySession(ctx, room.ID, sessionFrom(r).ID)
	if errors.Is(err, store.ErrNotFound) {
		// v7: si la sala espera y tiene lugar, al formulario para unirse;
		// llena o en juego, se mira en vivo como espectador.
		if room.Status == store.RoomLobby {
			players, err := s.st.ListPlayers(ctx, room.ID)
			if err != nil {
				s.pageError(w, r, err)
				return
			}
			if len(players) < store.MaxRoomPlayers {
				http.Redirect(w, r, "/?code="+url.QueryEscape(room.Code), http.StatusSeeOther)
				return
			}
		}
		s.spectatorPage(w, r, room)
		return
	}
	if err != nil {
		s.pageError(w, r, err)
		return
	}
	board, err := s.buildBoard(ctx, room, me)
	if err != nil {
		s.pageError(w, r, err)
		return
	}
	s.renderPage(w, r, http.StatusOK, "room", view.RoomPage{
		RoomCode: room.Code, MyName: me.Name, Board: board,
		Emojis: chatEmojis, Quick: chatQuick,
		Help: helpData, Avatar: avatarPicker(room.Code, me),
	})
	if room.Status == store.RoomPlaying {
		s.bots.Kick(room.ID) // por si el servidor se reinicio en el turno de un bot
	}
}

// spectatorPage muestra la sala a quien no es miembro (v7): mismo tablero
// en vivo por SSE, sin manos, sin acciones y con el chat solo de lectura.
func (s *Server) spectatorPage(w http.ResponseWriter, r *http.Request, room store.Room) {
	me := spectator
	me.SessionID = sessionFrom(r).ID
	board, err := s.buildBoard(r.Context(), room, me)
	if err != nil {
		s.pageError(w, r, err)
		return
	}
	s.renderPage(w, r, http.StatusOK, "room", view.RoomPage{
		RoomCode: room.Code, Board: board, Spectator: true, Help: helpData,
	})
}

// pageError registra un error interno en una pagina completa.
func (s *Server) pageError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Printf("web: %s %s: %v", r.Method, r.URL.Path, err)
	http.Error(w, "error interno", http.StatusInternalServerError)
}

// ---------- miembros y tablero ----------

// viewer carga la sala del path y el jugador de la sesion; quien no es
// miembro recibe el espectador (Seat -1) (v7). Si falla, ya escribio la
// respuesta (flash) y devuelve ok=false.
func (s *Server) viewer(w http.ResponseWriter, r *http.Request) (store.Room, store.Player, bool) {
	code, ok := parseCode(r.PathValue("code"))
	if !ok {
		s.flash(w, r, http.StatusNotFound, msgBadCode)
		return store.Room{}, store.Player{}, false
	}
	room, err := s.st.GetRoomByCode(r.Context(), code)
	if errors.Is(err, store.ErrNotFound) {
		s.flash(w, r, http.StatusNotFound, msgNoRoom)
		return store.Room{}, store.Player{}, false
	}
	if err != nil {
		s.internalError(w, r, err)
		return store.Room{}, store.Player{}, false
	}
	me, err := s.st.GetPlayerBySession(r.Context(), room.ID, sessionFrom(r).ID)
	if errors.Is(err, store.ErrNotFound) {
		me = spectator
		me.SessionID = sessionFrom(r).ID
		return room, me, true
	}
	if err != nil {
		s.internalError(w, r, err)
		return store.Room{}, store.Player{}, false
	}
	return room, me, true
}

// member carga la sala del path y el jugador de la sesion. Si falla, ya
// escribio la respuesta (flash) y devuelve ok=false.
func (s *Server) member(w http.ResponseWriter, r *http.Request) (store.Room, store.Player, bool) {
	code, ok := parseCode(r.PathValue("code"))
	if !ok {
		s.flash(w, r, http.StatusNotFound, msgBadCode)
		return store.Room{}, store.Player{}, false
	}
	room, err := s.st.GetRoomByCode(r.Context(), code)
	if errors.Is(err, store.ErrNotFound) {
		s.flash(w, r, http.StatusNotFound, msgNoRoom)
		return store.Room{}, store.Player{}, false
	}
	if err != nil {
		s.internalError(w, r, err)
		return store.Room{}, store.Player{}, false
	}
	me, err := s.st.GetPlayerBySession(r.Context(), room.ID, sessionFrom(r).ID)
	if errors.Is(err, store.ErrNotFound) {
		s.flash(w, r, http.StatusForbidden, msgNotMember)
		return store.Room{}, store.Player{}, false
	}
	if err != nil {
		s.internalError(w, r, err)
		return store.Room{}, store.Player{}, false
	}
	return room, me, true
}

// respondBoard responde el fragmento "board" personalizado para me, mas el
// borrado out-of-band del flash.
func (s *Server) respondBoard(w http.ResponseWriter, r *http.Request, roomCode string, me store.Player) {
	s.respondBoardFlash(w, r, roomCode, me, "")
}

// respondBoardFlash es respondBoard con un mensaje out-of-band en #flash
// (vacio = limpiar el mensaje anterior).
func (s *Server) respondBoardFlash(w http.ResponseWriter, r *http.Request, roomCode string, me store.Player, msg string) {
	ctx := r.Context()
	room, err := s.st.GetRoomByCode(ctx, roomCode)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	board, err := s.buildBoard(ctx, room, me)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	body, err := s.render("board", board)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if msg == "" {
		body = append(body, flashClear...)
	} else {
		fl, err := s.render("flash", msg)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		body = append(body, "\n<div id=\"flash\" hx-swap-oob=\"innerHTML\">"...)
		body = append(body, fl...)
		body = append(body, "</div>\n"...)
	}
	writeHTML(w, http.StatusOK, body)
}

// ---------- sala de espera ----------

// handleAddBot agrega un bot (solo anfitrion, en espera).
func (s *Server) handleAddBot(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	if me.ID != room.HostPlayerID {
		s.flash(w, r, http.StatusOK, msgOnlyHost)
		return
	}
	if room.Status != store.RoomLobby {
		s.flash(w, r, http.StatusOK, msgStarted)
		return
	}
	ctx := r.Context()
	players, err := s.st.ListPlayers(ctx, room.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if len(players) >= room.Config.MaxPlayers {
		s.flash(w, r, http.StatusOK, msgRoomFull)
		return
	}
	if msg, err := s.addBot(ctx, room, players); err != nil {
		s.internalError(w, r, err)
		return
	} else if msg != "" {
		s.flash(w, r, http.StatusOK, msg)
		return
	}
	s.hub.Notify(room.ID)
	s.respondBoard(w, r, room.Code, me)
}

// handleConfig cambia la configuracion de la sala (solo anfitrion, con la
// sala en espera o con la partida terminada). Un miembro que no es anfitrion
// recibe 403 y un formulario invalido 400 (flash en ambos casos; htmx hace el
// swap de 4xx sobre #flash segun htmx-config).
func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	if me.ID != room.HostPlayerID {
		s.flash(w, r, http.StatusForbidden, msgOnlyHost)
		return
	}
	if room.Status == store.RoomPlaying {
		s.flash(w, r, http.StatusOK, msgStarted)
		return
	}
	cfg, err := parseRoomConfig(r, room.Config)
	if err != nil {
		s.flash(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if cfg.MaxPlayers < room.Config.MaxPlayers {
		players, err := s.st.ListPlayers(r.Context(), room.ID)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if len(players) > cfg.MaxPlayers {
			s.flash(w, r, http.StatusOK, msgCapacityLow)
			return
		}
	}
	_, err = s.st.UpdateRoomConfig(r.Context(), room.ID, cfg)
	switch {
	case err == nil:
	case errors.Is(err, store.ErrRoomStarted):
		s.flash(w, r, http.StatusOK, msgStarted)
		return
	case errors.Is(err, store.ErrInvalidConfig):
		s.flash(w, r, http.StatusOK, msgBadConfig)
		return
	default:
		s.internalError(w, r, err)
		return
	}
	s.hub.Notify(room.ID)
	s.respondBoard(w, r, room.Code, me)
}

// handleTheme cambia el diseno de la mesa (v11). Solo el anfitrion; vale en
// la sala de espera y durante la partida, y todos lo ven por SSE.
func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	if me.ID != room.HostPlayerID {
		s.flash(w, r, http.StatusForbidden, msgOnlyHost)
		return
	}
	_, err := s.st.SetRoomTheme(r.Context(), room.ID, r.PostFormValue("theme"))
	switch {
	case err == nil:
	case errors.Is(err, store.ErrInvalidConfig):
		s.flash(w, r, http.StatusBadRequest, msgBadTheme)
		return
	default:
		s.internalError(w, r, err)
		return
	}
	s.hub.Notify(room.ID)
	s.respondBoard(w, r, room.Code, me)
}

// addBot sienta el siguiente bot libre de botNames. Devuelve un mensaje
// para el usuario (sala llena, empezada, sin nombres) o un error interno.
func (s *Server) addBot(ctx context.Context, room store.Room, players []store.Player) (string, error) {
	used := map[string]bool{}
	for _, p := range players {
		used[strings.ToLower(p.Name)] = true
	}
	for _, name := range botNames {
		if used[strings.ToLower(name)] {
			continue
		}
		_, err := s.st.AddPlayer(ctx, room.ID, 0, name, true, room.Config.MaxPlayers)
		switch {
		case errors.Is(err, store.ErrNameTaken):
			continue
		case errors.Is(err, store.ErrRoomFull):
			return msgRoomFull, nil
		case errors.Is(err, store.ErrRoomStarted):
			return msgStarted, nil
		case err != nil:
			return "", err
		}
		return "", nil
	}
	return msgNoBotNames, nil
}

// handleStart inicia la primera partida (solo anfitrion, en espera).
func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	if me.ID != room.HostPlayerID {
		s.flash(w, r, http.StatusOK, msgOnlyHost)
		return
	}
	if room.Status != store.RoomLobby {
		s.flash(w, r, http.StatusOK, msgStarted)
		return
	}
	s.startGame(w, r, room, me, store.RoundVote{})
}

// El denominador se fija con los participantes de la ronda cerrada.
// Desconectar, abrir dos pestañas o reservar un lugar no lo modifica.
func rematchNeeded(g *engine.Game) int {
	voters := 0
	for _, p := range g.Players {
		if !p.IsBot && p.Exit != engine.Expelled {
			voters++
		}
	}
	return voters/2 + 1
}

func (s *Server) handleRematch(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	if room.Status != store.RoomFinished {
		s.flash(w, r, http.StatusOK, msgNotFinished)
		return
	}
	game, g, err := s.loadGame(r.Context(), room.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	id, err := strconv.ParseInt(r.PostFormValue("game"), 10, 64)
	if err != nil || id != game.ID || g.Phase != engine.PhaseFinished {
		s.flash(w, r, http.StatusOK, msgConflict)
		return
	}
	if me.Seat < 0 || me.Seat >= len(g.Players) || g.Players[me.Seat].Exit == engine.Expelled {
		s.flash(w, r, http.StatusForbidden, "No puedes votar en esta ronda.")
		return
	}
	s.startGame(w, r, room, me, store.RoundVote{GameID: id, PlayerID: me.ID, Needed: rematchNeeded(g), Withdraw: r.PostFormValue("withdraw") == "1"})
}

func (s *Server) startGame(w http.ResponseWriter, r *http.Request, room store.Room, me store.Player, vote store.RoundVote) {
	msg, err := s.beginGame(r.Context(), room, vote)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if msg != "" {
		s.flash(w, r, http.StatusOK, msg)
		return
	}
	s.respondBoard(w, r, room.Code, me)
}

func (s *Server) beginGame(ctx context.Context, room store.Room, vote store.RoundVote) (string, error) {
	started, err := s.st.DecideRound(ctx, room.ID, vote, s.deal)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			if vote.GameID > 0 {
				return msgConflict, nil
			}
			return msgStarted, nil
		}
		if errors.Is(err, store.ErrInvalidConfig) {
			return msgBadConfig, nil
		}
		if errors.Is(err, errTooFew) {
			return msgFewPlayers, nil
		}
		if msg, ok := engineMessage(err); ok {
			return msg, nil
		}
		return "", err
	}
	s.hub.Notify(room.ID)
	if started {
		s.bots.Kick(room.ID)
	}
	return "", nil
}

var errTooFew = errors.New(msgFewPlayers)

// deal solo usa los datos de la transacción. No vuelve a consultar SQLite.
func (s *Server) deal(cfg store.RoomConfig, players []store.Player) ([]byte, []store.NewEvent, store.ClockState, error) {
	if len(players) < engine.MinPlayers {
		return nil, nil, store.ClockState{}, errTooFew
	}
	inits := make([]engine.PlayerInit, len(players))
	for i, p := range players {
		if p.Seat != i {
			return nil, nil, store.ClockState{}, fmt.Errorf("asientos no consecutivos en sala %d", p.RoomID)
		}
		inits[i] = engine.PlayerInit{Name: p.Name, IsBot: p.IsBot}
	}
	opts := engine.Options{
		Mode: engine.Mode(cfg.GameMode), OutOfTurnPenalty: cfg.OutOfTurnPenalty,
		TimerMinutes: cfg.MatchTimerMinutes, Rule7Swap: cfg.Rule7Swap, Rule0Rotate: cfg.Rule0Rotate,
		TurnSeconds: cfg.TurnTimerSeconds, SpecialWin: cfg.SpecialWin, NowMs: s.nowMs(),
	}
	g, evs, err := engine.NewGame(inits, opts, newRNG())
	if err != nil {
		return nil, nil, store.ClockState{}, err
	}
	g.TimedUNO = true
	state, err := json.Marshal(g)
	return state, toStoreEvents(evs), clockState(g), err
}

func (s *Server) handleCancelSeat(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.viewer(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PostFormValue("game"), 10, 64)
	if err != nil || me.Seat != spectatorSeat {
		s.flash(w, r, http.StatusOK, msgConflict)
		return
	}
	err = s.st.ReserveSeat(r.Context(), id, store.Player{RoomID: room.ID, SessionID: sessionFrom(r).ID}, true)
	if errors.Is(err, store.ErrConflict) {
		redirect(w, r, "/r/"+room.Code)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.hub.Notify(room.ID)
	redirect(w, r, "/r/"+room.Code)
}

// ---------- acciones de juego ----------

// handlePlay juega una carta. No exige ser el actor: si no lo es, el engine
// decide (castigo por precoz si la sala lo activa, o "no es tu turno").
func (s *Server) handlePlay(w http.ResponseWriter, r *http.Request) {
	id, ok := formInt(r, "card")
	if !ok || id == 0 {
		s.flash(w, r, http.StatusOK, msgBadCard)
		return
	}
	s.act(w, r, engine.Action{Type: engine.ActPlay, CardID: id})
}

func (s *Server) handleColor(w http.ResponseWriter, r *http.Request) {
	c := engine.Color(strings.TrimSpace(r.PostFormValue("color")))
	if !c.Valid() {
		s.flash(w, r, http.StatusOK, msgBadColor)
		return
	}
	s.act(w, r, engine.Action{Type: engine.ActChooseColor, Color: c})
}

func (s *Server) handleSwap(w http.ResponseWriter, r *http.Request) {
	t, ok := formInt(r, "target")
	if !ok {
		s.flash(w, r, http.StatusOK, msgBadTarget)
		return
	}
	s.act(w, r, engine.Action{Type: engine.ActChooseSwap, Target: t})
}

func (s *Server) handleDraw(w http.ResponseWriter, r *http.Request) {
	s.act(w, r, engine.Action{Type: engine.ActDraw})
}

func (s *Server) handlePass(w http.ResponseWriter, r *http.Request) {
	s.act(w, r, engine.Action{Type: engine.ActPass})
}

func (s *Server) handleCall(w http.ResponseWriter, r *http.Request) {
	s.act(w, r, engine.Action{Type: engine.ActCallLast})
}

func (s *Server) handleEarlyUNO(w http.ResponseWriter, r *http.Request) {
	s.act(w, r, engine.Action{Type: engine.ActEarlyUNO})
}

func (s *Server) handleAccuse(w http.ResponseWriter, r *http.Request) {
	t, ok := formInt(r, "target")
	if !ok {
		s.flash(w, r, http.StatusOK, msgBadTarget)
		return
	}
	s.act(w, r, engine.Action{Type: engine.ActAccuse, Target: t})
}

// act aplica una accion del jugador de la sesion dentro de UpdateGame. Antes
// de la accion asienta el reloj: si se acabo el tiempo, guarda el fin de
// partida (exito) y responde el board con el aviso "Se acabo el tiempo".
func (s *Server) act(w http.ResponseWriter, r *http.Request, a engine.Action) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	if room.Status == store.RoomLobby {
		s.flash(w, r, http.StatusOK, msgNotStarted)
		return
	}
	ctx := r.Context()
	game, err := s.st.GetCurrentGame(ctx, room.ID)
	if errors.Is(err, store.ErrNotFound) {
		s.flash(w, r, http.StatusOK, msgNotStarted)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	social := a.Type == engine.ActResign || a.Type == engine.ActVote
	if social || a.Type == engine.ActEarlyUNO {
		if id, ok := formInt(r, "game"); !ok || int64(id) != game.ID {
			s.flash(w, r, http.StatusOK, msgConflict)
			return
		}
	}
	var expectedVersion int64
	if a.Type == engine.ActEarlyUNO {
		expectedVersion, err = strconv.ParseInt(r.PostFormValue("version"), 10, 64)
		if err != nil || expectedVersion <= 0 {
			s.flash(w, r, http.StatusOK, msgConflict)
			return
		}
	}
	expelled := false
	a.RaceID, _ = strconv.ParseInt(r.PostFormValue("race"), 10, 64)
	rng := newRNG()
	m := &mutation{social: social, nowMs: s.nowMs(), step: func(g *engine.Game) ([]engine.Event, error) {
		events, err := g.Apply(me.Seat, a, rng)
		expelled = err == nil && a.Type == engine.ActVote && g.Players[a.Target].Exit == engine.Expelled
		return events, err
	}}
	if _, err = s.st.UpdateGameAtVersion(ctx, game.ID, expectedVersion, m.mutateFunc()); err != nil {
		s.actionError(w, r, err)
		return
	}
	if expelled {
		s.voice.expel(room.ID, a.Target)
	}
	s.hub.Notify(room.ID)
	if m.timeUp {
		s.respondBoardFlash(w, r, room.Code, me, msgTimeUp)
		return
	}
	s.bots.Kick(room.ID)
	if m.turnExpired {
		s.respondBoardFlash(w, r, room.Code, me, msgTurnTimeout)
		return
	}
	s.respondBoard(w, r, room.Code, me)
}

// actionError traduce errores de accion a un flash.
func (s *Server) actionError(w http.ResponseWriter, r *http.Request, err error) {
	if msg, ok := engineMessage(err); ok {
		s.flash(w, r, http.StatusOK, msg)
		return
	}
	if errors.Is(err, store.ErrConflict) {
		s.flash(w, r, http.StatusOK, msgConflict)
		return
	}
	s.internalError(w, r, err)
}

// engineErrors son los errores de validacion del engine que se muestran tal cual.
var engineErrors = []error{
	engine.ErrRace, engine.ErrVote, engine.ErrPlayerCount, engine.ErrGameOver, engine.ErrNotYourTurn, engine.ErrWrongPhase,
	engine.ErrCardNotOwned, engine.ErrIllegalMove, engine.ErrInvalidColor, engine.ErrInvalidTgt,
	engine.ErrCannotPass, engine.ErrCannotCall, engine.ErrNotVuln, engine.ErrEliminated,
	engine.ErrUnknownSeat, engine.ErrUnknownAct, engine.ErrInvalidMode,
}

// engineMessage devuelve el mensaje para el usuario de un error del engine
// (primera letra en mayuscula y punto final).
func engineMessage(err error) (string, bool) {
	for _, e := range engineErrors {
		if errors.Is(err, e) {
			msg := e.Error()
			if msg != "" {
				msg = strings.ToUpper(msg[:1]) + msg[1:]
			}
			return msg + ".", true
		}
	}
	return "", false
}

// toStoreEvents convierte eventos del engine a eventos del store.
func toStoreEvents(evs []engine.Event) []store.NewEvent {
	out := make([]store.NewEvent, len(evs))
	for i, e := range evs {
		out[i] = store.NewEvent{Type: string(e.Type), Seat: e.Seat, Text: e.Text}
	}
	return out
}

// loadGame lee y deserializa la partida actual de una sala.
func (s *Server) loadGame(ctx context.Context, roomID int64) (store.Game, *engine.Game, error) {
	game, err := s.st.GetCurrentGame(ctx, roomID)
	if err != nil {
		return store.Game{}, nil, err
	}
	var g engine.Game
	if err := json.Unmarshal(game.State, &g); err != nil {
		return store.Game{}, nil, fmt.Errorf("web: estado de partida corrupto: %w", err)
	}
	return game, &g, nil
}
