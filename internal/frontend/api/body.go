package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
)

const (
	// maxBodyBytes caps a request body before JSON decoding.
	maxBodyBytes = 1 << 20
	// maxWorkloadsPerRequest caps the workload names of one start, extend or reservation request.
	maxWorkloadsPerRequest = 200
)

// decodeBody reads one JSON value of at most maxBodyBytes and rejects trailing data.
// On failure it writes the response (413 for an oversized body, else 400) and returns false.
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	err := dec.Decode(v)
	if err == nil {
		if _, perr := dec.Token(); !errors.Is(perr, io.EOF) {
			err = errors.New("unexpected data after the JSON value")
		}
	}
	if err == nil {
		return true
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return false
	}
	http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
	return false
}

// normalizeNames drops duplicates (first occurrence wins) and reports whether the count is within the cap.
func normalizeNames(names []string) ([]string, bool) {
	if len(names) > maxWorkloadsPerRequest {
		return nil, false
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out, true
}
