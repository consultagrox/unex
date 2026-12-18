package web

import (
	"math"

	"avalancha/internal/view"
)

// Mesas grandes (v7): con 6 o mas rivales (salas de hasta 12, o un
// espectador mirando) la plantilla no tiene posiciones fijas por clase
// (.n-1 a .n-5). Cada rival recibe su punto del arco por estilo en linea:
// --dcos/--dsin para pantallas anchas y --mcos/--msin para el telefono
// vertical (app.css elige cual usar). Los puntos quedan a igual distancia
// sobre el arco de una elipse con la proporcion aproximada de la mesa.

const crowdFrom = 6 // rivales a partir de los cuales se usa el arco calculado

type arcSpec struct {
	rx, ry float64 // proporcion de la elipse (solo importa rx/ry)
	a0, a1 float64 // grados, con y hacia abajo: 180 = izquierda, 270 = arriba
}

var (
	arcWide  = arcSpec{rx: 2.6, ry: 1, a0: 177, a1: 363}  // PC: mesa apaisada, arco superior
	arcPhone = arcSpec{rx: 0.85, ry: 1, a0: 162, a1: 378} // telefono: elipse alta (proporcion real en pixeles), baja por los costados
)

// arcSlots reparte n puntos (cos, sin) a igual distancia sobre el arco.
func arcSlots(n int, a arcSpec) [][2]float64 {
	if n <= 0 {
		return nil
	}
	if n == 1 {
		return [][2]float64{{0, -1}}
	}
	const steps = 1440
	rad := func(i int) float64 { return (a.a0 + (a.a1-a.a0)*float64(i)/steps) * math.Pi / 180 }
	lens := make([]float64, steps+1)
	px, py := a.rx*math.Cos(rad(0)), a.ry*math.Sin(rad(0))
	for i := 1; i <= steps; i++ {
		x, y := a.rx*math.Cos(rad(i)), a.ry*math.Sin(rad(i))
		lens[i] = lens[i-1] + math.Hypot(x-px, y-py)
		px, py = x, y
	}
	out := make([][2]float64, n)
	i := 0
	for k := 0; k < n; k++ {
		target := lens[steps] * float64(k) / float64(n-1)
		for i < steps && lens[i] < target {
			i++
		}
		phi := rad(i)
		out[k] = [2]float64{round4(math.Cos(phi)), round4(math.Sin(phi))}
	}
	return out
}

func round4(v float64) float64 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0 // sin -0
	}
	return r
}

// placeCrowd fija la posicion de cada rival cuando son crowdFrom o mas.
func placeCrowd(seats []view.Seat) {
	n := len(seats)
	if n < crowdFrom {
		return
	}
	wide, phone := arcSlots(n, arcWide), arcSlots(n, arcPhone)
	for i := range seats {
		seats[i].Pos = &view.SeatPos{DCos: wide[i][0], DSin: wide[i][1], MCos: phone[i][0], MSin: phone[i][1]}
	}
}
