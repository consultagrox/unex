package web

import "sync"

// hub reparte senales de "cambio" por sala. No transporta HTML: cada
// suscriptor vuelve a leer la BD y renderiza su propia vista personalizada.
type hub struct {
	mu    sync.Mutex
	rooms map[int64]map[chan struct{}]struct{}
}

func newHub() *hub {
	return &hub{rooms: map[int64]map[chan struct{}]struct{}{}}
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
