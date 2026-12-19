package web

import (
	"math"
	"strings"
	"testing"
)

// Cada asiento (rivales en sus ranuras del arco y yo abajo a la izquierda)
// recibe un sector de la mesa que contiene su direccion, sin pisarse con
// los vecinos y sin pasar de zoneMaxHalf a cada lado.
func TestZoneSectorsCoverSeatsWithoutOverlap(t *testing.T) {
	for n := 1; n <= 5; n++ {
		secs := zoneSectors(n)
		if len(secs) != n+1 {
			t.Fatalf("n=%d: %d sectores, quiero %d", n, len(secs), n+1)
		}
		for i, s := range secs {
			if !(s.a1 < s.seat && s.seat < s.a2) {
				t.Errorf("n=%d sector %d: asiento %.3f fuera de [%.3f, %.3f]", n, i, s.seat, s.a1, s.a2)
			}
			if s.a2-s.a1 > 2*zoneMaxHalf+1e-9 {
				t.Errorf("n=%d sector %d: %.1f grados, demasiado ancho", n, i, (s.a2-s.a1)*180/math.Pi)
			}
		}
		// Ordenados por angulo y circularmente disjuntos.
		for i := range secs {
			a, b := secs[i], secs[(i+1)%len(secs)]
			gap := b.a1 - a.a2
			if i == len(secs)-1 {
				gap += 2 * math.Pi
			}
			if gap < -1e-9 {
				t.Errorf("n=%d: sectores %d y %d se pisan (%.4f rad)", n, i, (i+1)%len(secs), gap)
			}
		}
	}
}

// Los atributos que usa la plantilla: un trazado SVG cerrado por sector y
// el arco del borde de la mesa.
func TestZonePathsAreSVG(t *testing.T) {
	for n := 1; n <= 5; n++ {
		for slot := -1; slot < n; slot++ {
			p := zonePath(n, slot)
			if !strings.HasPrefix(p, "M") || !strings.HasSuffix(p, "Z") || strings.Count(p, "A") != 2 {
				t.Errorf("n=%d slot=%d: trazado raro %q", n, slot, p)
			}
			r := zoneRail(n, slot)
			if !strings.HasPrefix(r, "M") || strings.Count(r, "A") != 1 {
				t.Errorf("n=%d slot=%d: borde raro %q", n, slot, r)
			}
		}
	}
	if zonePath(3, 7) != "" || zonePath(0, 0) != "" {
		t.Error("ranura invalida debe dar trazado vacio")
	}
}

// dict arma el mapa que recibe la plantilla "lift" (pares clave, valor).
func TestDictFunc(t *testing.T) {
	dict := templateFuncs()["dict"].(func(...any) (map[string]any, error))
	m, err := dict("d", "M0 0Z", "seat", 3, "win", true)
	if err != nil || m["d"] != "M0 0Z" || m["seat"] != 3 || m["win"] != true {
		t.Fatalf("dict: %v %v", m, err)
	}
	if _, err := dict("solo"); err == nil {
		t.Error("dict con numero impar de argumentos debe fallar")
	}
	if _, err := dict(1, 2); err == nil {
		t.Error("dict con clave no texto debe fallar")
	}
}
