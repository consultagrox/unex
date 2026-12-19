package web

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// metrics son las metricas Prometheus del servidor, en un registro propio
// (cada Server el suyo: los tests crean muchos).
type metrics struct {
	reg         *prometheus.Registry
	requests    *prometheus.CounterVec
	duration    *prometheus.HistogramVec
	sse         prometheus.Gauge
	rateLimited prometheus.Counter
	purged      *prometheus.CounterVec
}

func newMetrics(h *hub) *metrics {
	m := &metrics{
		reg: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "avalancha_http_requests_total",
			Help: "Peticiones HTTP por ruta y codigo de estado.",
		}, []string{"ruta", "codigo"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "avalancha_http_request_duration_seconds",
			Help:    "Duracion de las peticiones HTTP (sin el stream SSE).",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5},
		}, []string{"ruta"}),
		sse: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "avalancha_sse_connections",
			Help: "Streams SSE abiertos (jugadores conectados).",
		}),
		rateLimited: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "avalancha_rate_limited_total",
			Help: "Peticiones rechazadas por el cupo por IP.",
		}),
		purged: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "avalancha_purged_total",
			Help: "Salas y sesiones borradas por la limpieza.",
		}, []string{"tipo"}),
	}
	m.reg.MustRegister(m.requests, m.duration, m.sse, m.rateLimited, m.purged,
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "avalancha_live_rooms",
			Help: "Salas con al menos un jugador conectado.",
		}, func() float64 { return float64(h.liveRooms()) }),
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return m
}

// observe cuenta una peticion. La ruta es el patron del mux (acotado, sin
// codigos de sala); lo que no casa con ninguno cuenta como "otra".
func (m *metrics) observe(r *http.Request, status int, d time.Duration) {
	route := r.Pattern
	if route == "" {
		route = "otra"
	}
	m.requests.WithLabelValues(route, strconv.Itoa(status)).Inc()
	if route != "GET /r/{code}/events" {
		m.duration.WithLabelValues(route).Observe(d.Seconds())
	}
}

// MetricsHandler sirve las metricas en formato Prometheus. Va en un puerto
// aparte (-metrics-addr): no se expone junto al juego.
func (s *Server) MetricsHandler() http.Handler {
	return promhttp.HandlerFor(s.metrics.reg, promhttp.HandlerOpts{})
}
