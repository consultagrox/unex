package web

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// handleHealthz responde "ok" si la base contesta en 2 s; si no, 503. Sin
// sesion: lo consultan Docker y los balanceadores.
func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if err := s.st.Ping(ctx); err != nil {
		s.log.Printf("healthz: %v", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("base de datos no disponible\n"))
		return
	}
	_, _ = w.Write([]byte("ok\n"))
}

// statusWriter recuerda el codigo de estado. Unwrap deja que
// http.ResponseController (Flush del SSE) llegue al writer real.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// quiet son las rutas que no se registran (ruido sin informacion).
func quiet(path string) bool {
	return strings.HasPrefix(path, "/static/") || path == "/healthz" || path == "/metrics"
}

// requestLog registra cada peticion (metodo, ruta, estado, duracion, IP) y
// alimenta las metricas. El stream SSE queda registrado al cerrarse.
func (s *Server) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		d := time.Since(start)
		s.metrics.observe(r, sw.status, d)
		if quiet(r.URL.Path) {
			return
		}
		s.opts.Slog.LogAttrs(r.Context(), levelFor(sw.status), "peticion",
			slog.String("metodo", r.Method),
			slog.String("ruta", r.URL.Path),
			slog.Int("estado", sw.status),
			slog.Int64("ms", d.Milliseconds()),
			slog.String("ip", s.clientIP(r)))
	})
}

// levelFor: 5xx es error, 4xx aviso, el resto info.
func levelFor(status int) slog.Level {
	switch {
	case status >= 500:
		return slog.LevelError
	case status >= 400:
		return slog.LevelWarn
	}
	return slog.LevelInfo
}
