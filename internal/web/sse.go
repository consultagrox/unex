package web

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"time"

	"avalancha/internal/store"
	"avalancha/internal/view"
)

const ssePingEvery = 20 * time.Second

// handleEvents es el stream SSE de una sala. Envia un "board" inicial y luego
// uno nuevo, personalizado para este jugador, en cada senal del hub. Ademas
// (v5) envia el chat: al conectar los ultimos chatHistory mensajes y luego
// los nuevos en cada senal del hub de chat (evento "chat"; el cliente
// descarta los repetidos por data-id).
//
// v7: quien no es miembro tambien se conecta, como espectador (Seat -1): ve
// el tablero sin ninguna mano y el chat.
//
// Munecos en vivo: evento "muneco" con JSON (ver munecos.go). Al conectar va
// la hora del servidor y los munecos que alguien solto hace poco.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.viewer(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	// Suscribirse antes del primer render para no perder cambios.
	ch, cancel := s.hub.Subscribe(room.ID)
	defer cancel()
	chatCh, cancelChat := s.chat.Subscribe(room.ID)
	defer cancelChat()
	toyCh, toyReplayMsgs, cancelToys := s.toys.Subscribe(room.ID, time.Now())
	defer cancelToys()

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // sin limite de escritura para el stream

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func() bool {
		cur, err := s.st.GetRoomByCode(ctx, room.Code)
		if err != nil {
			if ctx.Err() == nil {
				s.log.Printf("web: sse sala %s: %v", room.Code, err)
			}
			return ctx.Err() == nil
		}
		// Un espectador con reserva pasa a ser miembro al empezar la nueva ronda.
		if me.Seat == spectatorSeat {
			player, err := s.st.GetPlayerBySession(ctx, cur.ID, me.SessionID)
			if err == nil {
				me = player
			} else if !errors.Is(err, store.ErrNotFound) {
				return false
			}
		}
		board, err := s.buildBoard(ctx, cur, me)
		if err != nil {
			if ctx.Err() == nil {
				s.log.Printf("web: sse sala %s: %v", room.Code, err)
			}
			return ctx.Err() == nil
		}
		body, err := s.render("board", board)
		if err != nil {
			s.log.Printf("web: sse sala %s: %v", room.Code, err)
			return true
		}
		if err := writeSSE(w, "board", body); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	var lastChat int64
	// sendChat envia los mensajes nuevos. El primer envio sale aunque no
	// haya mensajes: le indica al cliente que ya tiene el historial.
	sendChat := func(initial bool) bool {
		msgs, err := s.st.ListChatMessages(ctx, room.ID, lastChat, chatHistory)
		if err != nil {
			if ctx.Err() == nil {
				s.log.Printf("web: sse chat sala %s: %v", room.Code, err)
			}
			return ctx.Err() == nil
		}
		if len(msgs) == 0 && !initial {
			return true
		}
		if len(msgs) > 0 {
			lastChat = msgs[len(msgs)-1].ID
		}
		var avs map[int64]view.Avatar
		if len(msgs) > 0 {
			if players, err := s.st.ListPlayers(ctx, room.ID); err == nil {
				avs = make(map[int64]view.Avatar, len(players))
				for _, p := range players {
					avs[p.ID] = avatarFor(p)
				}
			}
		}
		body, err := s.render("chatmsgs", view.ChatBatch{Messages: viewChat(msgs, me.ID, avs)})
		if err != nil {
			s.log.Printf("web: sse chat sala %s: %v", room.Code, err)
			return true
		}
		if err := writeSSE(w, "chat", body); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	sendToy := func(b []byte) bool {
		if err := writeSSE(w, "muneco", b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	if !send() || !sendChat(true) || !sendToy(toyClock(time.Now())) {
		return
	}
	for _, b := range toyReplayMsgs {
		if !sendToy(b) {
			return
		}
	}
	if room.Status == store.RoomPlaying {
		s.bots.Kick(room.ID)
	}

	ping := time.NewTicker(ssePingEvery)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.ctx.Done():
			return
		case <-ch:
			if !send() {
				return
			}
		case <-chatCh:
			if !sendChat(false) {
				return
			}
		case b := <-toyCh:
			if !sendToy(b) {
				return
			}
		case <-ping.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		}
	}
}

// writeSSE escribe un evento SSE: "event: NAME", una linea "data: " por cada
// linea del HTML y una linea vacia final.
func writeSSE(w io.Writer, event string, data []byte) error {
	var buf bytes.Buffer
	buf.WriteString("event: ")
	buf.WriteString(event)
	buf.WriteByte('\n')
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	data = bytes.ReplaceAll(data, []byte("\r"), []byte("\n"))
	data = bytes.TrimSpace(data)
	for _, line := range bytes.Split(data, []byte("\n")) {
		buf.WriteString("data: ")
		buf.Write(line)
		buf.WriteByte('\n')
	}
	buf.WriteByte('\n')
	_, err := w.Write(buf.Bytes())
	return err
}
