package web

import "sync"

// hub reparte senales de "cambio" por sala. No transporta HTML: cada
// suscriptor vuelve a leer la BD y renderiza su propia vista personalizada.
type hub struct {
	mu    sync.Mutex
	rooms map[int64]map[chan struct{}]struct{}
	gen   map[int64]uint64 // avisos por sala (version de las lecturas compartidas)
}

func newHub() *hub {
	return &hub{rooms: map[int64]map[chan struct{}]struct{}{}, gen: map[int64]uint64{}}
}

// Subscribe registra un canal (buffer 1) para la sala. Llamar a cancel al salir.
func (h *hub) Subscribe(roomID int64) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	set := h.rooms[roomID]
	if set == nil {
		set = map[chan struct{}]struct{}{}
		h.rooms[roomID] = set
	}
	set[ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if set := h.rooms[roomID]; set != nil {
				delete(set, ch)
				if len(set) == 0 {
					delete(h.rooms, roomID)
					delete(h.gen, roomID)
				}
			}
		})
	}
	return ch, cancel
}

// Notify avisa a todos los suscriptores de la sala sin bloquear: si un canal
// ya tiene una senal pendiente, la nueva se descarta (se coalescen).
func (h *hub) Notify(roomID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.rooms[roomID]; ok {
		h.gen[roomID]++
	}
	for ch := range h.rooms[roomID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// count devuelve la cantidad de suscriptores de una sala (para tests).
func (h *hub) count(roomID int64) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms[roomID])
}

// liveRooms devuelve cuantas salas tienen al menos un suscriptor.
func (h *hub) liveRooms() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}

// generation devuelve cuantos avisos lleva la sala desde que tiene
// suscriptores.
func (h *hub) generation(roomID int64) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.gen[roomID]
}
