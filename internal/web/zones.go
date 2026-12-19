package web

import (
	"math"
	"strconv"
	"strings"

	"avalancha/internal/view"
)

// Los aros se dibujan en un circulo unidad que luego se estira a una
// elipse. Angulos iguales dan areas iguales incluso despues de estirarlo.
// El asiento 0 visual queda abajo; los demas siguen en orden horario.
const (
	zoneRIn  = 0.47
	zoneROut = 0.985
	zoneSeam = 1.1 * math.Pi / 180
)

type zoneSector struct {
	slot         int // -1: jugador local; otros: indice en Opponents
	seat, a1, a2 float64
}

func zoneSectors(opponents int, spectator bool) []zoneSector {
	total := opponents
	if !spectator {
		total++
	}
	if total == 0 {
		return nil
	}
	step := 2 * math.Pi / float64(total)
	sectors := make([]zoneSector, 0, total)
	for i := range total {
		slot := i
		if !spectator {
			slot--
		}
		center := math.Pi/2 + step*float64(i)
		sectors = append(sectors, zoneSector{slot: slot, seat: center, a1: center - step/2, a2: center + step/2})
	}
	return sectors
}

type tableZone struct {
	Player     view.Seat
	Path, Rail string
}

func tableZones(opponents []view.Seat, me view.Seat, spectator bool) []tableZone {
	zones := make([]tableZone, 0, len(opponents)+1)
	for _, s := range zoneSectors(len(opponents), spectator) {
		player := me
		if s.slot >= 0 {
			player = opponents[s.slot]
		}
		zones = append(zones, tableZone{Player: player, Path: zonePath(s), Rail: zoneRail(s)})
	}
	return zones
}

func zf(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }

func zpt(b *strings.Builder, r, a float64) {
	b.WriteString(zf(r * math.Cos(a)))
	b.WriteByte(' ')
	b.WriteString(zf(r * math.Sin(a)))
}

// zonePath: sector anular del asiento (slot -1 = yo) en el espacio unidad,
// sin dejar huecos entre vecinos. Un unico asiento conserva una costura.
func zonePath(s zoneSector) string {
	a1, a2 := s.a1, s.a2
	if a2-a1 >= 2*math.Pi-1e-9 {
		a1, a2 = a1+zoneSeam, a2-zoneSeam
	}
	large := "0"
	if a2-a1 > math.Pi {
		large = "1"
	}
	var b strings.Builder
	b.WriteString("M")
	zpt(&b, zoneROut, a1)
	b.WriteString(" A" + zf(zoneROut) + " " + zf(zoneROut) + " 0 " + large + " 1 ")
	zpt(&b, zoneROut, a2)
	b.WriteString(" L")
	zpt(&b, zoneRIn, a2)
	b.WriteString(" A" + zf(zoneRIn) + " " + zf(zoneRIn) + " 0 " + large + " 0 ")
	zpt(&b, zoneRIn, a1)
	b.WriteString(" Z")
	return b.String()
}

// zoneRail: arco del borde de la mesa frente al asiento (para pintarlo de
// su color). "" si la ranura no existe.
func zoneRail(s zoneSector) string {
	a1, a2 := s.a1+zoneSeam, s.a2-zoneSeam
	large := "0"
	if a2-a1 > math.Pi {
		large = "1"
	}
	var b strings.Builder
	b.WriteString("M")
	zpt(&b, 1, a1)
	b.WriteString(" A1 1 0 " + large + " 1 ")
	zpt(&b, 1, a2)
	return b.String()
}
