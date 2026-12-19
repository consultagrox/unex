package web

import (
	"bytes"
	"io"
	"net/http"
	"time"

	"avalancha/internal/store"
)

const ssePingEvery = 20 * time.Second

// handleEvents es el stream SSE de una sala. Envia un "board" inicial y luego
// uno nuevo, personalizado para este jugador, en cada senal del hub.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	room, me, ok := s.member(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	// Suscribirse antes del primer render para no perder cambios.
	ch, cancel := s.hub.Subscribe(room.ID)
	defer func() {
		cancel()
		if s.hub.count(room.ID) == 0 {
			s.snaps.drop(room.ID)
		}
	}()
	s.metrics.sse.Inc()
	defer s.metrics.sse.Dec()

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // sin limite de escritura para el stream

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func() bool {
		sn, err := s.snaps.get(s, room.Code, room.ID, s.hub.generation(room.ID))
		if err != nil {
			if ctx.Err() == nil {
				s.log.Printf("web: sse sala %s: %v", room.Code, err)
			}
			return ctx.Err() == nil
		}
		board, err := s.boardFrom(sn, me)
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

	if !send() {
		return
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
