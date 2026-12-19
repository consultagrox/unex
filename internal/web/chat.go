package web

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"avalancha/internal/store"
	"avalancha/internal/view"
)

// Chat de sala (v5): los mensajes se guardan en el store y se reparten por
// SSE (evento "chat") a todas las conexiones de la sala. Como el tablero,
// cada conexion renderiza su propia lista (para marcar los mensajes propios).

const (
	chatHistory  = 50          // mensajes que se envian al conectar
	chatBurst    = 5           // mensajes seguidos permitidos a un jugador
	chatRefill   = time.Second // cada cuanto recupera un mensaje del cupo
	chatMaxEmoji = 8           // hasta 8 emojis solos se muestran grandes
)

// Emojis del selector (por grupos, v13) y reacciones rapidas. Se escriben
// con escapes para mantener el codigo fuente en ASCII.
var (
	chatEmojis = []view.EmojiGroup{
		{Key: "faces", Label: "Caras", Emojis: []string{
			"\U0001F600", "\U0001F601", "\U0001F602", "\U0001F923", "\U0001F603", "\U0001F605",
			"\U0001F609", "\U0001F60A", "\U0001F607", "\U0001F60D", "\U0001F618", "\U0001F60E",
			"\U0001F929", "\U0001F917", "\U0001F61C", "\U0001F92D", "\U0001F92B", "\U0001F914",
			"\U0001F928", "\U0001F610", "\U0001F644", "\U0001F60F", "\U0001F62C", "\U0001F97A",
			"\U0001F62E", "\U0001F631", "\U0001F635", "\U0001F622", "\U0001F62D", "\U0001F624",
			"\U0001F621", "\U0001F92C", "\U0001F608", "\U0001F92F", "\U0001F976", "\U0001F973",
			"\U0001F634", "\U0001F921", "\U0001F47B", "\U0001F480", "\U0001F648", "\U0001F440",
		}},
		{Key: "hands", Label: "Gestos", Emojis: []string{
			"\U0001F44D", "\U0001F44E", "\U0001F44F", "\U0001F64C", "\U0001F64F", "\U0001F4AA",
			"\u270C\uFE0F", "\U0001F91E", "\U0001F44C", "\U0001F919", "\U0001F44B", "\u270B",
			"\U0001F91D", "\U0001F448", "\U0001F449", "\u261D\uFE0F",
		}},
		{Key: "game", Label: "Juego", Emojis: []string{
			"\U0001F525", "\u2764\uFE0F", "\U0001F494", "\U0001F4AF", "\u2B50", "\u26A1",
			"\u2744\uFE0F", "\u26C4", "\U0001F3D4\uFE0F", "\U0001F9CA", "\U0001F328\uFE0F", "\U0001F308",
			"\U0001F389", "\U0001F3C6", "\U0001F3AF", "\U0001F0CF", "\U0001F3B2", "\U0001F340",
			"\u23F0", "\U0001F4A3", "\U0001F680", "\U0001F4A5",
		}},
	}
	chatQuick = []string{
		"\U0001F44D", "\U0001F602", "\U0001F62E", "\U0001F621", "\U0001F525", "\U0001F44F", "\U0001F389", "\U0001F62D",
	}
)

// chatLimiter impide que un jugador inunde el chat: cubeta de chatBurst
// mensajes que recupera uno cada chatRefill.
type chatLimiter struct {
	mu      sync.Mutex
	buckets map[int64]*chatBucket
}

type chatBucket struct {
	tokens float64
	at     time.Time
}

func newChatLimiter() *chatLimiter {
	return &chatLimiter{buckets: map[int64]*chatBucket{}}
}

// allow descuenta un mensaje del cupo del jugador a now; false si no queda.
func (l *chatLimiter) allow(playerID int64, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.buckets) > 10000 {
		// Limpieza simple: olvidar las cubetas ya llenas.
		for id, b := range l.buckets {
			if now.Sub(b.at) > chatBurst*chatRefill {
				delete(l.buckets, id)
			}
		}
	}
	b, ok := l.buckets[playerID]
	if !ok {
		b = &chatBucket{tokens: chatBurst, at: now}
		l.buckets[playerID] = b
	}
	if el := now.Sub(b.at); el > 0 {
		b.tokens = min(float64(chatBurst), b.tokens+float64(el)/float64(chatRefill))
		b.at = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// sanitizeChat normaliza un mensaje: UTF-8 valido, sin caracteres de control
// ni de formato bidireccional (los saltos de linea pasan a espacio),
// espacios repetidos colapsados y recortado. Valida 1..MaxChatText.
func sanitizeChat(raw string) (string, error) {
	raw = strings.ToValidUTF8(raw, "")
	var b strings.Builder
	space := false
	for _, r := range raw {
		switch {
		case unicode.IsSpace(r) || unicode.IsControl(r):
			r = ' '
		case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, r == 0x200E, r == 0x200F:
			continue // controles bidi: permitirian disfrazar el texto
		}
		if r == ' ' {
			if space {
				continue
			}
			space = true
		} else {
			space = false
		}
		b.WriteRune(r)
	}
	text := strings.TrimSpace(b.String())
	n := utf8.RuneCountInString(text)
	if n == 0 {
		return "", errors.New(msgChatEmpty)
	}
	if n > store.MaxChatText {
		return "", errors.New(msgChatLong)
	}
	return text, nil
}

// isEmojiRune indica si r es parte de un emoji (o de una secuencia).
func isEmojiRune(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF, r >= 0x2600 && r <= 0x27BF, r >= 0x2300 && r <= 0x23FF,
		r >= 0x2B00 && r <= 0x2BFF, r == 0xFE0F, r == 0x200D, r >= 0xE0020 && r <= 0xE007F:
		return true
	}
	return false
}

// emojiOnly indica si el texto es solo emojis (a lo sumo chatMaxEmoji), para
// mostrarlo grande.
func emojiOnly(text string) bool {
	n := 0
	for _, r := range text {
		switch {
		case r == ' ':
		case r == 0xFE0F || r == 0x200D || (r >= 0x1F3FB && r <= 0x1F3FF):
		case isEmojiRune(r):
			n++
		default:
			return false
		}
	}
	return n > 0 && n <= chatMaxEmoji
}

// viewChat convierte mensajes del store para el jugador meID.
// avs (puede ser nil) da el avatar actual de cada autor por ID de jugador.
func viewChat(msgs []store.ChatMessage, meID int64, avs map[int64]view.Avatar) []view.ChatMessage {
	out := make([]view.ChatMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, view.ChatMessage{
			ID:     m.ID,
			Seat:   m.Seat,
			Name:   m.Name,
			Text:   m.Text,
			IsMe:   m.PlayerID == meID,
			AtMs:   m.CreatedAt.UnixMilli(),
			AtText: m.CreatedAt.UTC().Format("15:04"),
			Emoji:  emojiOnly(m.Text),
			Av:     avs[m.PlayerID],
		})
	}
	return out
}

// handleChat publica un mensaje del jugador de la sesion. Responde 204 (el
// mensaje llega a todos, tambien al autor, por SSE) o un flash con el error.
func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	if !s.chatAllowed(r, room, me) {
		s.flash(w, r, http.StatusForbidden, "Has sido expulsado de esta partida")
		return
	}
	text, err := sanitizeChat(r.PostFormValue("text"))
	if err != nil {
		s.flash(w, r, http.StatusOK, err.Error())
		return
	}
	if !s.chatRate.allow(me.ID, time.Now()) {
		s.flash(w, r, http.StatusOK, msgChatFast)
		return
	}
	if _, err := s.st.AddChatMessage(r.Context(), room.ID, me.ID, text); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.chat.Notify(room.ID)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
