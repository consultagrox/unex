package web

import (
	"time"

	"avalancha/internal/store"
)

// watchPurge corre la limpieza al arrancar y luego cada interval, hasta Close.
func (s *Server) watchPurge(interval time.Duration) {
	defer s.watchWG.Done()
	s.purge()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
			s.purge()
		}
	}
}

// purge borra las salas sin actividad y las sesiones sin asiento mas viejas
// que la retencion. Los errores solo se registran: se reintenta en la
// siguiente pasada.
func (s *Server) purge() store.PurgeStats {
	st, err := s.st.Purge(s.ctx, s.opts.Now().Add(-s.opts.Retention))
	if err != nil {
		if s.ctx.Err() == nil {
			s.log.Printf("limpieza: %v", err)
		}
		return st
	}
	s.metrics.purged.WithLabelValues("salas").Add(float64(st.Rooms))
	s.metrics.purged.WithLabelValues("sesiones").Add(float64(st.Sessions))
	if st.Rooms > 0 || st.Sessions > 0 {
		s.log.Printf("limpieza: %d salas y %d sesiones sin actividad", st.Rooms, st.Sessions)
	}
	return st
}
