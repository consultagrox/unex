package web

import (
	"context"
	"sync"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
	"avalancha/internal/view"
)

// snapMaxAge acota cuanto se reutiliza una lectura aunque no llegue otro
// aviso: si algun cambio no avisara al hub, nadie ve datos viejos mas de
// este tiempo.
const snapMaxAge = time.Second

// roomSnap es lo que los streams SSE de una sala necesitan de la base para
// armar su tablero. g es de solo lectura: cada stream trabaja sobre un Clone.
type roomSnap struct {
	room    store.Room
	players []store.Player // jugadores actuales (asientos al dia)
	game    store.Game     // en juego o terminada
	g       *engine.Game
	events  []store.GameEvent
}

type snapEntry struct {
	gen  uint64
	at   time.Time
	once sync.Once
	snap roomSnap
	err  error
}

// snapshots comparte una lectura por sala y por aviso del hub entre todos
// los streams conectados (antes, cada stream releia y decodificaba todo).
type snapshots struct {
	mu sync.Mutex
	m  map[int64]*snapEntry
}

func newSnapshots() *snapshots { return &snapshots{m: map[int64]*snapEntry{}} }

// get devuelve la lectura de la generacion gen de la sala; el primero que
// llega la carga y los demas esperan ese mismo resultado.
func (c *snapshots) get(s *Server, code string, roomID int64, gen uint64) (roomSnap, error) {
	now := time.Now()
	c.mu.Lock()
	e := c.m[roomID]
	if e == nil || e.gen != gen || now.Sub(e.at) > snapMaxAge {
		e = &snapEntry{gen: gen, at: now}
		c.m[roomID] = e
	}
	c.mu.Unlock()
	// Se carga con el contexto del servidor, no con el de quien llego
	// primero: si ese jugador se desconecta, los demas no pierden la lectura.
	e.once.Do(func() { e.snap, e.err = s.loadSnap(s.ctx, code) })
	if e.err != nil {
		// Un error no queda guardado: el siguiente aviso reintenta.
		c.mu.Lock()
		if c.m[roomID] == e {
			delete(c.m, roomID)
		}
		c.mu.Unlock()
	}
	return e.snap, e.err
}

// drop olvida la sala cuando ya no queda nadie conectado.
func (c *snapshots) drop(roomID int64) {
	c.mu.Lock()
	delete(c.m, roomID)
	c.mu.Unlock()
}

func (s *Server) loadSnap(ctx context.Context, code string) (roomSnap, error) {
	var sn roomSnap
	room, err := s.st.GetRoomByCode(ctx, code)
	if err != nil {
		return sn, err
	}
	sn.room = room
	if sn.players, err = s.st.ListPlayers(ctx, room.ID); err != nil {
		return sn, err
	}
	if room.Status == store.RoomLobby {
		return sn, nil
	}
	if sn.game, sn.g, err = s.loadGame(ctx, room.ID); err != nil {
		return sn, err
	}
	sn.events, err = s.st.ListRecentEvents(ctx, sn.game.ID, logSize)
	return sn, err
}

// boardFrom arma el tablero de me a partir de una lectura compartida (mismo
// resultado que buildBoard).
func (s *Server) boardFrom(sn roomSnap, me store.Player) (view.Board, error) {
	b := view.Board{RoomCode: sn.room.Code}
	// me es el jugador de cuando se abrio la conexion: su asiento pudo
	// cambiar (revancha sin los que no aceptaron) o pudo quedar fuera.
	found := false
	for _, p := range sn.players {
		if p.ID == me.ID {
			me, found = p, true
			break
		}
	}
	if !found {
		b.Left = true
		return b, nil
	}
	if sn.room.Status == store.RoomLobby {
		b.Lobby = buildLobby(sn.room, sn.players, me)
		return b, nil
	}
	t, err := buildTable(sn.room.Code, sn.game.Version, sn.g.Clone(), me.Seat,
		me.ID == sn.room.HostPlayerID, sn.events, s.nowMs())
	if err != nil {
		return b, err
	}
	b.Table = t
	return b, nil
}
