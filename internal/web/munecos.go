package web

import (
	"encoding/json"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

// Munecos en vivo: lo que un jugador le hace a un muneco (tocarlo, hacerle
// cosquillas, levantarlo, moverlo y soltarlo) se reparte por SSE (evento
// "muneco") a todas las conexiones de la sala, asi todos ven lo mismo. No se
// guarda en la BD: son mensajes efimeros. El paseo de los munecos no viaja
// por aca: cada cliente lo calcula con el reloj del servidor (campo t), asi
// que coincide en todas las pantallas sin mandar posiciones.
//
// La posicion viaja en coordenadas de mesa, iguales para todos aunque cada
// uno vea la mesa girada: p en [0, asientos) es el asiento mas la fraccion
// del camino hacia el siguiente (en orden de asiento) y r es la distancia al
// centro relativa al paseo (1 = sobre el paseo).

const (
	toyBurst  = 30                    // mensajes seguidos permitidos a un jugador
	toyRefill = 50 * time.Millisecond // recupera uno cada 50 ms (20 por segundo)
	toyReplay = 25 * time.Second      // quien se conecta recibe los "drop" recientes
)

var (
	toyActions = map[string]bool{"tap": true, "tickle": true, "grab": true, "move": true, "drop": true}
	toyClient  = regexp.MustCompile(`^[a-z0-9]{1,16}$`)
)

// toyMsg es el JSON del evento "muneco". A "clock" solo lleva la hora del
// servidor (al conectar), para que el cliente sincronice su reloj.
type toyMsg struct {
	A string  `json:"a"`           // accion
	S int     `json:"s"`           // asiento del muneco
	P float64 `json:"p"`           // posicion en la mesa
	R float64 `json:"r"`           // distancia al centro (1 = paseo)
	T int64   `json:"t"`           // hora del servidor en ms
	N string  `json:"n,omitempty"` // nombre de quien lo hizo
	B int     `json:"b"`           // asiento de quien lo hizo
	C string  `json:"c,omitempty"` // id de la pestana que lo mando (ignora su eco)
}

type toyRecent struct {
	msg []byte
	at  time.Time
}

// toyHub reparte los mensajes por sala. Publish no bloquea: si una conexion
// no da abasto se descartan mensajes (son efimeros).
type toyHub struct {
	mu     sync.Mutex
	rooms  map[int64]map[chan []byte]struct{}
	recent map[int64]map[int]toyRecent // ultimo "drop" por asiento
}

func newToyHub() *toyHub {
	return &toyHub{rooms: map[int64]map[chan []byte]struct{}{}, recent: map[int64]map[int]toyRecent{}}
}

// Subscribe registra una conexion y devuelve, ademas, los "drop" recientes
// para que quien entra vea los munecos donde los dejaron.
func (h *toyHub) Subscribe(roomID int64, now time.Time) (<-chan []byte, [][]byte, func()) {
	ch := make(chan []byte, 64)
	h.mu.Lock()
	set := h.rooms[roomID]
	if set == nil {
		set = map[chan []byte]struct{}{}
		h.rooms[roomID] = set
	}
	set[ch] = struct{}{}
	var replay [][]byte
	for _, r := range h.recent[roomID] {
		if now.Sub(r.at) < toyReplay {
			replay = append(replay, r.msg)
		}
	}
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if set := h.rooms[roomID]; set != nil {
				delete(set, ch)
				if len(set) == 0 {
					delete(h.rooms, roomID)
					delete(h.recent, roomID)
				}
			}
		})
	}
	return ch, replay, cancel
}

// Publish manda msg a todas las conexiones de la sala.
func (h *toyHub) Publish(roomID int64, seat int, action string, msg []byte, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if action == "drop" && h.rooms[roomID] != nil {
		if h.recent[roomID] == nil {
			h.recent[roomID] = map[int]toyRecent{}
		}
		h.recent[roomID][seat] = toyRecent{msg: msg, at: now}
	}
	for ch := range h.rooms[roomID] {
		select {
		case ch <- msg:
		default:
		}
	}
}

// toyLimiter: cubeta de toyBurst mensajes por jugador que recupera uno cada
// toyRefill (arrastrar manda unos 10 por segundo).
type toyLimiter struct {
	mu      sync.Mutex
	buckets map[int64]*chatBucket
}

func newToyLimiter() *toyLimiter { return &toyLimiter{buckets: map[int64]*chatBucket{}} }

func (l *toyLimiter) allow(playerID int64, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.buckets) > 10000 {
		for id, b := range l.buckets {
			if now.Sub(b.at) > toyBurst*toyRefill {
				delete(l.buckets, id)
			}
		}
	}
	b, ok := l.buckets[playerID]
	if !ok {
		b = &chatBucket{tokens: toyBurst, at: now}
		l.buckets[playerID] = b
	}
	if el := now.Sub(b.at); el > 0 {
		b.tokens = math.Min(toyBurst, b.tokens+float64(el)/float64(toyRefill))
		b.at = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func parseToyFloat(v string, lo, hi float64) (float64, bool) {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || f < lo || f > hi {
		return 0, false
	}
	return math.Round(f*1000) / 1000, true
}

// handleMuneco reparte una accion sobre un muneco. Solo jugadores de la
// sala y con la mesa armada (en juego o terminada). Responde 204 siempre que el pedido sea
// valido (si se pasa del cupo, el mensaje se descarta en silencio).
func (s *Server) handleMuneco(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if room.Status == store.RoomLobby {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	a := r.PostFormValue("a")
	seat, err := strconv.Atoi(r.PostFormValue("s"))
	p, okP := parseToyFloat(r.PostFormValue("p"), 0, engine.MaxPlayers)
	rr, okR := parseToyFloat(r.PostFormValue("r"), 0, 3)
	c := r.PostFormValue("c")
	if !toyActions[a] || err != nil || seat < 0 || seat >= engine.MaxPlayers || !okP || !okR || (c != "" && !toyClient.MatchString(c)) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	now := time.Now()
	if !s.toyRate.allow(me.ID, now) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	msg, err := json.Marshal(toyMsg{A: a, S: seat, P: p, R: rr, T: now.UnixMilli(), N: me.Name, B: me.Seat, C: c})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.toys.Publish(room.ID, seat, a, msg, now)
	w.WriteHeader(http.StatusNoContent)
}

// toyClock es el primer mensaje "muneco" de cada conexion: la hora del
// servidor, con la que el cliente calcula el paseo comun.
func toyClock(now time.Time) []byte {
	b, _ := json.Marshal(toyMsg{A: "clock", T: now.UnixMilli(), B: -1})
	return b
}
