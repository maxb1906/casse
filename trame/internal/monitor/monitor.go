// Package monitor surveille en temps réel les branchements et
// débranchements USB et produit un journal horodaté (pour coincer les
// déconnexions intermittentes), complété par l'historique Kernel-PnP.
package monitor

import (
	"context"
	"sort"
	"strings"
	"time"
)

// Dev est un périphérique présent.
type Dev struct {
	InstanceID string `json:"instance_id"`
	Name       string `json:"name"`
}

// Event est un branchement ou débranchement.
type Event struct {
	Time time.Time `json:"time"`
	Kind string    `json:"kind"` // arrived, removed
	Dev  Dev       `json:"device"`
}

// Lister renvoie les périphériques USB présents.
type Lister func() ([]Dev, error)

// Diff compare deux listes.
func Diff(before, after []Dev, now time.Time) []Event {
	b := map[string]Dev{}
	for _, d := range before {
		b[strings.ToUpper(d.InstanceID)] = d
	}
	a := map[string]Dev{}
	for _, d := range after {
		a[strings.ToUpper(d.InstanceID)] = d
	}
	var out []Event
	for k, d := range a {
		if _, ok := b[k]; !ok {
			out = append(out, Event{Time: now, Kind: "arrived", Dev: d})
		}
	}
	for k, d := range b {
		if _, ok := a[k]; !ok {
			out = append(out, Event{Time: now, Kind: "removed", Dev: d})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == "removed"
		}
		return out[i].Dev.InstanceID < out[j].Dev.InstanceID
	})
	return out
}

// Run interroge list toutes les interval et appelle emit à chaque changement.
func Run(ctx context.Context, list Lister, interval time.Duration, emit func(Event)) error {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	prev, err := list()
	if err != nil {
		return err
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-t.C:
			cur, err := list()
			if err != nil {
				continue
			}
			for _, e := range Diff(prev, cur, now) {
				emit(e)
			}
			prev = cur
		}
	}
}

// Flapping repère les périphériques débranchés/rebranchés plusieurs fois
// dans la fenêtre (déconnexions intermittentes).
func Flapping(evs []Event, window time.Duration, min int) map[string]int {
	count := map[string]int{}
	if len(evs) == 0 {
		return count
	}
	last := evs[len(evs)-1].Time
	for _, e := range evs {
		if e.Kind == "removed" && last.Sub(e.Time) <= window {
			count[e.Dev.InstanceID]++
		}
	}
	for k, v := range count {
		if v < min {
			delete(count, k)
		}
	}
	return count
}
