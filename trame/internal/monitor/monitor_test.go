package monitor

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestDiffAndRun(t *testing.T) {
	a := Dev{InstanceID: `USB\VID_05E0&PID_1200\S1`, Name: "Douchette"}
	b := Dev{InstanceID: `USB\VID_046D&PID_C077\X`, Name: "Souris"}
	ev := Diff([]Dev{a, b}, []Dev{b}, time.Now())
	if len(ev) != 1 || ev[0].Kind != "removed" || ev[0].Dev.Name != "Douchette" {
		t.Fatal(ev)
	}
	// Simulation : la douchette décroche puis revient.
	var mu sync.Mutex
	states := [][]Dev{{a, b}, {b}, {a, b}, {b}, {a, b}}
	i := 0
	list := func() ([]Dev, error) {
		mu.Lock()
		defer mu.Unlock()
		s := states[min(i, len(states)-1)]
		i++
		return s, nil
	}
	var got []Event
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_ = Run(ctx, list, 20*time.Millisecond, func(e Event) { got = append(got, e) })
	if len(got) != 4 {
		t.Fatalf("%d événements: %+v", len(got), got)
	}
	if f := Flapping(got, time.Minute, 2); f[a.InstanceID] != 2 {
		t.Fatal(f)
	}
}
