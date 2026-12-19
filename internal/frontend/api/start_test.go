package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/murasame29/workload-knocker/internal/policy/runlimit"
	"github.com/murasame29/workload-knocker/internal/workload/model"
)

// startStore starts only workloads named "ok".
type startStore struct {
	fakeStore
	started []string
}

func (s *startStore) Clusters() []model.ClusterRef {
	return []model.ClusterRef{{Env: "stg", Name: "stg-cluster"}}
}

func (s *startStore) Start(_, _, name, _ string, _ time.Time) error {
	s.started = append(s.started, name)
	switch name {
	case "ok", "ok2":
		return nil
	case "conflict":
		return &model.RefusedError{Reason: "replicas is managed by argocd-controller; remove replicas from the manifest"}
	}
	return model.ErrWorkloadNotFound
}

func TestStartHandler_ObservesSuccessAndNotFound(t *testing.T) {
	t.Parallel()

	m := &fakeMetrics{}
	h := NewStartHandler(&startStore{}, m, allowAll{}, runlimit.Defaults{})
	body := `{"env":"stg","namespace":"ns","workloads":["ok","missing"]}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/start", strings.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d", rec.Code, http.StatusOK)
	}
	want := []string{"stg/stg-cluster/start/success", "stg/stg-cluster/start/not_found"}
	if len(m.ops) != len(want) || m.ops[0] != want[0] || m.ops[1] != want[1] {
		t.Fatalf("observations: got %v, want %v", m.ops, want)
	}
}

func TestStartHandler_ReportsActuatorRefusals(t *testing.T) {
	t.Parallel()

	reason := "replicas is managed by argocd-controller; remove replicas from the manifest"
	h := NewStartHandler(&startStore{}, &fakeMetrics{}, allowAll{}, runlimit.Defaults{})

	rec, resp := postStart(t, h, `{"env":"stg","namespace":"ns","workloads":["ok","conflict"]}`)
	if rec.Code != http.StatusOK || !slices.Equal(resp.Started, []string{"ok"}) || resp.Refused["conflict"] != reason {
		t.Errorf("mixed: status=%d resp=%+v", rec.Code, resp)
	}

	rec, resp = postStart(t, h, `{"env":"stg","namespace":"ns","workloads":["conflict"]}`)
	if rec.Code != http.StatusConflict || len(resp.Started) != 0 || resp.Refused["conflict"] != reason {
		t.Errorf("refused only: status=%d resp=%+v, want 409", rec.Code, resp)
	}
}

const startTeamOnly = `
version: 1
rules:
  - env: stg
    namespaces: ["team-*"]
    workloads: ["ok*"]
    actions: [start]
    subjects: {api: true}
`

func postStart(t *testing.T, h *StartHandler, body string) (*httptest.ResponseRecorder, startResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/start", strings.NewReader(body)))
	var resp startResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal %q: %v", rec.Body.String(), err)
	}
	return rec, resp
}

func TestStartHandler_RefusesWorkloadsOutsidePolicy(t *testing.T) {
	t.Parallel()

	store := &startStore{}
	h := NewStartHandler(store, &fakeMetrics{}, apiPolicy(t, startTeamOnly), runlimit.Defaults{})

	rec, resp := postStart(t, h, `{"env":"stg","namespace":"team-a","workloads":["ok","billing"]}`)
	if rec.Code != http.StatusOK || !slices.Equal(resp.Started, []string{"ok"}) || !slices.Equal(resp.Forbidden, []string{"billing"}) {
		t.Errorf("status=%d resp=%+v", rec.Code, resp)
	}
	if slices.Contains(store.started, "billing") {
		t.Errorf("store.Start called for a forbidden workload: %v", store.started)
	}
}

func TestStartHandler_AllForbiddenIs403WithoutTouchingStore(t *testing.T) {
	t.Parallel()

	store := &startStore{}
	h := NewStartHandler(store, &fakeMetrics{}, apiPolicy(t, startTeamOnly), runlimit.Defaults{})
	rec, resp := postStart(t, h, `{"env":"stg","namespace":"other","workloads":["ok"]}`)
	if rec.Code != http.StatusForbidden || len(resp.Forbidden) != 1 || len(store.started) != 0 {
		t.Errorf("status=%d resp=%+v started=%v", rec.Code, resp, store.started)
	}
}

func TestStartHandler_ForbiddenDoesNotRevealExistence(t *testing.T) {
	t.Parallel()

	h := NewStartHandler(&startStore{}, &fakeMetrics{}, apiPolicy(t, startTeamOnly), runlimit.Defaults{})
	_, existing := postStart(t, h, `{"env":"stg","namespace":"other","workloads":["ok"]}`)
	_, missing := postStart(t, h, `{"env":"stg","namespace":"other","workloads":["nonexistent"]}`)
	if !slices.Equal(existing.Forbidden, []string{"ok"}) || !slices.Equal(missing.Forbidden, []string{"nonexistent"}) {
		t.Errorf("existing=%+v missing=%+v, want identical forbidden handling", existing, missing)
	}
}

func TestStartHandler_DeniedCallerGetsUniform403(t *testing.T) {
	t.Parallel()

	store := &startStore{}
	h := NewStartHandler(store, &fakeMetrics{}, apiPolicy(t, startTeamOnly), runlimit.Defaults{})
	for _, body := range []string{
		`{"env":"nope","namespace":"other","workloads":["ok"]}`,
		`{"env":"stg","namespace":"other","workloads":["ok"],"duration":"1h"}`,
	} {
		if rec, _ := postStart(t, h, body); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status=%d, want 403", body, rec.Code)
		}
	}
}

func TestStartHandler_BodyLimits(t *testing.T) {
	t.Parallel()

	h := NewStartHandler(&startStore{}, &fakeMetrics{}, allowAll{}, runlimit.Defaults{})
	post := func(body string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/start", strings.NewReader(body)))
		return rec.Code
	}
	huge := `{"env":"stg","namespace":"ns","workloads":["ok"],"user":"` + strings.Repeat("a", maxBodyBytes) + `"}`
	if got := post(huge); got != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized: %d, want 413", got)
	}
	if got := post(`{"env":"stg","namespace":"ns","workloads":["ok"]} {}`); got != http.StatusBadRequest {
		t.Errorf("trailing data: %d, want 400", got)
	}
	many := `["` + strings.Join(make([]string, maxWorkloadsPerRequest+2), `","`) + `"]`
	if got := post(`{"env":"stg","namespace":"ns","workloads":` + many + `}`); got != http.StatusBadRequest {
		t.Errorf("too many: %d, want 400", got)
	}
}

func TestStartHandler_DuplicateNamesStartOnce(t *testing.T) {
	t.Parallel()

	store := &startStore{}
	h := NewStartHandler(store, &fakeMetrics{}, allowAll{}, runlimit.Defaults{})
	_, resp := postStart(t, h, `{"env":"stg","namespace":"ns","workloads":["ok","ok","ok"]}`)
	if !slices.Equal(resp.Started, []string{"ok"}) || !slices.Equal(store.started, []string{"ok"}) {
		t.Errorf("started=%v store=%v, want one start", resp.Started, store.started)
	}
}
