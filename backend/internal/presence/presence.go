// Package presence records which editors have a note open (see the
// note-presence spec). Records live in memory only and expire when they are
// not renewed.
package presence

import (
	"slices"
	"sync"
	"time"
)

// TTL is how long a record counts after it was last renewed.
const TTL = 30 * time.Second

type entry struct {
	name        string
	first, last time.Time
	seq         uint64 // order of first recording, for equal times
}

// Registry holds the records of all notes.
type Registry struct {
	mu    sync.Mutex
	now   func() time.Time
	seq   uint64
	notes map[string]map[string]*entry // note ID → client ID → record
}

// New returns an empty registry that reads the time from now.
func New(now func() time.Time) *Registry {
	return &Registry{now: now, notes: map[string]map[string]*entry{}}
}

// Record renews the record of clientID for noteID under name, and returns
// the names of the other clients recorded for the note within TTL, in the
// order they were first recorded.
func (r *Registry) Record(noteID, clientID, name string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	r.sweep(now)
	clients := r.notes[noteID]
	if clients == nil {
		clients = map[string]*entry{}
		r.notes[noteID] = clients
	}
	e := clients[clientID]
	if e == nil {
		r.seq++
		e = &entry{first: now, seq: r.seq}
		clients[clientID] = e
	}
	e.name, e.last = name, now

	others := []*entry{}
	for id, o := range clients {
		if id != clientID {
			others = append(others, o)
		}
	}
	slices.SortFunc(others, func(a, b *entry) int { return int(a.seq) - int(b.seq) })
	names := make([]string, len(others))
	for i, o := range others {
		names[i] = o.name
	}
	return names
}

// Remove drops the record of clientID for noteID.
func (r *Registry) Remove(noteID, clientID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.notes[noteID], clientID)
	if len(r.notes[noteID]) == 0 {
		delete(r.notes, noteID)
	}
}

// sweep drops records older than TTL.
func (r *Registry) sweep(now time.Time) {
	for noteID, clients := range r.notes {
		for id, e := range clients {
			if now.Sub(e.last) > TTL {
				delete(clients, id)
			}
		}
		if len(clients) == 0 {
			delete(r.notes, noteID)
		}
	}
}
