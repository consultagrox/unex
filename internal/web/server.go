// Package web es la capa HTTP + htmx + SSE de Avalancha: sesiones por cookie,
// handlers de salas y acciones de juego, hub SSE por sala y runner de bots.
//
// La web no contiene reglas del juego (estan en engine) ni SQL (esta en
// store). Toda accion se aplica dentro de store.UpdateGame, de forma atomica.
package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"sync"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
	assets "avalancha/web"
)

// Options configura el servidor web.
type Options struct {
	BotDelay time.Duration // pausa antes de cada accion de bot (0 en tests)
	Secure   bool          // marca la cookie de sesion como Secure (HTTPS)
	Logger   *log.Logger   // nil -> log.Default()
	// Now es el reloj del servidor (unica fuente de verdad del tiempo de
	// partida). nil -> time.Now. Los tests inyectan un reloj falso.
	Now func() time.Time
	// ClockInterval es cada cuanto el vigilante revisa las partidas con
	// reloj. 0 -> 1 s; negativo -> vigilante apagado.
	ClockInterval time.Duration
}

// Server agrupa dependencias y estado en memoria (hub SSE y runner de bots).
type Server struct {
	voice  voiceHub
	st     store.Store
	opts   Options
	log    *log.Logger
	tmpl   *template.Template
	static http.Handler
	hub    *hub
	chat   *hub // v5: senales de mensajes de chat nuevos por sala
	bots   *botRunner

	chatRate *chatLimiter
	toys     *toyHub // munecos en vivo: acciones de los jugadores por sala
	toyRate  *toyLimiter

	ctx       context.Context // se cancela en Close: corta SSE, bots y vigilante
	cancel    context.CancelFunc
	closeOnce sync.Once
	watchWG   sync.WaitGroup // goroutine del vigilante de reloj
}

// Plantillas obligatorias (contrato docs/ARQUITECTURA.md).
var requiredTemplates = []string{"home", "room", "board", "lobby", "table", "flash", "chatmsgs", "help", "helpbtn", "avatarpick"}

// templateFuncs son las funciones disponibles en las plantillas:
//
//	add a b   -> a + b            (enteros)
//	sub a b   -> a - b            (enteros)
//	seq n     -> [0, 1, ..., n-1] (para repetir n veces, p.ej. dorsos de cartas;
//	             n se limita a 0..200)
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"tableZones": tableZones,
		"add":        func(a, b int) int { return a + b },
		"sub":        func(a, b int) int { return a - b },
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
	if opts.BotDelay < 0 {
		opts.BotDelay = 0
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.ClockInterval == 0 {
		opts.ClockInterval = time.Second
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
		chat:   newHub(),
		ctx:    ctx,
		cancel: cancel,

		chatRate: newChatLimiter(),
		toys:     newToyHub(),
		toyRate:  newToyLimiter(),
	}
	s.bots = newBotRunner(s)
	if opts.ClockInterval > 0 {
		s.watchWG.Add(1)
		go s.watchClocks(opts.ClockInterval)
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

	page := func(h http.HandlerFunc) http.Handler { return s.withSession(h) }
	mux.Handle("GET /{$}", page(s.handleHome))
	mux.Handle("POST /rooms", page(s.handleCreateRoom))
	mux.Handle("POST /join", page(s.handleJoin))
	mux.Handle("GET /r/{code}", page(s.handleRoom))
	mux.Handle("GET /r/{code}/events", page(s.handleEvents))
	mux.Handle("POST /r/{code}/bots", page(s.handleAddBot))
	mux.Handle("POST /r/{code}/config", page(s.handleConfig))
	mux.Handle("POST /r/{code}/theme", page(s.handleTheme))
	mux.Handle("POST /r/{code}/start", page(s.handleStart))
	mux.Handle("POST /r/{code}/cancel-seat", page(s.handleCancelSeat))
	mux.Handle("POST /r/{code}/rematch", page(s.handleRematch))
	mux.Handle("POST /r/{code}/play", page(s.handlePlay))
	mux.Handle("POST /r/{code}/color", page(s.handleColor))
	mux.Handle("POST /r/{code}/swap", page(s.handleSwap))
	mux.Handle("POST /r/{code}/draw", page(s.handleDraw))
	mux.Handle("POST /r/{code}/pass", page(s.handlePass))
	mux.Handle("POST /r/{code}/voice", page(s.handleVoice))
	mux.Handle("POST /r/{code}/resign", page(func(w http.ResponseWriter, r *http.Request) { s.act(w, r, engine.Action{Type: engine.ActResign}) }))
	mux.Handle("POST /r/{code}/vote", page(func(w http.ResponseWriter, r *http.Request) {
		target, ok := formInt(r, "target")
		if !ok {
			s.flash(w, r, http.StatusOK, msgBadTarget)
			return
		}
		s.act(w, r, engine.Action{Type: engine.ActVote, Target: target})
	}))
	mux.Handle("POST /r/{code}/call", page(s.handleCall))
	mux.Handle("POST /r/{code}/accuse", page(s.handleAccuse))
	mux.Handle("POST /r/{code}/uno-early", page(s.handleEarlyUNO))
	mux.Handle("POST /r/{code}/chat", page(s.handleChat))
	mux.Handle("POST /r/{code}/muneco", page(s.handleMuneco))
	mux.Handle("POST /r/{code}/avatar", page(s.handleAvatar))

	return s.securityHeaders(s.checkOrigin(mux))
}

// staticHandler sirve los archivos embebidos sin listar directorios.
func (s *Server) staticHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/static/" || p[len(p)-1] == '/' {
			http.NotFound(w, r)
			return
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

// redirect redirige con HX-Redirect (htmx) o 303 (navegador sin htmx).
func redirect(w http.ResponseWriter, r *http.Request, url string) {
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", url)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, url, http.StatusSeeOther)
}
