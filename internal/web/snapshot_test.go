package web

import (
	"bufio"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"avalancha/internal/store"
)

// countingStore cuenta las lecturas de partida.
type countingStore struct {
	store.Store
	games atomic.Int64
}

func (c *countingStore) GetCurrentGame(ctx context.Context, roomID int64) (store.Game, error) {
	c.games.Add(1)
	return c.Store.GetCurrentGame(ctx, roomID)
}

// Con varios jugadores conectados, un cambio en la sala lee la partida de la
// base una sola vez y todos reciben su tablero.
func TestSSESharedSnapshot(t *testing.T) {
	base, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { base.Close() })
	cs := &countingStore{Store: base}
	srv, err := NewServer(cs, Options{ClockInterval: -1, Retention: -1,
		Logger: log.New(tlogWriter{t}, "", 0),
		Limits: Limits{CreatePerMinute: 1e6, CreateBurst: 1e6, ActionsPerSecond: 1e6, ActionsBurst: 1e6}})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	t.Cleanup(srv.Close)
	e := &env{t: t, ts: ts, srv: srv, st: base}

	a := e.newClient()
	code := a.createRoom("Ana")
	a.post("/r/"+code+"/bots", nil)
	a.post("/r/"+code+"/start", nil)
	room, _ := base.GetRoomByCode(context.Background(), code)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var streams []*bufio.Reader
	for i := 0; i < 4; i++ {
		req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/r/"+code+"/events", nil)
		res, err := a.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		br := bufio.NewReader(res.Body)
		readEvent(t, br) // tablero inicial
		streams = append(streams, br)
	}
	// Los bots pueden seguir jugando: esperar a que la sala quede quieta.
	time.Sleep(300 * time.Millisecond)
	for srv.hub.count(room.ID) != 4 {
		time.Sleep(10 * time.Millisecond)
	}

	before := cs.games.Load()
	srv.hub.Notify(room.ID)
	for i, br := range streams {
		if ev, data := readEvent(t, br); ev != "board" || !strings.Contains(strings.Join(data, "\n"), "data-card=") {
			t.Fatalf("stream %d: %q", i, ev)
		}
	}
	if n := cs.games.Load() - before; n != 1 {
		t.Fatalf("un aviso a 4 streams leyo la partida %d veces, quiero 1", n)
	}
}
