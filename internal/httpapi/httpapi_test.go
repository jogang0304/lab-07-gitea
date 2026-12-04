package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"notes/internal/store"
	"notes/internal/version"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(New(store.New()).Handler())
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, method, url, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close response body: %v", err)
		}
	}()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return resp, data
}

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("decode %q: %v", data, err)
	}
	return v
}

func createNote(t *testing.T, srv *httptest.Server, body string) store.Note {
	t.Helper()
	resp, data := do(t, http.MethodPost, srv.URL+"/notes", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /notes %s: status %d, body %s", body, resp.StatusCode, data)
	}
	return decode[store.Note](t, data)
}

func TestHealthz(t *testing.T) {
	srv := newServer(t)
	resp, data := do(t, http.MethodGet, srv.URL+"/healthz", "")
	if resp.StatusCode != http.StatusOK || string(data) != "ok" {
		t.Errorf("GET /healthz = %d %q, want 200 \"ok\"", resp.StatusCode, data)
	}
}

func TestVersion(t *testing.T) {
	old := version.Version
	version.Version = "0123abc"
	t.Cleanup(func() { version.Version = old })

	srv := newServer(t)
	resp, data := do(t, http.MethodGet, srv.URL+"/version", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /version status = %d, want 200", resp.StatusCode)
	}
	if got := decode[map[string]string](t, data)["version"]; got != "0123abc" {
		t.Errorf("GET /version version = %q, want %q", got, "0123abc")
	}
}

func TestCreateNote(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantTitle string
		wantSlug  string
		wantTags  []string
	}{
		{
			name:      "plain",
			body:      `{"title":"Buy milk","body":"2 litres","tags":["home"]}`,
			wantTitle: "Buy milk",
			wantSlug:  "buy-milk",
			wantTags:  []string{"home"},
		},
		{
			name:      "no tags",
			body:      `{"title":"  Call mom  ","body":""}`,
			wantTitle: "Call mom",
			wantSlug:  "call-mom",
			wantTags:  []string{},
		},
		{
			name:      "cyrillic title fits",
			body:      `{"title":"Починить конвейер сборки","body":"срочно"}`,
			wantTitle: "Починить конвейер сборки",
			wantSlug:  "починить-конвейер-сборки",
			wantTags:  []string{},
		},
		{
			name:      "long cyrillic title",
			body:      `{"title":"Разобраться, почему ночная сборка падает на этапе тестов","body":""}`,
			wantTitle: "Разобраться, почему ночная сборка пад...",
			wantSlug:  "разобраться-почему-ночная-сборка-падает-на-этапе-тестов",
			wantTags:  []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServer(t)
			resp, data := do(t, http.MethodPost, srv.URL+"/notes", tt.body)
			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("POST /notes status = %d, want 201 (body %s)", resp.StatusCode, data)
			}
			if loc := resp.Header.Get("Location"); loc != "/notes/1" {
				t.Errorf("Location = %q, want %q", loc, "/notes/1")
			}
			got := decode[store.Note](t, data)
			if got.ID != 1 || got.Title != tt.wantTitle || got.Slug != tt.wantSlug || !slices.Equal(got.Tags, tt.wantTags) {
				t.Errorf("POST /notes = {id:%d title:%q slug:%q tags:%q}, want {id:1 title:%q slug:%q tags:%q}",
					got.ID, got.Title, got.Slug, got.Tags, tt.wantTitle, tt.wantSlug, tt.wantTags)
			}
		})
	}
}

func TestCreateNoteRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "not json", body: `title=x`},
		{name: "missing title", body: `{"body":"x"}`},
		{name: "blank title", body: `{"title":"   "}`},
		{name: "wrong type", body: `{"title":42}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServer(t)
			resp, data := do(t, http.MethodPost, srv.URL+"/notes", tt.body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("POST /notes %s status = %d, want 400", tt.body, resp.StatusCode)
			}
			if decode[errorResponse](t, data).Error == "" {
				t.Errorf("POST /notes %s: response %s has no error message", tt.body, data)
			}
		})
	}
}

func TestGetNote(t *testing.T) {
	srv := newServer(t)
	created := createNote(t, srv, `{"title":"First","body":"hello"}`)

	tests := []struct {
		path       string
		wantStatus int
	}{
		{path: "/notes/1", wantStatus: http.StatusOK},
		{path: "/notes/2", wantStatus: http.StatusNotFound},
		{path: "/notes/999", wantStatus: http.StatusNotFound},
		{path: "/notes/0", wantStatus: http.StatusBadRequest},
		{path: "/notes/-5", wantStatus: http.StatusBadRequest},
		{path: "/notes/abc", wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			resp, data := do(t, http.MethodGet, srv.URL+tt.path, "")
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("GET %s status = %d, want %d (body %s)", tt.path, resp.StatusCode, tt.wantStatus, data)
			}
			if tt.wantStatus != http.StatusOK {
				if decode[errorResponse](t, data).Error == "" {
					t.Errorf("GET %s: response %s has no error message", tt.path, data)
				}
				return
			}
			got := decode[store.Note](t, data)
			if got.ID != created.ID || got.Body != created.Body || !got.CreatedAt.Equal(created.CreatedAt) {
				t.Errorf("GET %s = %+v, want %+v", tt.path, got, created)
			}
		})
	}
}

func TestListNotes(t *testing.T) {
	srv := newServer(t)
	for _, title := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		createNote(t, srv, `{"title":"`+title+`"}`)
	}

	tests := []struct {
		query       string
		wantPage    int
		wantPerPage int
		wantIDs     []int
	}{
		{query: "", wantPage: 1, wantPerPage: 10, wantIDs: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{query: "?page=2", wantPage: 2, wantPerPage: 10, wantIDs: []int{11, 12}},
		{query: "?page=1&per_page=3", wantPage: 1, wantPerPage: 3, wantIDs: []int{1, 2, 3}},
		{query: "?page=4&per_page=3", wantPage: 4, wantPerPage: 3, wantIDs: []int{10, 11, 12}},
		{query: "?page=5&per_page=3", wantPage: 5, wantPerPage: 3, wantIDs: []int{}},
		{query: "?per_page=100", wantPage: 1, wantPerPage: 100, wantIDs: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			resp, data := do(t, http.MethodGet, srv.URL+"/notes"+tt.query, "")
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET /notes%s status = %d, want 200 (body %s)", tt.query, resp.StatusCode, data)
			}
			got := decode[listResponse](t, data)
			gotIDs := make([]int, 0, len(got.Notes))
			for _, n := range got.Notes {
				gotIDs = append(gotIDs, n.ID)
			}
			if got.Page != tt.wantPage || got.PerPage != tt.wantPerPage || got.Total != 12 || !slices.Equal(gotIDs, tt.wantIDs) {
				t.Errorf("GET /notes%s = page %d, per_page %d, total %d, ids %v; want page %d, per_page %d, total 12, ids %v",
					tt.query, got.Page, got.PerPage, got.Total, gotIDs, tt.wantPage, tt.wantPerPage, tt.wantIDs)
			}
		})
	}
}

func TestListNotesRejectsBadParams(t *testing.T) {
	srv := newServer(t)
	for _, query := range []string{"?page=0", "?page=-1", "?page=x", "?per_page=0", "?per_page=101", "?per_page=1.5"} {
		resp, data := do(t, http.MethodGet, srv.URL+"/notes"+query, "")
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET /notes%s status = %d, want 400 (body %s)", query, resp.StatusCode, data)
		}
	}
}

func TestStats(t *testing.T) {
	srv := newServer(t)

	resp, data := do(t, http.MethodGet, srv.URL+"/stats", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /stats status = %d, want 200", resp.StatusCode)
	}
	if got := decode[store.Stats](t, data); got != (store.Stats{}) {
		t.Errorf("GET /stats on empty store = %+v, want zero stats", got)
	}

	for _, body := range []string{"one", "four", "привет!"} {
		createNote(t, srv, `{"title":"t","body":"`+body+`"}`)
	}
	_, data = do(t, http.MethodGet, srv.URL+"/stats", "")
	want := store.Stats{Count: 3, AvgBodyLen: 14.0 / 3}
	if got := decode[store.Stats](t, data); got != want {
		t.Errorf("GET /stats = %+v, want %+v", got, want)
	}
}

func TestUnknownRoutes(t *testing.T) {
	srv := newServer(t)
	tests := []struct {
		method, path string
		wantStatus   int
	}{
		{method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound},
		{method: http.MethodDelete, path: "/notes/1", wantStatus: http.StatusMethodNotAllowed},
		{method: http.MethodPost, path: "/stats", wantStatus: http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		resp, _ := do(t, tt.method, srv.URL+tt.path, "")
		if resp.StatusCode != tt.wantStatus {
			t.Errorf("%s %s status = %d, want %d", tt.method, tt.path, resp.StatusCode, tt.wantStatus)
		}
	}
}
