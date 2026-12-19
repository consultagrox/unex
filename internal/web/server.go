// Package web es la capa HTTP + htmx + SSE de Avalancha: sesiones por cookie,
// handlers de salas y acciones de juego, hub SSE por sala y runner de bots.
//
// La web no contiene reglas del juego (estan en engine) ni SQL (esta en
// store). Toda accion se aplica dentro de store.UpdateGame, de forma atomica.
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"avalancha/internal/store"
	assets "avalancha/web"
)

// Options configura el servidor web.
type Options struct {
	BotDelay time.Duration // pausa antes de cada accion de bot (0 en tests)
	Secure   bool          // marca la cookie de sesion como Secure (HTTPS)
	Logger   *log.Logger   // nil -> log.Default()
	// Slog recibe una linea estructurada por peticion. nil -> texto sobre
	// el mismo destino que Logger.
	Slog *slog.Logger
	// Now es el reloj del servidor (unica fuente de verdad del tiempo de
	// partida). nil -> time.Now. Los tests inyectan un reloj falso.
	Now func() time.Time
	// ClockInterval es cada cuanto el vigilante revisa las partidas con
	// reloj. 0 -> 1 s; negativo -> vigilante apagado.
	ClockInterval time.Duration
	// Retention es cuanto se guardan las salas sin actividad y las sesiones
	// sin asiento. 0 -> 7 dias; negativo -> nunca se borran.
	Retention time.Duration
	// PurgeInterval es cada cuanto corre la limpieza. 0 -> 1 h.
	PurgeInterval time.Duration
	// Limits es el cupo de peticiones por IP (campos en 0 -> por defecto).
	Limits Limits
	// TrustProxy toma la IP del cliente de X-Forwarded-For / X-Real-IP
	// (solo detras de un proxy propio; si no, cualquiera la falsifica).
	TrustProxy bool
}

// Server agrupa dependencias y estado en memoria (hub SSE y runner de bots).
type Server struct {
	st      store.Store
	opts    Options
	log     *log.Logger
	tmpl    *template.Template
	static  http.Handler
	hub     *hub
	bots    *botRunner
	limits  *limiter
	metrics *metrics
	snaps   *snapshots

	// Salas con una votacion de revancha abierta (las revisa el vigilante).
	rematchMu sync.Mutex
	rematches map[int64]string // id -> codigo

	ctx       context.Context // se cancela en Close: corta SSE, bots y vigilante
	cancel    context.CancelFunc
	closeOnce sync.Once
	watchWG   sync.WaitGroup // goroutine del vigilante de reloj
}

// Plantillas obligatorias (contrato docs/ARQUITECTURA.md).
var requiredTemplates = []string{"home", "room", "board", "lobby", "table", "flash"}

// templateFuncs son las funciones disponibles en las plantillas:
//
//	add a b   -> a + b            (enteros)
//	sub a b   -> a - b            (enteros)
//	seq n     -> [0, 1, ..., n-1] (para repetir n veces, p.ej. dorsos de cartas;
//	             n se limita a 0..200)
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"add": func(a, b int) int { return a + b },
		// join: une textos ("Ana, Beto").
		"join": strings.Join,
		// turnSecs: segundos restantes del turno, redondeados hacia arriba ("12 s").
		"turnSecs": func(ms int64) string { return strconv.FormatInt((max(ms, 0)+999)/1000, 10) + " s" },
		// turnFrac: fraccion restante del turno (0 a 1) para la barra.
		"turnFrac": func(left, limit int64) string {
			if limit <= 0 {
				return "0"
			}
			return strconv.FormatFloat(min(max(float64(left)/float64(limit), 0), 1), 'f', 3, 64)
		},
		"sub": func(a, b int) int { return a - b },
		// zonePath/zoneRail: sector de la mesa y arco del borde de un asiento
		// (ranura de rival o -1 = yo) con n rivales (zones.go).
		"zonePath": zonePath,
		"zoneRail": zoneRail,
		// dict: mapa con pares clave (texto), valor; para pasar varios datos
		// a una subplantilla ({{template "lift" (dict "d" ... "seat" ...)}}).
		"dict": func(kv ...any) (map[string]any, error) {
			if len(kv)%2 != 0 {
				return nil, errors.New("dict: numero impar de argumentos")
			}
			m := make(map[string]any, len(kv)/2)
			for i := 0; i < len(kv); i += 2 {
				k, ok := kv[i].(string)
				if !ok {
					return nil, errors.New("dict: la clave debe ser texto")
				}
				m[k] = kv[i+1]
			}
			return m, nil
		},
		"seq": func(n int) []int {
			if n < 0 {
				n = 0
			}
			if n > 200 {
				n = 200
			}
			out := make([]int, n)
			for i := range out {
				out[i] = i
			}
			return out
		},
	}
}

// NewServer parsea las plantillas embebidas y prepara el servidor.
func NewServer(st store.Store, opts Options) (*Server, error) {
	if st == nil {
		return nil, errors.New("web: store nulo")
	}
	if opts.Logger == nil {
		opts.Logger = log.Default()
	}
	if opts.Slog == nil {
		opts.Slog = slog.New(slog.NewTextHandler(opts.Logger.Writer(), nil))
	}
	if opts.BotDelay < 0 {
		opts.BotDelay = 0
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.ClockInterval == 0 {
		opts.ClockInterval = time.Second
	}
	if opts.Retention == 0 {
		opts.Retention = 7 * 24 * time.Hour
	}
	if opts.PurgeInterval <= 0 {
		opts.PurgeInterval = time.Hour
	}
	tmpl, err := template.New("avalancha").Funcs(templateFuncs()).ParseFS(assets.FS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("web: parsear plantillas: %w", err)
	}
	for _, name := range requiredTemplates {
		if tmpl.Lookup(name) == nil {
			return nil, fmt.Errorf("web: falta la plantilla %q", name)
		}
	}
	staticFS, err := fs.Sub(assets.FS, "static")
	if err != nil {
		return nil, fmt.Errorf("web: archivos estaticos: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		st:     st,
		opts:   opts,
		log:    opts.Logger,
		tmpl:   tmpl,
		static: http.StripPrefix("/static/", http.FileServerFS(staticFS)),
		hub:    newHub(),
		ctx:    ctx,
		cancel: cancel,
	}
	s.limits = newLimiter(opts.Limits.withDefaults())
	s.metrics = newMetrics(s.hub)
	s.snaps = newSnapshots()
	s.rematches = map[int64]string{}
	s.bots = newBotRunner(s)
	if opts.ClockInterval > 0 {
		s.watchWG.Add(1)
		go s.watchClocks(opts.ClockInterval)
	}
	if opts.Retention > 0 {
		s.watchWG.Add(1)
		go s.watchPurge(opts.PurgeInterval)
	}
	return s, nil
}

// nowMs devuelve el "ahora" del servidor en unix ms.
func (s *Server) nowMs() int64 {
	return s.opts.Now().UnixMilli()
}

// Close corta los streams SSE abiertos y detiene los bots y el vigilante de
// reloj, esperando a que terminen sus goroutines. Llamar antes de cerrar el
// store.
func (s *Server) Close() {
	s.closeOnce.Do(func() {
		s.cancel()
		s.bots.stop()
		s.watchWG.Wait()
	})
}

// Handler devuelve el http.Handler con todas las rutas registradas.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", s.staticHandler())
	mux.HandleFunc("GET /healthz", s.handleHealthz)

	page := func(h http.HandlerFunc) http.Handler { return s.withSession(h) }
	mux.Handle("GET /{$}", page(s.handleHome))
	mux.Handle("POST /rooms", page(s.handleCreateRoom))
	mux.Handle("POST /join", page(s.handleJoin))
	mux.Handle("GET /r/{code}", page(s.handleRoom))
	mux.Handle("GET /r/{code}/events", page(s.handleEvents))
	mux.Handle("POST /r/{code}/bots", page(s.handleAddBot))
	mux.Handle("POST /r/{code}/config", page(s.handleConfig))
	mux.Handle("POST /r/{code}/start", page(s.handleStart))
	mux.Handle("POST /r/{code}/rematch", page(s.handleRematch))
	mux.Handle("POST /r/{code}/play", page(s.handlePlay))
	mux.Handle("POST /r/{code}/color", page(s.handleColor))
	mux.Handle("POST /r/{code}/swap", page(s.handleSwap))
	mux.Handle("POST /r/{code}/draw", page(s.handleDraw))
	mux.Handle("POST /r/{code}/pass", page(s.handlePass))
	mux.Handle("POST /r/{code}/call", page(s.handleCall))
	mux.Handle("POST /r/{code}/accuse", page(s.handleAccuse))

	return s.requestLog(s.securityHeaders(s.checkOrigin(s.rateLimit(mux))))
}

// staticHandler sirve los archivos embebidos sin listar directorios.
func (s *Server) staticHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/static/" || p[len(p)-1] == '/' {
			http.NotFound(w, r)
			return
		}
		// Go no trae .mp3 en su tabla de tipos: no depender del sistema.
		if strings.HasSuffix(p, ".mp3") {
			w.Header().Set("Content-Type", "audio/mpeg")
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		s.static.ServeHTTP(w, r)
	})
}

// securityHeaders agrega cabeceras de seguridad basicas a toda respuesta.
// CSP: sin scripts inline (htmx y sse.js son archivos propios); se permiten
// estilos inline porque htmx inyecta estilos para sus indicadores.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy",
			"default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; base-uri 'self'; form-action 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// render ejecuta la plantilla en memoria: ante error no se escribe HTML parcial.
func (s *Server) render(name string, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return nil, fmt.Errorf("web: plantilla %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// writeHTML escribe un cuerpo HTML ya renderizado.
func writeHTML(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// renderPage renderiza una plantilla de pagina completa.
func (s *Server) renderPage(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	body, err := s.render(name, data)
	if err != nil {
		s.log.Printf("web: %s %s: %v", r.Method, r.URL.Path, err)
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	writeHTML(w, status, body)
}

// flash responde un mensaje de error para htmx: el cuerpo es la plantilla
// "flash" y se redirige el swap a #flash. status es 200 en errores de
// accion, 403 cuando no es miembro (o no es anfitrion en /config) y 400 con
// un formulario de configuracion invalido; htmx-config hace el swap de 4xx.
func (s *Server) flash(w http.ResponseWriter, r *http.Request, status int, msg string) {
	body, err := s.render("flash", msg)
	if err != nil {
		s.log.Printf("web: %s %s: %v", r.Method, r.URL.Path, err)
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("HX-Retarget", "#flash")
	w.Header().Set("HX-Reswap", "innerHTML")
	writeHTML(w, status, body)
}

// internalError registra el error y muestra un mensaje generico.
func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Printf("web: %s %s: %v", r.Method, r.URL.Path, err)
	s.flash(w, r, http.StatusOK, msgInternal)
}

// isHTMX indica si la peticion la hizo htmx.
func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

// redirect cambia de pagina. Con htmx, sin recargar el documento
// (HX-Location): solo se reemplaza el contenido de #app y el remolino y las
// particulas, fuera de #app, siguen vivos. Sin htmx, 303.
func redirect(w http.ResponseWriter, r *http.Request, url string) {
	if isHTMX(r) {
		loc, _ := json.Marshal(struct {
			Path   string `json:"path"`
			Target string `json:"target"`
			Select string `json:"select"`
			Swap   string `json:"swap"`
		}{url, "#app", "#app > .page", "innerHTML"})
		w.Header().Set("HX-Location", string(loc))
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, url, http.StatusSeeOther)
}
