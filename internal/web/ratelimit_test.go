package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Crear salas tiene un cupo por IP: pasada la rafaga, 429 con un mensaje
// legible para htmx. Otra IP (tras un proxy de confianza) no se ve afectada.
func TestRateLimitCreateRoom(t *testing.T) {
	e := newEnvOpts(t, Options{ClockInterval: -1, TrustProxy: true,
		Limits: Limits{CreatePerMinute: 6, CreateBurst: 3, ActionsPerSecond: 50, ActionsBurst: 100}})
	post := func(ip string) int {
		req, _ := http.NewRequest("POST", e.ts.URL+"/rooms",
			strings.NewReader(url.Values{"name": {"Ana"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("HX-Request", "true")
		req.Header.Set("X-Forwarded-For", ip+", 10.0.0.1")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode == http.StatusTooManyRequests && res.Header.Get("Retry-After") == "" {
			t.Error("429 sin Retry-After")
		}
		return res.StatusCode
	}
	for i := 0; i < 3; i++ {
		if c := post("203.0.113.7"); c != http.StatusOK {
			t.Fatalf("sala %d: %d", i+1, c)
		}
	}
	if c := post("203.0.113.7"); c != http.StatusTooManyRequests {
		t.Fatalf("cuarta sala seguida: %d, quiero 429", c)
	}
	if c := post("198.51.100.9"); c != http.StatusOK {
		t.Fatalf("otra IP: %d", c)
	}
}

// Sin TrustProxy, X-Forwarded-For se ignora: no sirve para saltarse el cupo.
func TestRateLimitIgnoresSpoofedForwardedFor(t *testing.T) {
	e := newEnvOpts(t, Options{ClockInterval: -1,
		Limits: Limits{CreatePerMinute: 6, CreateBurst: 1, ActionsPerSecond: 50, ActionsBurst: 100}})
	codes := []int{}
	for _, ip := range []string{"1.1.1.1", "2.2.2.2"} {
		req, _ := http.NewRequest("POST", e.ts.URL+"/rooms", strings.NewReader("name=Ana"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Forwarded-For", ip)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		codes = append(codes, res.StatusCode)
	}
	if codes[1] != http.StatusTooManyRequests {
		t.Fatalf("codigos %v: la segunda debia ser 429", codes)
	}
}
