// Package httpapi exposes the note store over HTTP.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"notes/internal/store"
	"notes/internal/textutil"
	"notes/internal/version"
)

const (
	// MaxTitleLen is the maximum title length in characters.
	MaxTitleLen = 40
	// DefaultPerPage is the page size used when per_page is not given.
	DefaultPerPage = 10
	// MaxPerPage is the largest accepted per_page value.
	MaxPerPage = 100

	maxBodyBytes = 1 << 20
)

var errInvalidID = errors.New("invalid note id")

// API serves the notes HTTP endpoints.
type API struct {
	store *store.Store
}

// New returns an API backed by s.
func New(s *store.Store) *API {
	return &API{store: s}
}

// Handler returns the router with all endpoints registered.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.healthz)
	mux.HandleFunc("GET /version", a.version)
	mux.HandleFunc("POST /notes", a.createNote)
	mux.HandleFunc("GET /notes", a.listNotes)
	mux.HandleFunc("GET /notes/{id}", a.getNote)
	mux.HandleFunc("GET /stats", a.stats)
	return mux
}

type createRequest struct {
	Title string   `json:"title"`
	Body  string   `json:"body"`
	Tags  []string `json:"tags"`
}

type listResponse struct {
	Page    int          `json:"page"`
	PerPage int          `json:"per_page"`
	Total   int          `json:"total"`
	Notes   []store.Note `json:"notes"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (a *API) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if _, err := w.Write([]byte("ok")); err != nil {
		log.Printf("write healthz response: %v", err)
	}
}

func (a *API) version(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": version.Version})
}

func (a *API) createNote(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		writeError(w, http.StatusBadRequest, "title is required")
		return
	}

	note := a.store.Create(store.Note{
		Title: textutil.Truncate(title, MaxTitleLen),
		Slug:  textutil.Slug(title),
		Body:  req.Body,
		Tags:  req.Tags,
	})
	w.Header().Set("Location", fmt.Sprintf("/notes/%d", note.ID))
	writeJSON(w, http.StatusCreated, note)
}

func (a *API) getNote(w http.ResponseWriter, r *http.Request) {
	note, err := a.findNote(r.PathValue("id"))
	switch {
	case errors.Is(err, errInvalidID):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal error")
	default:
		writeJSON(w, http.StatusOK, note)
	}
}

func (a *API) findNote(raw string) (store.Note, error) {
	id, err := strconv.Atoi(raw)
	if err != nil || id < 1 {
		return store.Note{}, errInvalidID
	}
	var note store.Note
	if n, err := a.store.Get(id); err == nil {
		note = n
	}
	return note, err
}

func (a *API) listNotes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := 1
	page, err := positiveParam(q, "page", 1, 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	perPage, err := positiveParam(q, "per_page", DefaultPerPage, MaxPerPage)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	notes, total := a.store.List(page, perPage)
	writeJSON(w, http.StatusOK, listResponse{Page: page, PerPage: perPage, Total: total, Notes: notes})
}

func (a *API) stats(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.store.Stats())
}

// positiveParam reads a positive integer query parameter.
// A missing parameter yields def; upper limits the value when it is above zero.
func positiveParam(q url.Values, name string, def, upper int) (int, error) {
	raw := q.Get(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	if upper > 0 && v > upper {
		return 0, fmt.Errorf("%s must not exceed %d", name, upper)
	}
	return v, nil
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
