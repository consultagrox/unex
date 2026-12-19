package web

import (
	"math"
	"strings"
	"testing"

	"avalancha/internal/view"
)

func TestZoneSectorsEqualAndCoverRing(t *testing.T) {
	for n := 2; n <= 12; n++ {
		for _, spectator := range []bool{false, true} {
			opponents := n
			if !spectator {
				opponents--
			}
			secs := zoneSectors(opponents, spectator)
			if len(secs) != n {
				t.Fatalf("n=%d espectador=%t: %d sectores", n, spectator, len(secs))
			}
			for i, s := range secs {
				slot := i
				if !spectator {
					slot--
				}
				width := 2 * math.Pi / float64(n)
				next := secs[(i+1)%n].a1
				if i == n-1 {
					next += 2 * math.Pi
				}
				if s.slot != slot || math.Abs(s.seat-(math.Pi/2+float64(i)*width)) > 1e-9 ||
					math.Abs(s.a2-s.a1-width) > 1e-9 || math.Abs(next-s.a2) > 1e-9 {
					t.Errorf("n=%d espectador=%t: sector %d desalineado o desigual: %+v", n, spectator, i, s)
				}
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
		for _, spectator := range []bool{false, true} {
			zones := tableZones(seats, view.Seat{Seat: n}, spectator)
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
