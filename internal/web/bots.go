package web

import (
	"context"
	"errors"
	"sync"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

const (
	maxBotActions = 2000             // limite de seguridad por corrida
	botActTimeout = 10 * time.Second // timeout de cada accion de bot
)

// errNoBotMove indica que, sobre el estado leido en la transaccion, ya no hay
// accion de bot (otro cambio se adelanto). No es un error real.
var errNoBotMove = errors.New("web: sin accion de bot")

// botRunner ejecuta las acciones de los bots de cada sala en segundo plano,
// con a lo sumo una goroutine activa por sala.
type botRunner struct {
	s      *Server
	mu     sync.Mutex
	rooms  map[int64]*botState
	closed bool
	wg     sync.WaitGroup
}

// botState marca si llego un Kick mientras la corrida estaba activa.
type botState struct {
	again bool
}

func newBotRunner(s *Server) *botRunner {
	return &botRunner{s: s, rooms: map[int64]*botState{}}
}

// Kick pide que los bots de la sala actuen si les corresponde. Si ya hay una
// corrida activa, la marca para que vuelva a revisar antes de terminar.
func (b *botRunner) Kick(roomID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	if st, ok := b.rooms[roomID]; ok {
		st.again = true
		return
	}
	st := &botState{}
	b.rooms[roomID] = st
	b.wg.Add(1)
	go b.run(roomID, st)
}

// stop impide nuevas corridas y espera a que terminen las activas (el
// contexto del servidor ya fue cancelado por Close).
func (b *botRunner) stop() {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	b.wg.Wait()
}

// run es la goroutine de una sala.
func (b *botRunner) run(roomID int64, st *botState) {
	defer b.wg.Done()
	for {
		b.mu.Lock()
		st.again = false
		b.mu.Unlock()

		b.loop(roomID)

		b.mu.Lock()
		if st.again && !b.closed && b.s.ctx.Err() == nil {
			b.mu.Unlock()
			continue
		}
		delete(b.rooms, roomID)
		b.mu.Unlock()
		return
	}
}

// loop aplica acciones de bot mientras haya. Las esperas por pausa del
// reloj no cuentan para el limite de acciones.
func (b *botRunner) loop(roomID int64) {
	for acted := 0; acted < maxBotActions; {
		if b.s.ctx.Err() != nil {
			return
		}
		res, err := b.step(roomID)
		if err != nil {
			if b.s.ctx.Err() == nil {
				b.s.log.Printf("web: bots sala %d: %v", roomID, err)
			}
			return
		}
		switch res {
		case botDone:
			return
		case botActed:
			acted++
		}
	}
	b.s.log.Printf("web: bots sala %d: limite de %d acciones alcanzado", roomID, maxBotActions)
}

// Resultado de un paso de bot.
type botResult int

const (
	botDone   botResult = iota // nada que hacer (o la partida termino)
	botActed                   // aplico una accion
	botWaited                  // espero (pausa del reloj o estado cambiado): volver a revisar
)

// botPausePoll es la espera maxima entre revisiones mientras el reloj esta
// pausado por una animacion de robo: el bot vuelve a leer el estado y
// recalcula, asi un cambio de PausedUntil se respeta.
const botPausePoll = 100 * time.Millisecond

// errBotPaused indica que, sobre el estado leido en la transaccion, el reloj
// esta pausado por una animacion: el bot debe esperar. No es un error real.
var errBotPaused = errors.New("web: bot en pausa por animacion")

// botWait calcula la espera antes de una accion de bot: max(delay,
// pausedUntilMs - nowMs).
func botWait(delay time.Duration, pausedUntilMs, nowMs int64) time.Duration {
	if p := time.Duration(pausedUntilMs-nowMs) * time.Millisecond; p > delay {
		return p
	}
	return delay
}

// sleepCtx duerme d o hasta que se cierre el servidor (false).
func (s *Server) sleepCtx(d time.Duration) bool {
	if d <= 0 {
		return s.ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-s.ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// step ejecuta una accion de bot. Antes de actuar espera max(BotDelay,
// PausedUntil - ahora) segun el estado leido; si la pausa es mas larga que
// BotDelay, duerme a lo sumo botPausePoll y vuelve a revisar.
func (b *botRunner) step(roomID int64) (botResult, error) {
	s := b.s
	readCtx, cancelRead := context.WithTimeout(s.ctx, botActTimeout)
	game, g, err := s.loadGame(readCtx, roomID)
	cancelRead()
	if errors.Is(err, store.ErrNotFound) {
		return botDone, nil
	}
	if err != nil {
		return botDone, err
	}
	if game.Status != store.GamePlaying || g.Phase == engine.PhaseFinished {
		return botDone, nil
	}
	if _, _, ok := engine.BotNext(g, newRNG()); !ok {
		return botDone, nil
	}

	if wait := botWait(s.opts.BotDelay, g.Clock.PausedUntilMs, s.nowMs()); wait > s.opts.BotDelay {
		// Pausa por animacion: esperar por tramos y volver a leer el estado.
		if !s.sleepCtx(min(wait, botPausePoll)) {
			return botDone, nil
		}
		return botWaited, nil
	} else if !s.sleepCtx(wait) {
		return botDone, nil
	}

	ctx, cancel := context.WithTimeout(s.ctx, botActTimeout)
	defer cancel()
	rng := newRNG()
	m := &mutation{nowMs: s.nowMs(), step: func(g *engine.Game) ([]engine.Event, error) {
		// Se recalcula sobre el estado leido (y asentado) en la transaccion.
		if g.Paused(g.Clock.RefMs) {
			return nil, errBotPaused
		}
		seat, a, ok := engine.BotNext(g, rng)
		if !ok {
			return nil, errNoBotMove
		}
		return g.Apply(seat, a, rng)
	}}
	_, err = s.st.UpdateGame(ctx, game.ID, m.mutateFunc())
	switch {
	case errors.Is(err, errNoBotMove), errors.Is(err, errBotPaused), errors.Is(err, store.ErrConflict):
		return botWaited, nil // el estado cambio: el proximo paso vuelve a revisar
	case err != nil:
		return botDone, err
	}
	s.hub.Notify(roomID)
	if m.timeUp {
		return botDone, nil // se acabo el tiempo: los bots se detienen
	}
	if m.turnExpired {
		return botWaited, nil // vencio un turno: volver a revisar el estado nuevo
	}
	return botActed, nil
}
