package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"avalancha/internal/engine"
	"avalancha/internal/store"
)

// errClockNotDue indica que, sobre el estado leido en la transaccion del
// vigilante, ni el reloj de partida ni el plazo del turno vencieron (otra
// accion se adelanto). La
// transaccion se revierte sin cambios. No es un error real.
var errClockNotDue = errors.New("web: el reloj aun no llego a cero")

// mutation describe una mutacion de partida dentro de store.UpdateGame.
type mutation struct {
	nowMs int64
	// step aplica la accion sobre el estado ya asentado por Tick. nil = solo
	// Tick (vigilante): si vencio el turno aplica TimeoutTurn; si no vencio
	// nada, devuelve errClockNotDue.
	step func(g *engine.Game) ([]engine.Event, error)
	// timeUp queda en true si la partida termino por tiempo en el Tick
	// previo a la accion (la accion no se aplico).
	timeUp bool
}

// mutateFunc adapta la mutacion a store.MutateFunc: deserializa el estado
// leido dentro de la transaccion, asienta el reloj con Tick(now) y, si la
// partida sigue, aplica step. Devuelve SIEMPRE el reloj actual del engine.
// No llama al store (hay una sola conexion: seria un deadlock).
func (m *mutation) mutateFunc() store.MutateFunc {
	return func(state []byte) (store.MutateResult, error) {
		m.timeUp = false
		var g engine.Game
		if err := json.Unmarshal(state, &g); err != nil {
			return store.MutateResult{}, fmt.Errorf("web: estado de partida corrupto: %w", err)
		}
		wasFinished := g.Phase == engine.PhaseFinished
		evs := g.Tick(m.nowMs)
		switch {
		case !wasFinished && g.Phase == engine.PhaseFinished:
			// Se acabo el tiempo: se guarda el fin de partida y la accion no se aplica.
			m.timeUp = true
		case m.step == nil && g.TurnExpired(g.Clock.RefMs):
			// Vigilante: vencio el turno, el del turno roba y pasa.
			more, err := g.TimeoutTurn(newRNG())
			if err != nil {
				return store.MutateResult{}, err
			}
			evs = append(evs, more...)
		case m.step == nil:
			return store.MutateResult{}, errClockNotDue
		default:
			more, err := m.step(&g)
			if err != nil {
				return store.MutateResult{}, err
			}
			evs = append(evs, more...)
		}
		out, err := json.Marshal(&g)
		if err != nil {
			return store.MutateResult{}, fmt.Errorf("web: serializar partida: %w", err)
		}
		return store.MutateResult{
			State:    out,
			Events:   toStoreEvents(evs),
			Finished: g.Phase == engine.PhaseFinished,
			Winner:   g.Winner,
			Clock:    clockState(&g),
		}, nil
	}
}

// clockState copia el reloj del engine a las columnas del store. Sin reloj
// devuelve el valor cero (remaining_ms NULL).
func clockState(g *engine.Game) store.ClockState {
	c := g.Clock
	if !c.Enabled {
		return store.ClockState{}
	}
	return store.ClockState{
		Enabled:       true,
		RemainingMs:   c.RemainingMs,
		RefMs:         max(c.RefMs, 0),
		PausedUntilMs: max(c.PausedUntilMs, 0),
	}
}

// watchClocks es el vigilante del reloj de partida y del limite por turno:
// cada interval revisa las partidas en curso, termina las que llegaron a cero
// y aplica el vencimiento de los turnos cuyo plazo paso.
func (s *Server) watchClocks(interval time.Duration) {
	defer s.watchWG.Done()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
			s.checkClocks(s.ctx)
			s.checkRematches(s.ctx)
		}
	}
}

// checkClocks hace una pasada del vigilante. Devuelve cuantas partidas
// cambio (fin por tiempo o turno vencido). Registra los errores en el log
// (nunca entra en panico).
func (s *Server) checkClocks(ctx context.Context) int {
	games, err := s.st.ListTimedGames(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Printf("web: vigilante de reloj: %v", err)
		}
		return 0
	}
	ended := 0
	for _, game := range games {
		if ctx.Err() != nil {
			return ended
		}
		var g engine.Game
		if err := json.Unmarshal(game.State, &g); err != nil {
			s.log.Printf("web: vigilante de reloj: partida %d: estado corrupto: %v", game.ID, err)
			continue
		}
		now := s.nowMs()
		if g.Phase == engine.PhaseFinished || (g.RemainingMs(now) != 0 && !g.TurnExpired(now)) {
			continue
		}
		m := &mutation{nowMs: now}
		_, err := s.st.UpdateGame(ctx, game.ID, m.mutateFunc())
		switch {
		case errors.Is(err, errClockNotDue), errors.Is(err, store.ErrConflict):
			continue
		case err != nil:
			if ctx.Err() == nil {
				s.log.Printf("web: vigilante de reloj: partida %d: %v", game.ID, err)
			}
			continue
		}
		ended++
		s.hub.Notify(game.RoomID)
		s.bots.Kick(game.RoomID) // tras un turno vencido puede tocarle a un bot
	}
	return ended
}
