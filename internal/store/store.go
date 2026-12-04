// Package store keeps notes in memory.
package store

import (
	"errors"
	"slices"
	"sync"
	"time"
	"unicode/utf8"
)

// ErrNotFound is returned when a note with the requested id does not exist.
var ErrNotFound = errors.New("note not found")

// Note is a single note.
type Note struct {
	ID        int       `json:"id"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug"`
	Body      string    `json:"body"`
	Tags      []string  `json:"tags"`
	CreatedAt time.Time `json:"created_at"`
}

// Stats summarizes the stored notes.
type Stats struct {
	Count int `json:"count"`
	// AvgBodyLen is the mean body length in characters (runes), not bytes.
	AvgBodyLen float64 `json:"avg_body_len"`
}

// Store is an in-memory note store, safe for concurrent use.
type Store struct {
	mu     sync.RWMutex
	lastID int
	notes  map[int]Note
}

// New returns an empty store.
func New() *Store {
	return &Store{notes: make(map[int]Note)}
}

// Create stores n under the next free id and returns the stored note.
func (s *Store) Create(n Note) Note {
	n.CreatedAt = time.Now().UTC()
	if n.Tags == nil {
		n.Tags = []string{}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastID++
	n.ID = s.lastID
	s.notes[n.ID] = n
	return n
}

// Get returns the note with the given id or ErrNotFound.
func (s *Store) Get(id int) (Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	n, ok := s.notes[id]
	if !ok {
		return Note{}, ErrNotFound
	}
	return n, nil
}

// List returns one page of notes ordered by id, together with the total number of notes.
// Pages are numbered from 1; a page past the end is empty.
func (s *Store) List(page, perPage int) ([]Note, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	total := len(s.notes)
	if page < 1 || perPage < 1 || total == 0 || page-1 > (total-1)/perPage {
		return []Note{}, total
	}

	ids := make([]int, 0, total)
	for id := range s.notes {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	start := (page - 1) * perPage
	end := start + min(perPage, total-start)

	out := make([]Note, 0, end-start)
	for _, id := range ids[start:end] {
		out = append(out, s.notes[id])
	}
	return out, total
}

// Stats returns the number of notes and their mean body length.
func (s *Store) Stats() Stats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	count := len(s.notes)
	if count == 0 {
		return Stats{}
	}
	total := 0
	for _, n := range s.notes {
		total += utf8.RuneCountInString(n.Body)
	}
	return Stats{Count: count, AvgBodyLen: float64(total) / float64(count)}
}
