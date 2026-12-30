package utils

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	meshkiterrors "github.com/meshery/meshkit/errors"
)

func TestLooksLikeID(t *testing.T) {
	for input, want := range map[string]bool{
		"33dd38b0":                              true,
		"33DD38B0":                              true,
		"33dd38b0-":                             true,
		"33dd38b0-073c":                         true,
		"33dd38b0-073c-4839-b86e-11ce87fc76d5":  true,
		"6ba7b810-9dad-11d1-80b4-00c04fd430c8":  true,
		"d":                                     true,
		"":                                      false,
		"nginx-deployment":                      false,
		"nonexistent-design":                    false,
		"Untitled Design":                       false,
		"33dd38b0073c":                          false,
		"33dd38b0-073c-4839-b86e-11ce87fc76d5a": false,
		" 33dd38b0":                             false,
		"design.yaml":                           false,
	} {
		if got := LooksLikeID(input); got != want {
			t.Errorf("LooksLikeID(%q) = %v, want %v", input, got, want)
		}
	}
}

// designServer answers GET /api/pattern/{id} for the IDs it holds and the
// list with every ID, and counts each kind of request.
type designServer struct {
	ids          []string
	byIDStatus   int // status for every by-ID request; 0 answers normally
	listRequests int
	byIDRequests int
	listQuery    []string
}

func (s *designServer) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/pattern" {
			s.listRequests++
			s.listQuery = append(s.listQuery, r.URL.RawQuery)
			rows := make([]string, 0, len(s.ids))
			for _, id := range s.ids {
				rows = append(rows, fmt.Sprintf(`{"id":%q,"name":"design"}`, id))
			}
			_, _ = fmt.Fprintf(w, `{"patterns":[%s],"totalCount":%d}`, strings.Join(rows, ","), len(s.ids))
			return
		}
		id, ok := strings.CutPrefix(r.URL.Path, "/api/pattern/")
		if !ok {
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.byIDRequests++
		if s.byIDStatus != 0 {
			w.WriteHeader(s.byIDStatus)
			_, _ = fmt.Fprint(w, `{"error":"remote provider responded with HTTP 504 Gateway Timeout"}`)
			return
		}
		for _, known := range s.ids {
			if strings.EqualFold(known, id) {
				_, _ = fmt.Fprintf(w, `{"id":%q,"name":"design"}`, known)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"error":"design not found"}`)
	}
}

// startDesignServer starts s with an authenticated context. MakeRequest logs a
// 404 body at debug level, so the logger is set up as well.
func startDesignServer(t *testing.T, s *designServer) *httptest.Server {
	t.Helper()
	_ = SetupMeshkitLoggerTesting(t, false)
	server := httptest.NewServer(s.handler(t))
	t.Cleanup(server.Close)
	setupAuthenticatedContext(t, server.URL)
	return server
}

func TestValidIdDoesNotListDesignsForFullIDOrName(t *testing.T) {
	const (
		idA = "33dd38b0-073c-4839-b86e-11ce87fc76d5"
		idB = "7893db94-1635-4ccc-bc78-dcf2d9d2f7bf"
	)
	tests := []struct {
		name         string
		input        string
		wantID       string
		wantIsID     bool
		skipIsID     bool // whether an unknown ID counts as an ID is ValidId's own rule
		wantByID     int
		wantListReqs int
	}{
		{
			name:     "given a stored full ID when ValidId then one request confirms it",
			input:    idA,
			wantID:   idA,
			wantIsID: true,
			wantByID: 1,
		},
		{
			name:     "given a stored full ID in upper case when ValidId then it is confirmed without the list",
			input:    strings.ToUpper(idB),
			wantID:   strings.ToUpper(idB),
			wantIsID: true,
			wantByID: 1,
		},
		{
			name:     "given an unknown full ID when ValidId then the list is not read",
			input:    "11111111-2222-4333-8444-555555555555",
			wantID:   "11111111-2222-4333-8444-555555555555",
			skipIsID: true,
			wantByID: 1,
		},
		{
			name:   "given the nil ID when ValidId then no request is made",
			input:  nilID,
			wantID: nilID,
		},
		{
			name:   "given a name that cannot be an ID when ValidId then no request is made",
			input:  "nginx-deployment",
			wantID: "nginx-deployment",
		},
		{
			name:         "given an ID prefix when ValidId then the list is read",
			input:        "7893db94",
			wantID:       idB,
			wantIsID:     true,
			wantListReqs: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &designServer{ids: []string{idA, idB}}
			server := startDesignServer(t, s)

			gotID, gotIsID, err := ValidId(server.URL, tt.input, "pattern")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotID != tt.wantID || (!tt.skipIsID && gotIsID != tt.wantIsID) {
				t.Errorf("ValidId(%q) = (%q, %v), want (%q, %v)", tt.input, gotID, gotIsID, tt.wantID, tt.wantIsID)
			}
			if s.byIDRequests != tt.wantByID || s.listRequests != tt.wantListReqs {
				t.Errorf("requests: by ID %d, list %d; want by ID %d, list %d", s.byIDRequests, s.listRequests, tt.wantByID, tt.wantListReqs)
			}
		})
	}
}

func TestValidIdReturnsFullIDLookupFailure(t *testing.T) {
	const id = "33dd38b0-073c-4839-b86e-11ce87fc76d5"
	s := &designServer{ids: []string{id}, byIDStatus: http.StatusGatewayTimeout}
	server := startDesignServer(t, s)

	_, _, err := ValidId(server.URL, id, "pattern")
	if err == nil {
		t.Fatal("expected the failed lookup to be returned")
	}
	if got := meshkiterrors.GetCode(err); got != ErrFailReqStatusCode {
		t.Errorf("error code = %q, want %q", got, ErrFailReqStatusCode)
	}
	if s.listRequests != 0 {
		t.Errorf("a failed full-ID lookup read the list %d times", s.listRequests)
	}
}

func TestGetIDDoesNotPopulatePatternFile(t *testing.T) {
	s := &designServer{ids: []string{"33dd38b0-073c-4839-b86e-11ce87fc76d5"}}
	server := startDesignServer(t, s)

	if _, err := GetID(server.URL, "pattern"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(s.listQuery) == 0 {
		t.Fatal("GetID did not read the list")
	}
	for _, q := range s.listQuery {
		if strings.Contains(q, "populate") {
			t.Errorf("GetID asked for %q; only IDs are read, so nothing should be populated", q)
		}
	}
}

func TestResolveDesignTargetFullID(t *testing.T) {
	const (
		idA = "33dd38b0-073c-4839-b86e-11ce87fc76d5"
		idB = "7893db94-1635-4ccc-bc78-dcf2d9d2f7bf"
	)

	t.Run("given a stored full ID then one request resolves it", func(t *testing.T) {
		s := &designServer{ids: []string{idA, idB}}
		server := startDesignServer(t, s)

		got, isID, err := ResolveDesignTarget(server.URL, strings.ToUpper(idA))
		if err != nil || !isID || got != idA {
			t.Fatalf("ResolveDesignTarget = (%q, %v, %v), want (%q, true, nil)", got, isID, err, idA)
		}
		if s.byIDRequests != 1 || s.listRequests != 0 {
			t.Errorf("requests: by ID %d, list %d; want 1 and 0", s.byIDRequests, s.listRequests)
		}
	})

	t.Run("given an unknown full ID then the list is still read for names", func(t *testing.T) {
		s := &designServer{ids: []string{idA}}
		server := startDesignServer(t, s)

		if _, _, err := ResolveDesignTarget(server.URL, idB); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if s.byIDRequests != 1 || s.listRequests == 0 {
			t.Errorf("requests: by ID %d, list %d; want 1 and at least 1", s.byIDRequests, s.listRequests)
		}
	})

	t.Run("given a failing full-ID lookup then the error is returned", func(t *testing.T) {
		s := &designServer{ids: []string{idA}, byIDStatus: http.StatusGatewayTimeout}
		server := startDesignServer(t, s)

		_, isID, err := ResolveDesignTarget(server.URL, idA)
		if err == nil || isID {
			t.Fatalf("ResolveDesignTarget = (isID %v, err %v), want the lookup error", isID, err)
		}
		if s.listRequests != 0 {
			t.Errorf("a failed full-ID lookup read the list %d times", s.listRequests)
		}
	})
}

func TestValidIdFilterStillReadsList(t *testing.T) {
	const id = "33dd38b0-073c-4839-b86e-11ce87fc76d5"
	_ = SetupMeshkitLoggerTesting(t, false)
	var listRequests, otherRequests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/filter" {
			listRequests++
			_, _ = fmt.Fprintf(w, `{"filters":[{"id":%q,"name":"filter"}],"total_count":1}`, id)
			return
		}
		otherRequests++
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	setupAuthenticatedContext(t, server.URL)

	gotID, isID, err := ValidId(server.URL, id, "filter")
	if err != nil || !isID || gotID != id {
		t.Fatalf("ValidId = (%q, %v, %v), want (%q, true, nil)", gotID, isID, err, id)
	}
	if listRequests != 1 || otherRequests != 0 {
		t.Errorf("requests: list %d, other %d; want 1 and 0", listRequests, otherRequests)
	}
}
