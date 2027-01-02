package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofrs/uuid"
	"github.com/gorilla/mux"
	"github.com/meshery/meshery/server/models"
	"github.com/meshery/meshkit/database"
	"github.com/meshery/meshkit/models/events"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// newLocalProviderWithEvents returns a local provider backed by an in-memory
// events table holding one seeded event.
func newLocalProviderWithEvents(t *testing.T) (*models.DefaultLocalProvider, *gorm.DB, uuid.UUID) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open in-memory database: %v", err)
	}
	if err := db.AutoMigrate(&events.Event{}); err != nil {
		t.Fatalf("migrate events: %v", err)
	}
	seeded := events.Event{Status: events.Unread}
	if err := db.Create(&seeded).Error; err != nil {
		t.Fatalf("seed event: %v", err)
	}
	provider := &models.DefaultLocalProvider{
		EventsPersister: &models.EventsPersister{DB: &database.Handler{DB: db}},
	}
	return provider, db, seeded.ID
}

func countEvents(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&events.Event{}).Count(&count).Error; err != nil {
		t.Fatalf("count events: %v", err)
	}
	return count
}

func TestDeleteEventRespondsNotFoundForMissingEvent(t *testing.T) {
	provider, db, seededID := newLocalProviderWithEvents(t)
	h := &Handler{log: newTestLogger(t)}

	deleteID := func(id uuid.UUID) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodDelete, "/api/system/events/"+id.String(), nil)
		req = mux.SetURLVars(req, map[string]string{"id": id.String()})
		rec := httptest.NewRecorder()
		h.DeleteEvent(rec, req, nil, nil, provider)
		return rec
	}

	if rec := deleteID(uuid.Must(uuid.NewV4())); rec.Code != http.StatusNotFound {
		t.Fatalf("missing event: status = %d, want %d; body=%s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
	if got := countEvents(t, db); got != 1 {
		t.Fatalf("event count after missing delete = %d, want 1", got)
	}

	if rec := deleteID(seededID); rec.Code != http.StatusOK {
		t.Fatalf("existing event: status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := countEvents(t, db); got != 0 {
		t.Errorf("event count after delete = %d, want 0", got)
	}
}

func TestBulkDeleteEventRespondsNotFoundWhenNoEventMatches(t *testing.T) {
	provider, db, seededID := newLocalProviderWithEvents(t)
	h := &Handler{log: newTestLogger(t)}

	deleteIDs := func(ids ...uuid.UUID) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(map[string][]uuid.UUID{"ids": ids})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodDelete, "/api/system/events", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.BulkDeleteEvent(rec, req, nil, nil, provider)
		return rec
	}

	if rec := deleteIDs(uuid.Must(uuid.NewV4()), uuid.Must(uuid.NewV4())); rec.Code != http.StatusNotFound {
		t.Fatalf("no matching events: status = %d, want %d; body=%s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
	if got := countEvents(t, db); got != 1 {
		t.Fatalf("event count after unmatched bulk delete = %d, want 1", got)
	}

	if rec := deleteIDs(seededID, uuid.Must(uuid.NewV4())); rec.Code != http.StatusOK {
		t.Fatalf("partly stale list: status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := countEvents(t, db); got != 0 {
		t.Errorf("event count after bulk delete = %d, want 0", got)
	}
}
