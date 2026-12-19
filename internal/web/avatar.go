package web

import (
	"errors"
	"net/http"
	"strings"

	"avalancha/internal/store"
	"avalancha/internal/view"
)

// Avatares (v6): cada jugador elige un icono y un color de una lista fija.
// En la base se guardan solo las claves ASCII; los emojis viven aca,
// escritos como escapes para que el codigo siga siendo ASCII.

type avatarIcon struct{ key, emoji, label string }

var avatarIcons = []avatarIcon{
	{"bull", "\U0001F402", "Toro"},
	{"fox", "\U0001F98A", "Zorro"},
	{"bear", "\U0001F43B", "Oso"},
	{"panda", "\U0001F43C", "Panda"},
	{"koala", "\U0001F428", "Koala"},
	{"tiger", "\U0001F42F", "Tigre"},
	{"lion", "\U0001F981", "Le\u00f3n"},
	{"frog", "\U0001F438", "Rana"},
	{"monkey", "\U0001F435", "Mono"},
	{"penguin", "\U0001F427", "Ping\u00fcino"},
	{"owl", "\U0001F989", "B\u00faho"},
	{"wolf", "\U0001F43A", "Lobo"},
	{"cat", "\U0001F431", "Gato"},
	{"unicorn", "\U0001F984", "Unicornio"},
	{"octopus", "\U0001F419", "Pulpo"},
	{"dragon", "\U0001F432", "Drag\u00f3n"},
	{"alien", "\U0001F47D", "Alien"},
	{"robot", "\U0001F916", "Robot"},
	{"snowman", "\u26C4", "Mu\u00f1eco de nieve"},
}

type avatarColor struct{ key, label string }

// avatarColors: el CSS define .avc-<key> con --av-bg (texto blanco AA).
var avatarColors = []avatarColor{
	{"red", "Rojo"},
	{"orange", "Naranja"},
	{"amber", "Ambar"},
	{"green", "Verde"},
	{"teal", "Turquesa"},
	{"blue", "Azul"},
	{"indigo", "Indigo"},
	{"violet", "Violeta"},
	{"pink", "Rosa"},
	{"slate", "Gris"},
}

const avatarCookie = "ava" // ultimo avatar elegido: "icono.color"

var errBadAvatar = errors.New("Avatar invalido.")

func avatarEmoji(key string) string {
	for _, a := range avatarIcons {
		if a.key == key {
			return a.emoji
		}
	}
	return ""
}

func validColor(key string) bool {
	for _, c := range avatarColors {
		if c.key == key {
			return true
		}
	}
	return false
}

// parseAvatar valida un par de claves (vacio = por defecto).
func parseAvatar(icon, color string) (string, string, error) {
	if icon != "" && avatarEmoji(icon) == "" {
		return "", "", errBadAvatar
	}
	if color != "" && !validColor(color) {
		return "", "", errBadAvatar
	}
	return icon, color, nil
}

// viewAvatar resuelve las claves guardadas (las desconocidas se ignoran).
func viewAvatar(icon, color string) view.Avatar {
	av := view.Avatar{Icon: avatarEmoji(icon)}
	if av.Icon != "" {
		av.Key = icon
	}
	if validColor(color) {
		av.Color = color
	}
	return av
}

func playerAvatar(p store.Player) view.Avatar { return viewAvatar(p.AvatarIcon, p.AvatarColor) }

// avatarFor es el avatar a mostrar: los bots conservan su avatar propio.
func avatarFor(p store.Player) view.Avatar {
	if p.IsBot {
		return view.Avatar{}
	}
	return playerAvatar(p)
}

// avatarsBySeat indexa el avatar de cada jugador humano por asiento (los
// bots conservan su avatar propio).
func avatarsBySeat(players []store.Player) map[int]view.Avatar {
	out := make(map[int]view.Avatar, len(players))
	for _, p := range players {
		out[p.Seat] = avatarFor(p)
	}
	return out
}

// applyAvatars pone el avatar de cada asiento en la mesa.
func applyAvatars(t *view.Table, players []store.Player) {
	av := avatarsBySeat(players)
	t.Me.Av = av[t.Me.Seat]
	for i := range t.Opponents {
		t.Opponents[i].Av = av[t.Opponents[i].Seat]
	}
	for i := range t.SwapTargets {
		t.SwapTargets[i].Av = av[t.SwapTargets[i].Seat]
	}
}

// avatarPicker arma el selector del avatar propio.
func avatarPicker(code string, me store.Player) view.AvatarPicker {
	return avatarPickerFor(code, me.Name, me.Seat, me.AvatarIcon, me.AvatarColor)
}

// avatarPickerFor arma el selector para un nombre, asiento y claves dadas
// (tambien antes de unirse, con el avatar recordado).
func avatarPickerFor(code, name string, seat int, icon, color string) view.AvatarPicker {
	p := view.AvatarPicker{RoomCode: code, Name: name, Seat: seat, Av: viewAvatar(icon, color)}
	p.Icons = append(p.Icons, view.AvatarOption{Key: "", Label: "Inicial del nombre", Selected: p.Av.Icon == ""})
	for _, a := range avatarIcons {
		p.Icons = append(p.Icons, view.AvatarOption{Key: a.key, Emoji: a.emoji, Label: a.label, Selected: p.Av.Icon != "" && a.key == icon})
	}
	p.Colors = append(p.Colors, view.AvatarOption{Key: "", Label: "Color del asiento", Selected: p.Av.Color == ""})
	for _, c := range avatarColors {
		p.Colors = append(p.Colors, view.AvatarOption{Key: c.key, Label: c.label, Selected: c.key == p.Av.Color})
	}
	return p
}

// rememberAvatar guarda el ultimo avatar para aplicarlo en la proxima sala.
func (s *Server) rememberAvatar(w http.ResponseWriter, icon, color string) {
	http.SetCookie(w, &http.Cookie{
		Name:     avatarCookie,
		Value:    icon + "." + color,
		Path:     "/",
		MaxAge:   cookieMaxAge,
		HttpOnly: true,
		Secure:   s.opts.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// rememberedAvatar lee el avatar recordado (ok=false si falta o es invalido).
func rememberedAvatar(r *http.Request) (icon, color string, ok bool) {
	c, err := r.Cookie(avatarCookie)
	if err != nil {
		return "", "", false
	}
	icon, color, found := strings.Cut(c.Value, ".")
	if !found {
		return "", "", false
	}
	icon, color, err = parseAvatar(icon, color)
	if err != nil || (icon == "" && color == "") {
		return "", "", false
	}
	return icon, color, true
}

// homeAvatar es el selector del inicio: avatar recordado y el asiento que
// tocaria en la sala invitada (para el color por defecto).
func homeAvatar(r *http.Request, name string, seat int) view.AvatarPicker {
	icon, color, _ := rememberedAvatar(r)
	return avatarPickerFor("", name, seat, icon, color)
}

// applyRememberedAvatar pone el avatar recordado al jugador recien creado
// (crear o unirse a una sala). Un error solo se registra.
func (s *Server) applyRememberedAvatar(r *http.Request, roomID, playerID int64) {
	icon, color, ok := rememberedAvatar(r)
	if !ok {
		return
	}
	if err := s.st.SetPlayerAvatar(r.Context(), roomID, playerID, icon, color); err != nil {
		s.log.Printf("web: avatar recordado: %v", err)
	}
}

// handleAvatar cambia el avatar del jugador de la sesion (en cualquier
// momento). Responde 204: el cambio llega a todos por SSE.
func (s *Server) handleAvatar(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	icon, color, err := parseAvatar(r.PostFormValue("icon"), r.PostFormValue("color"))
	if err != nil {
		s.flash(w, r, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.st.SetPlayerAvatar(r.Context(), room.ID, me.ID, icon, color); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.rememberAvatar(w, icon, color)
	s.hub.Notify(room.ID)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
