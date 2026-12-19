package web

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// Zonas de la mesa: el tapete ovalado se reparte en sectores, uno por
// asiento, que la plantilla dibuja como parte de la mesa (SVG dentro de
// .felt). Las direcciones replican las ranuras de app.css (.n-N .slot-i):
// la mesa SVG ocupa el ovalo del arco escalado, con preserveAspectRatio
// "none", de modo que en el espacio unidad del SVG cada asiento queda en el
// angulo atan2(sin, cos) de su ranura (eje y hacia abajo, como CSS).

// zoneMaxHalf limita cada sector a 40 grados por lado: los huecos grandes
// (abajo a la derecha, donde estan color y sentido) quedan como mesa neutra.
const zoneMaxHalf = 40 * math.Pi / 180

const (
	zoneRIn  = 0.47  // radio interior: borde del pozo central (mazo y descarte)
	zoneROut = 0.985 // radio exterior: justo dentro del borde de la mesa
	zoneSeam = 1.1 * math.Pi / 180
)

// slotDirs: (cos, sin) de cada ranura de rival segun cuantos rivales hay.
var slotDirs = map[int][][2]float64{
	1: {{0, -1}},
	2: {{-0.8192, -0.5736}, {0.8192, -0.5736}},
	3: {{-0.9848, -0.1736}, {0, -1}, {0.9848, -0.1736}},
	4: {{-0.9962, -0.0872}, {-0.4226, -0.9063}, {0.4226, -0.9063}, {0.9962, -0.0872}},
	5: {{-1, 0.06}, {-0.7071, -0.7071}, {0, -1}, {0.7071, -0.7071}, {1, 0.06}},
}

// meDir: mi asiento, abajo a la izquierda del arco (.me-seat).
var meDir = [2]float64{-0.7071, 0.7071}

type zoneSector struct {
	slot         int     // ranura del rival; -1 = yo
	seat, a1, a2 float64 // angulos en radianes (a1 < seat < a2)
}

// zoneSectors devuelve los sectores de una mesa con n rivales, ordenados
// por angulo.
func zoneSectors(n int) []zoneSector {
	dirs, ok := slotDirs[n]
	if !ok {
		return nil
	}
	secs := make([]zoneSector, 0, n+1)
	for i, d := range dirs {
		secs = append(secs, zoneSector{slot: i, seat: math.Atan2(d[1], d[0])})
	}
	secs = append(secs, zoneSector{slot: -1, seat: math.Atan2(meDir[1], meDir[0])})
	sort.Slice(secs, func(i, j int) bool { return secs[i].seat < secs[j].seat })
	m := len(secs)
	for i := range secs {
		prev := secs[(i-1+m)%m].seat
		next := secs[(i+1)%m].seat
		gapL := secs[i].seat - prev
		if gapL <= 0 {
			gapL += 2 * math.Pi
		}
		gapR := next - secs[i].seat
		if gapR <= 0 {
			gapR += 2 * math.Pi
		}
		secs[i].a1 = secs[i].seat - min(gapL/2, zoneMaxHalf)
		secs[i].a2 = secs[i].seat + min(gapR/2, zoneMaxHalf)
	}
	return secs
}

func zoneFind(n, slot int) (zoneSector, bool) {
	for _, s := range zoneSectors(n) {
		if s.slot == slot {
			return s, true
		}
	}
	return zoneSector{}, false
}

func zf(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }

func zpt(b *strings.Builder, r, a float64) {
	b.WriteString(zf(r * math.Cos(a)))
	b.WriteByte(' ')
	b.WriteString(zf(r * math.Sin(a)))
}

// zonePath: sector anular del asiento (slot -1 = yo) en el espacio unidad,
// con una costura fina a cada lado. "" si la ranura no existe.
func zonePath(n, slot int) string {
	s, ok := zoneFind(n, slot)
	if !ok {
		return ""
	}
	a1, a2 := s.a1+zoneSeam, s.a2-zoneSeam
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
func zoneRail(n, slot int) string {
	s, ok := zoneFind(n, slot)
	if !ok {
		return ""
	}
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
