// Comando avalancha: servidor web del juego de cartas Avalancha.
//
// Uso:
//
//	avalancha -addr :8080 -db avalancha.db -bot-delay 700ms -secure-cookie=false
//
// Si la variable de entorno PORT esta definida y no se paso -addr, escucha en
// ":"+PORT.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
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
	flag.Parse()

	logger := log.New(os.Stderr, "avalancha ", log.LstdFlags)
	if err := run(*addr, *dbPath, *botDelay, *secure, logger); err != nil {
		logger.Fatalf("error: %v", err)
	}
}

func run(addr, dbPath string, botDelay time.Duration, secure bool, logger *log.Logger) error {
	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	srv, err := web.NewServer(st, web.Options{BotDelay: botDelay, Secure: secure, Logger: logger})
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

	errCh := make(chan error, 1)
	go func() { errCh <- httpSrv.Serve(ln) }()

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
