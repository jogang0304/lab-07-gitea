package store

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
)

func newStoreWith(t *testing.T, bodies ...string) *Store {
	t.Helper()
	s := New()
	for i, body := range bodies {
		s.Create(Note{Title: fmt.Sprintf("note %d", i+1), Body: body})
	}
	return s
}

func ids(notes []Note) []int {
	out := make([]int, 0, len(notes))
	for _, n := range notes {
		out = append(out, n.ID)
	}
	return out
}

func TestCreateAssignsSequentialIDs(t *testing.T) {
	s := New()
	for want := 1; want <= 3; want++ {
		n := s.Create(Note{Title: "t"})
		if n.ID != want {
			t.Fatalf("Create() id = %d, want %d", n.ID, want)
		}
		if n.CreatedAt.IsZero() {
			t.Errorf("Create() left created_at empty for id %d", n.ID)
		}
		if n.Tags == nil {
			t.Errorf("Create() left tags nil for id %d, want an empty list", n.ID)
		}
	}
}

func TestGet(t *testing.T) {
	s := newStoreWith(t, "first", "second")

	tests := []struct {
		id       int
		wantBody string
		wantErr  error
	}{
		{id: 1, wantBody: "first"},
		{id: 2, wantBody: "second"},
		{id: 3, wantErr: ErrNotFound},
		{id: 0, wantErr: ErrNotFound},
		{id: -1, wantErr: ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("id=%d", tt.id), func(t *testing.T) {
			n, err := s.Get(tt.id)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Get(%d) error = %v, want %v", tt.id, err, tt.wantErr)
			}
			if n.Body != tt.wantBody {
				t.Errorf("Get(%d) body = %q, want %q", tt.id, n.Body, tt.wantBody)
			}
		})
	}
}

func TestList(t *testing.T) {
	s := newStoreWith(t, "a", "b", "c", "d", "e")

	tests := []struct {
		page, perPage int
		want          []int
	}{
		{page: 1, perPage: 2, want: []int{1, 2}},
		{page: 2, perPage: 2, want: []int{3, 4}},
		{page: 3, perPage: 2, want: []int{5}},
		{page: 4, perPage: 2, want: []int{}},
		{page: 1, perPage: 10, want: []int{1, 2, 3, 4, 5}},
		{page: 1, perPage: 5, want: []int{1, 2, 3, 4, 5}},
		{page: 2, perPage: 5, want: []int{}},
		{page: 0, perPage: 2, want: []int{}},
		{page: 1, perPage: 0, want: []int{}},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("page=%d,per_page=%d", tt.page, tt.perPage), func(t *testing.T) {
			got, total := s.List(tt.page, tt.perPage)
			if !slices.Equal(ids(got), tt.want) {
				t.Errorf("List(%d, %d) ids = %v, want %v", tt.page, tt.perPage, ids(got), tt.want)
			}
			if total != 5 {
				t.Errorf("List(%d, %d) total = %d, want 5", tt.page, tt.perPage, total)
			}
		})
	}
}

func TestStats(t *testing.T) {
	tests := []struct {
		name   string
		bodies []string
		want   Stats
	}{
		{name: "empty store", bodies: nil, want: Stats{}},
		{name: "single note", bodies: []string{"hello"}, want: Stats{Count: 1, AvgBodyLen: 5}},
		{name: "fractional mean", bodies: []string{"ab", "abc"}, want: Stats{Count: 2, AvgBodyLen: 2.5}},
		{name: "cyrillic counted in characters", bodies: []string{"да", "привет", "ок"}, want: Stats{Count: 3, AvgBodyLen: 10.0 / 3}},
		{name: "empty bodies", bodies: []string{"", "", "x"}, want: Stats{Count: 3, AvgBodyLen: 1.0 / 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newStoreWith(t, tt.bodies...).Stats()
			if got != tt.want {
				t.Errorf("Stats() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestConcurrentCreate(t *testing.T) {
	const workers = 50
	s := New()

	var wg sync.WaitGroup
	created := make(chan int, workers)
	for i := range workers {
		wg.Go(func() {
			created <- s.Create(Note{Title: fmt.Sprintf("worker %d", i)}).ID
		})
	}
	wg.Wait()
	close(created)

	seen := make(map[int]bool, workers)
	for id := range created {
		if seen[id] {
			t.Errorf("id %d was handed out twice", id)
		}
		seen[id] = true
	}
	if got := s.Stats().Count; got != workers {
		t.Errorf("Stats().Count = %d after %d concurrent creates, want %d", got, workers, workers)
	}
	for id := 1; id <= workers; id++ {
		if _, err := s.Get(id); err != nil {
			t.Errorf("Get(%d) after concurrent creates: %v", id, err)
		}
	}
}
