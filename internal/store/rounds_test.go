package store

import (
	"context"
	"errors"
	"testing"
)

func TestDecideRoundAtomic(t *testing.T) {
	ctx := context.Background()
	s, _ := openTemp(t)
	room, host := newRoom(t, s, "NEXT")
	second, err := s.AddPlayer(ctx, room.ID, mustSession(t, s, "second").ID, "B", false, 6)
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.StartGame(ctx, room.ID, []byte("{}"), nil, ModeNoMercy, ClockState{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateGame(ctx, g.ID, func(state []byte) (MutateResult, error) {
		return MutateResult{State: state, Finished: true, Winner: 0}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	p := Player{RoomID: room.ID, SessionID: mustSession(t, s, "waiting").ID, Name: "C"}
	if err := s.ReserveSeat(ctx, g.ID, p, false); err != nil {
		t.Fatal(err)
	}
	vote := RoundVote{GameID: g.ID, PlayerID: host.ID, Needed: 2}
	if started, err := s.DecideRound(ctx, room.ID, vote, nil); err != nil || started {
		t.Fatalf("primer voto: %v, %v", started, err)
	}
	vote.PlayerID = second.ID
	fail := errors.New("reparto fallido")
	_, err = s.DecideRound(ctx, room.ID, vote, func(RoomConfig, []Player) ([]byte, []NewEvent, ClockState, error) {
		return nil, nil, ClockState{}, fail
	})
	if !errors.Is(err, fail) {
		t.Fatalf("error de reparto: %v", err)
	}
	status, err := s.RoundStatus(ctx, g.ID, p.SessionID, second.ID)
	if err != nil || status.Votes != 1 || status.Voted || !status.Reserved {
		t.Fatalf("no se revirtió la votación: %+v, %v", status, err)
	}
	if _, err := s.GetPlayerBySession(ctx, room.ID, p.SessionID); !errors.Is(err, ErrNotFound) {
		t.Fatal("reserva promovida sin reparto")
	}

	// Dos envíos simultáneos del último voto deben producir una sola ronda.
	results := make(chan error, 2)
	for range 2 {
		go func() {
			started, err := s.DecideRound(ctx, room.ID, vote, func(_ RoomConfig, ps []Player) ([]byte, []NewEvent, ClockState, error) {
				if len(ps) != 3 || ps[2].Name != "C" {
					return nil, nil, ClockState{}, fail
				}
				return []byte("{}"), nil, ClockState{}, nil
			})
			if err == nil && !started {
				err = fail
			}
			results <- err
		}()
	}
	first, last := <-results, <-results
	if first != nil {
		first, last = last, first
	}
	if first != nil || !errors.Is(last, ErrConflict) {
		t.Fatalf("doble voto: %v, %v", first, last)
	}
	if ps, err := s.ListPlayers(ctx, room.ID); err != nil || len(ps) != 3 {
		t.Fatalf("asientos: %d, %v", len(ps), err)
	}
}
