package web

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// /healthz responde 200 "ok" si la base contesta, sin sesion ni cookies, y
// 503 si no (aqui, con el store ya cerrado).
func TestHealthz(t *testing.T) {
	e := newEnvOpts(t, Options{ClockInterval: -1})
	a := e.newClient()
	r := a.get("/healthz")
	if r.status != 200 || strings.TrimSpace(r.body) != "ok" {
		t.Fatalf("healthz %d %q", r.status, r.body)
	}
	if r.header.Get("Set-Cookie") != "" {
		t.Error("healthz no debe crear sesiones")
	}
	e.st.Close()
	if r := a.get("/healthz"); r.status != 503 {
		t.Fatalf("con la base cerrada: %d, quiero 503", r.status)
	}
}

// Cada peticion deja una linea estructurada con metodo, ruta, estado,
// duracion e IP; los estaticos y /healthz no ensucian el log.
func TestRequestLog(t *testing.T) {
	var buf bytes.Buffer
	e := newEnvOpts(t, Options{ClockInterval: -1,
		Slog: slog.New(slog.NewTextHandler(&buf, nil))})
	a := e.newClient()
	a.get("/")
	a.get("/static/app.css")
	a.get("/healthz")
	out := buf.String()
	if !strings.Contains(out, "msg=peticion") || !strings.Contains(out, "metodo=GET") ||
		!strings.Contains(out, "ruta=/") || !strings.Contains(out, "estado=200") ||
		!strings.Contains(out, "ms=") || !strings.Contains(out, "ip=127.0.0.1") {
		t.Fatalf("log sin los campos esperados:\n%s", out)
	}
	if strings.Contains(out, "app.css") || strings.Contains(out, "healthz") {
		t.Fatalf("estaticos o healthz en el log:\n%s", out)
	}
}
