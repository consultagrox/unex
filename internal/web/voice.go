package web

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

// Solo se guardan en memoria la señalización y unos pocos paquetes cifrados.
// Una conexión por asiento. El ID cambia cada vez que se activa el micrófono.
type voiceMember struct {
	ID    string
	Name  string
	Key   string
	Muted bool
	seat  int
	seen  time.Time
	inbox []voicePacket
}
type voicePacket struct{ From, To, Kind, Data string }
type voiceRequest struct {
	ID, Key            string
	Join, Leave, Muted bool
	Packets            []voicePacket
}
type voiceReply struct {
	Members []voiceMember
	Packets []voicePacket
}
type voiceHub struct {
	sync.Mutex
	rooms map[int64]map[int64]*voiceMember
	sweep time.Time
}

func (s *Server) chatAllowed(r *http.Request, room store.Room, me store.Player) bool {
	if room.Status == store.RoomLobby {
		return true
	}
	_, g, err := s.loadGame(r.Context(), room.ID)
	return err == nil && me.Seat >= 0 && me.Seat < len(g.Players) && g.Players[me.Seat].Exit != engine.Expelled
}

func (s *Server) handleVoice(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	var q voiceRequest
	if json.NewDecoder(r.Body).Decode(&q) != nil || len(q.ID) != 32 || len(q.Packets) > 48 {
		http.Error(w, "Datos de voz inválidos", 400)
		return
	}
	if q.Leave {
		q.Join = false
		s.voice.exchange(room.ID, me, q, time.Now())
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.chatAllowed(r, room, me) {
		http.Error(w, "Fuera de la partida", 403)
		return
	}
	reply, ok := s.voice.exchange(room.ID, me, q, time.Now())
	if !ok {
		http.Error(w, "Sesión de voz cerrada", 409)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(reply)
}

func (h *voiceHub) expel(room int64, seat int) {
	h.Lock()
	defer h.Unlock()
	for id, m := range h.rooms[room] {
		if m.seat == seat {
			delete(h.rooms[room], id)
		}
	}
}

func (h *voiceHub) exchange(room int64, me store.Player, q voiceRequest, now time.Time) (voiceReply, bool) {
	h.Lock()
	defer h.Unlock()
	var out voiceReply
	if h.rooms == nil {
		h.rooms = make(map[int64]map[int64]*voiceMember)
	}
	if now.After(h.sweep) {
		for id, group := range h.rooms {
			for seat, m := range group {
				if now.Sub(m.seen) > 10*time.Second {
					delete(group, seat)
				}
			}
			if len(group) == 0 {
				delete(h.rooms, id)
			}
		}
		h.sweep = now.Add(time.Second)
	}
	group := h.rooms[room]
	m := group[me.ID]
	if q.Join {
		if len(q.Key) != 88 {
			return out, false
		}
		for id, p := range group {
			if id != me.ID && p.ID == q.ID {
				return out, false
			}
		}
		if group == nil {
			group = make(map[int64]*voiceMember)
			h.rooms[room] = group
		}
		m = &voiceMember{seat: me.Seat, ID: q.ID, Name: me.Name, Key: q.Key}
		group[me.ID] = m
	}
	if m == nil || m.ID != q.ID {
		return out, false
	}
	if q.Leave {
		delete(group, me.ID)
		return out, true
	}
	m.Muted = q.Muted
	m.seen = now
	for _, p := range group {
		if p == m {
			continue
		}
		out.Members = append(out.Members, voiceMember{ID: p.ID, Name: p.Name, Key: p.Key, Muted: p.Muted})
		for _, pkt := range q.Packets {
			if pkt.To != p.ID {
				continue
			}
			switch pkt.Kind {
			case "audio":
				if m.Muted || len(pkt.Data) > 3600 || len(p.inbox) >= 32 {
					continue
				}
			case "offer", "answer", "ice":
				if len(pkt.Data) > 12000 || len(p.inbox) >= 64 {
					continue
				}
			default:
				continue
			}
			pkt.From = m.ID
			p.inbox = append(p.inbox, pkt)
		}
	}
	out.Packets = m.inbox
	m.inbox = nil
	return out, true
}
