package engine

import (
	"encoding/json"
	"errors"
	"testing"
)

// finishedGame: partida de Ana, Beto (bot) y Caro, ya terminada.
func finishedGame(t *testing.T) *Game {
	t.Helper()
	g, _, err := NewGame([]PlayerInit{{Name: "Ana"}, {Name: "Beto", IsBot: true}, {Name: "Caro"}}, Options{}, newRNG())
	if err != nil {
		t.Fatal(err)
	}
	g.Phase = PhaseFinished
	g.Winner = 0
	return g
}

// La revancha se hace solo si aceptan todos los humanos; los bots aceptan
// siempre. Un voto se puede retirar.
func TestRevanchaPorVotacion(t *testing.T) {
	g := finishedGame(t)
	if yes, total := g.RematchVotes(); yes != 1 || total != 3 {
		t.Fatalf("al terminar: %d/%d, quiero 1/3 (el bot ya acepto)", yes, total)
	}
	all, err := g.VoteRematch(0, true)
	if err != nil || all {
		t.Fatalf("Ana acepta: all=%v err=%v, quiero false", all, err)
	}
	if !g.RematchVoted(0) || g.RematchVoted(2) || !g.RematchVoted(1) {
		t.Fatal("votos por asiento incorrectos")
	}
	if _, err := g.VoteRematch(0, false); err != nil || g.RematchVoted(0) {
		t.Fatalf("Ana retira su voto: err=%v voted=%v", err, g.RematchVoted(0))
	}
	g.VoteRematch(0, true)
	all, err = g.VoteRematch(2, true)
	if err != nil || !all {
		t.Fatalf("aceptan todos: all=%v err=%v, quiero true", all, err)
	}
	if yes, total := g.RematchVotes(); yes != 3 || total != 3 {
		t.Fatalf("todos: %d/%d", yes, total)
	}
	// Los votos viajan con el estado.
	raw, _ := json.Marshal(g)
	var back Game
	if err := json.Unmarshal(raw, &back); err != nil || !back.RematchVoted(2) {
		t.Fatalf("los votos no sobreviven al JSON: %v", err)
	}
}

func TestRevanchaSoloAlTerminar(t *testing.T) {
	g := finishedGame(t)
	g.Phase = PhasePlay
	if _, err := g.VoteRematch(0, true); !errors.Is(err, ErrNotFinished) {
		t.Fatalf("votar en juego: err=%v, quiero ErrNotFinished", err)
	}
	g.Phase = PhaseFinished
	if _, err := g.VoteRematch(7, true); !errors.Is(err, ErrUnknownSeat) {
		t.Fatalf("asiento inexistente: err=%v", err)
	}
}
