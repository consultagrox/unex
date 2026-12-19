// Comando avalancha: servidor web del juego de cartas Avalancha.
//
// Uso:
//
//	avalancha -addr :8080 -db avalancha.db -bot-delay 700ms -secure-cookie=false \
//	          -retention 168h -trust-proxy=false -metrics-addr "" -log-format text
//
// Si la variable de entorno PORT esta definida y no se paso -addr, escucha en
// ":"+PORT.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"avalancha/internal/store"
	"avalancha/internal/web"
)

func main() {
	defAddr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		defAddr = ":" + p
	}
	addr := flag.String("addr", defAddr, "direccion de escucha (host:puerto)")
	dbPath := flag.String("db", "avalancha.db", "ruta del archivo SQLite")
	botDelay := flag.Duration("bot-delay", 700*time.Millisecond, "pausa antes de cada jugada de bot")
	secure := flag.Bool("secure-cookie", false, "marcar la cookie de sesion como Secure (solo HTTPS)")
	retention := flag.Duration("retention", 7*24*time.Hour, "borrar salas sin actividad y sesiones sin asiento tras este tiempo (0 = nunca)")
	trustProxy := flag.Bool("trust-proxy", false, "tomar la IP del cliente de X-Forwarded-For (solo detras de un proxy propio)")
	metricsAddr := flag.String("metrics-addr", "", "direccion para /metrics de Prometheus, p.ej. :9090 (vacio = apagado)")
	logFormat := flag.String("log-format", "text", "formato del log: text o json")
	flag.Parse()

	var h slog.Handler = slog.NewTextHandler(os.Stderr, nil)
	if *logFormat == "json" {
		h = slog.NewJSONHandler(os.Stderr, nil)
	}
	sl := slog.New(h)
	// Los mensajes sueltos del servidor salen por el mismo handler.
	logger := slog.NewLogLogger(h, slog.LevelInfo)
	if *retention == 0 {
		*retention = -1 // en web.Options, negativo = nunca
	}
	opts := web.Options{BotDelay: *botDelay, Secure: *secure, Logger: logger, Slog: sl,
		Retention: *retention, TrustProxy: *trustProxy}
	if err := run(*addr, *dbPath, *metricsAddr, opts); err != nil {
		sl.Error("error fatal", "err", err)
		os.Exit(1)
	}
}

func run(addr, dbPath, metricsAddr string, opts web.Options) error {
	logger := opts.Logger
	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	srv, err := web.NewServer(st, opts)
	if err != nil {
		return err
	}
	defer srv.Close()

	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0, // SSE: streams de larga duracion
		IdleTimeout:       120 * time.Second,
		ErrorLog:          logger,
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	logger.Printf("escuchando en %s (bd %s)", displayURL(ln.Addr()), dbPath)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 2)
	go func() { errCh <- httpSrv.Serve(ln) }()

	// Metricas en su propio puerto: no quedan expuestas junto al juego.
	var metricsSrv *http.Server
	if metricsAddr != "" {
		mux := http.NewServeMux()
		mux.Handle("GET /metrics", srv.MetricsHandler())
		metricsSrv = &http.Server{Addr: metricsAddr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		go func() { errCh <- metricsSrv.ListenAndServe() }()
		logger.Printf("metricas en %s/metrics", metricsAddr)
	}

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	logger.Printf("apagando...")
	// Primero cortar los streams SSE y los bots; luego esperar las peticiones en curso.
	srv.Close()
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if metricsSrv != nil {
		_ = metricsSrv.Shutdown(shutCtx)
	}
	if err := httpSrv.Shutdown(shutCtx); err != nil {
		logger.Printf("apagado forzado: %v", err)
		_ = httpSrv.Close()
	}
	logger.Printf("servidor detenido")
	return nil
}

// displayURL arma una URL legible para el log de arranque.
func displayURL(a net.Addr) string {
	host, port, err := net.SplitHostPort(a.String())
	if err != nil {
		return "http://" + a.String()
	}
	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port) + "/"
}
