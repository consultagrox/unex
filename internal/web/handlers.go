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
	msgTooFast       = "Demasiadas acciones seguidas: espera unos segundos."
	msgBadCode       = "El codigo de sala debe tener 4 a 6 caracteres validos."
	msgNoRoom        = "No existe una sala con ese codigo."
	msgNotMember     = "No formas parte de esta sala."
	msgStarted       = "La partida ya empezo."
	msgNotStarted    = "La partida aun no empezo."
	msgNotFinished   = "La partida aun no termino."
	msgOnlyHost      = "Solo el anfitrion puede hacer eso."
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
	msgBadRules      = "Configuracion de sala invalida: las reglas 7 y 0 solo se activan con el valor 1."
	msgTimeUp        = "Se acabo el tiempo."
	msgAnimating     = "Espera a que terminen de repartirse las cartas."
	maxNameLen       = 16
	roomCodeLen      = 5
	roomCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
)

// botNames son los nombres de bots, en orden de uso.
var botNames = []string{
	"Bot Ana", "Bot Beto", "Bot Carla", "Bot Dani", "Bot Eva",
	"Bot Fede", "Bot Gina", "Bot Hugo", "Bot Ines", "Bot Juan",
}

// flashClear se agrega a las respuestas exitosas de los POST para limpiar el
// mensaje de error anterior (swap out-of-band de htmx sobre #flash).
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
	}
	s.renderPage(w, r, http.StatusOK, "home", data)
}

// homeData arma la pantalla de inicio con las opciones por defecto para
// crear sala.
func homeData(r *http.Request, errMsg, code string) view.Home {
	cfg := store.DefaultRoomConfig()
	return view.Home{
		Error:            errMsg,
		Name:             rememberedName(r),
		Code:             code,
		ModeOptions:      modeOptions(cfg.GameMode),
		TimerOptions:     timerOptions(cfg.MatchTimerMinutes),
		TurnOptions:      turnOptions(cfg.TurnSeconds),
		OutOfTurnPenalty: cfg.OutOfTurnPenalty,
		Rule7Swap:        cfg.Rule7Swap,
		Rule0Rotate:      cfg.Rule0Rotate,
	}
}

// parseRoomConfig lee la configuracion de sala del formulario sobre base:
//
//	mode    "classic" | "no_mercy" (ausente -> base)
//	timer   uno de store.TimerOptions (ausente -> base)
//	turn    uno de store.TurnOptions, segundos por turno (ausente -> base)
//	penalty "1" activa el castigo por precoz. Un checkbox desmarcado no se
//	        envia: el castigo se apaga solo si viene penalty_present=1 sin
//	        penalty; si no viene ninguno de los dos se conserva base.
//	rule7   "1" activa la regla opcional "7 intercambia mano" (v4).
//	rule0   "1" activa la regla opcional "0 rota manos" (v4). Igual que
//	        penalty: con rules_present=1 el campo ausente apaga la regla;
//	        sin rules_present se conserva base.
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
		if !ok || !slices.Contains(store.TurnOptions, n) {
			return base, bad
		}
		cfg.TurnSeconds = n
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
	s.renderPage(w, r, http.StatusBadRequest, "home", homeData(r, msg, code))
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
		room, _, err := s.st.CreateRoom(r.Context(), newRoomCode(), sess.ID, name, cfg)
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
		s.rememberName(w, name)
		redirect(w, r, "/r/"+room.Code)
		return
	}
	s.log.Printf("web: crear sala: no se encontro un codigo libre")
	s.homeError(w, r, msgInternal, "")
}

// handleJoin une la sesion a una sala en espera.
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
	_, err = s.st.AddPlayer(ctx, room.ID, sess.ID, name, false, engine.MaxPlayers)
	switch {
	case err == nil:
	case errors.Is(err, store.ErrConflict):
		redirect(w, r, "/r/"+room.Code)
		return
	case errors.Is(err, store.ErrRoomFull):
		s.homeError(w, r, msgRoomFull, code)
		return
	case errors.Is(err, store.ErrNameTaken):
		s.homeError(w, r, msgNameTaken, code)
		return
	case errors.Is(err, store.ErrRoomStarted):
		s.homeError(w, r, msgStarted, code)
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
		if room.Status == store.RoomLobby {
			http.Redirect(w, r, "/?code="+url.QueryEscape(room.Code), http.StatusSeeOther)
			return
		}
		s.renderPage(w, r, http.StatusOK, "home", homeData(r, msgStarted, ""))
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
	s.renderPage(w, r, http.StatusOK, "room", view.RoomPage{RoomCode: room.Code, MyName: me.Name, Board: board})
	if room.Status == store.RoomPlaying {
		s.bots.Kick(room.ID) // por si el servidor se reinicio en el turno de un bot
	}
}

// pageError registra un error interno en una pagina completa.
func (s *Server) pageError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Printf("web: %s %s: %v", r.Method, r.URL.Path, err)
	http.Error(w, "error interno", http.StatusInternalServerError)
}

// ---------- miembros y tablero ----------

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
	if len(players) >= engine.MaxPlayers {
		s.flash(w, r, http.StatusOK, msgRoomFull)
		return
	}
	used := map[string]bool{}
	for _, p := range players {
		used[strings.ToLower(p.Name)] = true
	}
	added := false
	for _, name := range botNames {
		if used[strings.ToLower(name)] {
			continue
		}
		_, err := s.st.AddPlayer(ctx, room.ID, 0, name, true, engine.MaxPlayers)
		if errors.Is(err, store.ErrNameTaken) {
			continue
		}
		if errors.Is(err, store.ErrRoomFull) {
			s.flash(w, r, http.StatusOK, msgRoomFull)
			return
		}
		if errors.Is(err, store.ErrRoomStarted) {
			s.flash(w, r, http.StatusOK, msgStarted)
			return
		}
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		added = true
		break
	}
	if !added {
		s.flash(w, r, http.StatusOK, msgNoBotNames)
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
	// Con la partida terminada, reglas nuevas reinician la votacion de
	// revancha: cada uno acepta lo que se va a jugar.
	if room.Status == store.RoomFinished {
		err := s.mutateFinished(r.Context(), room.ID, func(g *engine.Game) error {
			g.ResetRematch()
			return nil
		})
		if err != nil && !errors.Is(err, engine.ErrNotFinished) && !errors.Is(err, store.ErrNotFound) {
			s.internalError(w, r, err)
			return
		}
	}
	s.hub.Notify(room.ID)
	s.respondBoard(w, r, room.Code, me)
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
	s.startGame(w, r, room, me)
}

// handleRematch registra el voto de revancha del jugador (vote=no lo
// retira). Cuando aceptan todos (los bots aceptan solos) empieza una partida
// nueva con los mismos jugadores.
func (s *Server) handleRematch(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	if room.Status != store.RoomFinished {
		s.flash(w, r, http.StatusOK, msgNotFinished)
		return
	}
	yes := r.PostFormValue("vote") != "no"
	ready := false
	err := s.mutateFinished(r.Context(), room.ID, func(g *engine.Game) error {
		var err error
		ready, err = g.VoteRematch(me.Seat, yes, s.nowMs())
		if err == nil && g.RematchUntilMs > 0 {
			s.watchRematch(room.ID, room.Code)
		}
		return err
	})
	switch {
	case err == nil:
	case errors.Is(err, engine.ErrNotFinished):
		s.flash(w, r, http.StatusOK, msgNotFinished)
		return
	default:
		s.actionError(w, r, err)
		return
	}
	if ready {
		s.watchRematch(room.ID, "")
		s.startGame(w, r, room, me)
		return
	}
	s.hub.Notify(room.ID)
	s.respondBoard(w, r, room.Code, me)
}

// watchRematch anota una sala con votacion de revancha abierta (code "" la
// olvida).
func (s *Server) watchRematch(roomID int64, code string) {
	s.rematchMu.Lock()
	defer s.rematchMu.Unlock()
	if code != "" {
		s.rematches[roomID] = code
	} else {
		delete(s.rematches, roomID)
	}
}

// checkRematches es la pasada del vigilante sobre las votaciones de
// revancha: al vencer el plazo empieza la partida con quienes aceptaron (el
// resto sale de la sala) o, si no llegan a dos, la votacion se reinicia.
// Devuelve cuantas salas cambio.
func (s *Server) checkRematches(ctx context.Context) int {
	s.rematchMu.Lock()
	codes := make(map[int64]string, len(s.rematches))
	for id, code := range s.rematches {
		codes[id] = code
	}
	s.rematchMu.Unlock()
	changed := 0
	for id, code := range codes {
		if ctx.Err() != nil {
			return changed
		}
		done, err := s.resolveRematch(ctx, id, code)
		if err != nil {
			if ctx.Err() == nil {
				s.log.Printf("web: revancha sala %d: %v", id, err)
			}
			continue
		}
		if done {
			changed++
		}
	}
	return changed
}

// resolveRematch resuelve la votacion de la sala si vencio su plazo.
func (s *Server) resolveRematch(ctx context.Context, roomID int64, code string) (bool, error) {
	room, err := s.st.GetRoomByCode(ctx, code)
	if errors.Is(err, store.ErrNotFound) {
		s.watchRematch(roomID, "")
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if room.Status != store.RoomFinished {
		s.watchRematch(roomID, "")
		return false, nil
	}
	_, g, err := s.loadGame(ctx, roomID)
	if err != nil {
		return false, err
	}
	if g.RematchUntilMs == 0 {
		s.watchRematch(roomID, "")
		return false, nil
	}
	if !g.RematchDue(s.nowMs()) {
		return false, nil
	}
	s.watchRematch(roomID, "")
	keep := g.RematchKeep()
	if len(keep) < engine.MinPlayers {
		// Nadie mas acepto: no hay revancha y la votacion vuelve a empezar.
		err := s.mutateFinished(ctx, roomID, func(g *engine.Game) error {
			g.ResetRematch()
			g.RematchFailed = true
			return nil
		})
		if err != nil && !errors.Is(err, engine.ErrNotFinished) {
			return false, err
		}
		s.hub.Notify(roomID)
		return true, nil
	}
	if len(keep) < len(g.Players) {
		players, err := s.st.ListPlayers(ctx, roomID)
		if err != nil {
			return false, err
		}
		seats := make(map[int]bool, len(keep))
		for _, seat := range keep {
			seats[seat] = true
		}
		var ids []int64
		for _, p := range players {
			if seats[p.Seat] {
				ids = append(ids, p.ID)
			}
		}
		if room, err = s.st.KeepPlayers(ctx, roomID, ids); err != nil {
			if errors.Is(err, store.ErrConflict) {
				return false, nil // otra peticion ya arranco la revancha
			}
			return false, err
		}
	}
	if _, err := s.beginGame(ctx, room); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return false, nil
		}
		return false, err
	}
	s.hub.Notify(roomID)
	s.bots.Kick(roomID)
	return true, nil
}

// mutateFinished cambia el estado de la partida terminada de la sala (votos
// de revancha). Si la partida ya no esta terminada devuelve ErrNotFinished.
func (s *Server) mutateFinished(ctx context.Context, roomID int64, fn func(g *engine.Game) error) error {
	game, err := s.st.GetCurrentGame(ctx, roomID)
	if err != nil {
		return err
	}
	_, err = s.st.UpdateGame(ctx, game.ID, func(state []byte) (store.MutateResult, error) {
		var g engine.Game
		if err := json.Unmarshal(state, &g); err != nil {
			return store.MutateResult{}, fmt.Errorf("web: estado de partida corrupto: %w", err)
		}
		if g.Phase != engine.PhaseFinished {
			return store.MutateResult{}, engine.ErrNotFinished
		}
		if err := fn(&g); err != nil {
			return store.MutateResult{}, err
		}
		next, err := json.Marshal(&g)
		if err != nil {
			return store.MutateResult{}, err
		}
		return store.MutateResult{State: next, Finished: true, Winner: g.Winner, Clock: clockState(&g)}, nil
	})
	return err
}

// startGame crea el estado inicial con el engine, lo persiste y responde la
// mesa (o el flash del motivo por el que no pudo empezar).
func (s *Server) startGame(w http.ResponseWriter, r *http.Request, room store.Room, me store.Player) {
	msg, err := s.beginGame(r.Context(), room)
	switch {
	case err != nil && errors.Is(err, store.ErrConflict):
		s.flash(w, r, http.StatusOK, msgStarted)
		return
	case err != nil && errors.Is(err, store.ErrInvalidConfig):
		s.flash(w, r, http.StatusOK, msgBadConfig)
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	case msg != "":
		s.flash(w, r, http.StatusOK, msg)
		return
	}
	s.hub.Notify(room.ID)
	s.bots.Kick(room.ID)
	s.respondBoard(w, r, room.Code, me)
}

// beginGame crea y guarda la partida nueva de la sala con sus jugadores
// actuales. msg no vacio = no se pudo empezar por un motivo para el usuario.
func (s *Server) beginGame(ctx context.Context, room store.Room) (msg string, err error) {
	players, err := s.st.ListPlayers(ctx, room.ID)
	if err != nil {
		return "", err
	}
	if len(players) < engine.MinPlayers {
		return msgFewPlayers, nil
	}
	inits := make([]engine.PlayerInit, len(players))
	for i, p := range players {
		if p.Seat != i {
			return "", fmt.Errorf("asientos no consecutivos en sala %d", room.ID)
		}
		inits[i] = engine.PlayerInit{Name: p.Name, IsBot: p.IsBot}
	}
	cfg := room.Config
	opts := engine.Options{
		Mode:             engine.Mode(cfg.GameMode),
		OutOfTurnPenalty: cfg.OutOfTurnPenalty,
		TimerMinutes:     cfg.MatchTimerMinutes,
		Rule7Swap:        cfg.Rule7Swap,
		Rule0Rotate:      cfg.Rule0Rotate,
		TurnSeconds:      cfg.TurnSeconds,
		NowMs:            s.nowMs(),
	}
	g, evs, err := engine.NewGame(inits, opts, newRNG())
	if err != nil {
		if m, ok := engineMessage(err); ok {
			return m, nil
		}
		return "", err
	}
	state, err := json.Marshal(g)
	if err != nil {
		return "", err
	}
	_, err = s.st.StartGame(ctx, room.ID, state, toStoreEvents(evs), string(g.GameMode()), clockState(g))
	return "", err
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
	rng := newRNG()
	m := &mutation{nowMs: s.nowMs(), step: func(g *engine.Game) ([]engine.Event, error) {
		// Mientras se anima un robo multiple nadie actua: el siguiente turno
		// empieza cuando las cartas terminan de llegar (igual que los bots).
		if g.Paused(g.Clock.RefMs) {
			return nil, errAnimating
		}
		return g.Apply(me.Seat, a, rng)
	}}
	if _, err = s.st.UpdateGame(ctx, game.ID, m.mutateFunc()); err != nil {
		if errors.Is(err, errAnimating) {
			s.flash(w, r, http.StatusOK, msgAnimating)
			return
		}
		s.actionError(w, r, err)
		return
	}
	s.hub.Notify(room.ID)
	if m.timeUp {
		s.respondBoardFlash(w, r, room.Code, me, msgTimeUp)
		return
	}
	s.bots.Kick(room.ID)
	s.respondBoard(w, r, room.Code, me)
}

// errAnimating: accion rechazada durante la pausa de un robo multiple.
var errAnimating = errors.New("web: accion durante la animacion de robo")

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
	engine.ErrPlayerCount, engine.ErrGameOver, engine.ErrNotYourTurn, engine.ErrWrongPhase,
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
