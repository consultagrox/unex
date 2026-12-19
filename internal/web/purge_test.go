package web

import (
	"errors"
	"testing"
	"time"

	"avalancha/internal/store"
)

// La limpieza usa el reloj del servidor y la retencion configurada: una sala
// sin actividad mas alla de la retencion desaparece; dentro, se queda.
func TestPurgeIdleRooms(t *testing.T) {
	now := time.Now()
	e := newEnvOpts(t, Options{ClockInterval: -1, Retention: 7 * 24 * time.Hour,
		Now: func() time.Time { return now }})
	code := e.newClient().createRoomWith(map[string][]string{"name": {"Ana"}})

	now = now.Add(6 * 24 * time.Hour)
	if st := e.srv.purge(); st.Rooms != 0 {
		t.Fatalf("a los 6 dias purgo %+v", st)
	}
	now = now.Add(2 * 24 * time.Hour)
	if st := e.srv.purge(); st.Rooms != 1 {
		t.Fatalf("a los 8 dias purgo %+v, quiero 1 sala", st)
	}
	if _, err := e.st.GetRoomByCode(e.t.Context(), code); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("la sala sigue: %v", err)
	}
	// Una sesion purgada no rompe al visitante: recibe otra.
	if r := e.newClient().get("/"); r.status != 200 {
		t.Fatalf("portada %d", r.status)
	}
}
