package web

import (
	"math"
	"strings"
	"testing"

	"avalancha/internal/view"
)

// Cada asiento (rivales en sus ranuras del arco y yo abajo a la izquierda)
// recibe un sector de la mesa que contiene su direccion, sin pisarse con
// los vecinos y sin pasar de zoneMaxHalf a cada lado.
func TestZoneSectorsCoverSeatsWithoutOverlap(t *testing.T) {
	for n := 1; n <= 12; n++ {
		dirs := slotDirs[n]
		if n >= crowdFrom {
			dirs = arcSlots(n, arcWide)
		}
		secs := zoneSectors(dirs, false)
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

func TestTableZones(t *testing.T) {
	for n := 1; n <= 12; n++ {
		seats := make([]view.Seat, n)
		for i := range seats {
			seats[i].Seat = i
		}
		placeCrowd(seats)
		for _, phone := range []bool{false, true} {
			for _, spectator := range []bool{false, true} {
				zones := tableZones(seats, view.Seat{Seat: n}, spectator, phone)
				want := n
				if !spectator {
					want++
				}
				if len(zones) != want {
					t.Fatalf("n=%d zonas=%d", n, len(zones))
				}
				seen := map[int]bool{}
				for _, z := range zones {
					if seen[z.Player.Seat] || !strings.HasSuffix(z.Path, " Z") || strings.Count(z.Rail, "A") != 1 {
						t.Fatalf("zona invalida: %+v", z)
					}
					seen[z.Player.Seat] = true
				}
			}
		}
	}
}
