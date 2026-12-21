package listing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Dimes2212/5th_semester_course_work_backend/internal/requestctx"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReportListingInvalidID(t *testing.T) {
	handler := NewHandler(NewService(nil, nil))

	router := chi.NewRouter()
	router.Post("/api/v1/listings/{listingID}/report", handler.ReportListing)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/listings/not-a-uuid/report", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("real status %d, needed status %d", rec.Code, http.StatusBadRequest)
	}

	var body struct {
		Error string `json:"error"`
	}

	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if body.Error != "invalid_listing_id" {
		t.Errorf("error = %q, want %q", body.Error, "invalid_listing_id")
	}
}

func TestGetListingInvalidID(t *testing.T) {
	handler := NewHandler(NewService(nil, nil))

	router := chi.NewRouter()
	router.Get("/api/v1/listings/{listingID}", handler.GetListingByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/listings/not-a-uuid", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	var body struct {
		Error string `json:"error"`
	}

	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if rec.Code != 400 || body.Error != "invalid_listing_id" {
		t.Fatalf("real error: %s, code: %v. waited error: invalid_listing_id, code: 400 ", body.Error, rec.Code)
	}
}

func TestDeleteListingInvalidID(t *testing.T) {

	handler := NewHandler(NewService(nil, nil))

	router := chi.NewRouter()
	router.Delete("/api/v1/listings/{listingID}", handler.DeleteListing)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/listings/not-a-uuid", nil)
	rec := httptest.NewRecorder()
	ctx := requestctx.WithCurrentUser(
		req.Context(),
		requestctx.CurrentUser{UserID: "test-user"},
	)
	req = req.WithContext(ctx)

	router.ServeHTTP(rec, req)

	var body struct {
		Error string `json:"error"`
	}

	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if rec.Code != 400 || body.Error != "invalid_listing_id" {
		t.Fatalf("real error: %s, code: %v. waited error: invalid_listing_id, code: 400 ", body.Error, rec.Code)
	}

}

func TestCreateListingInvalidJSON(t *testing.T) {
	handler := NewHandler(NewService(nil, nil))

	router := chi.NewRouter()
	router.Post("/api/v1/listings", handler.CreateListing)

	body := strings.NewReader(`}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/listings", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	var recBody struct {
		Error string `json:"error"`
	}

	if err := json.NewDecoder(rec.Body).Decode(&recBody); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if rec.Code != 400 || recBody.Error != "invalid_request" {
		t.Fatalf("real error: %s, code: %v. waited error: invalid_request, code: 400 ", recBody.Error, rec.Code)
	}

}

func TestCreateListingWithoutUser(t *testing.T) {
	handler := NewHandler(NewService(nil, nil))

	router := chi.NewRouter()
	router.Post("/api/v1/listings", handler.CreateListing)

	body := strings.NewReader(`{
		"category_id": 1,
		"location_id": 1,
		"kind": "lost",
		"title": "Найдены ключи",
		"description": "none",
		"event_at": "2026-12-21T00:00:00Z"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/listings", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	var recBody struct {
		Error string `json:"error"`
	}

	if err := json.NewDecoder(rec.Body).Decode(&recBody); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if rec.Code != 401 || recBody.Error != "unauthorized" {
		t.Fatalf("real error: %s, code: %v. waited error: unauthorized, code: 401 ", recBody.Error, rec.Code)
	}

}

func TestCreateWithoutTitle(t *testing.T) {
	handler := NewHandler(NewService(nil, nil))

	router := chi.NewRouter()
	router.Post("/api/v1/listings", handler.CreateListing)

	body := strings.NewReader(`{
		"category_id": 1,
		"location_id": 1,
		"kind": "lost",
		"title": "",
		"description": "none",
		"event_at": "2026-12-21T00:00:00Z"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/listings", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	ctx := requestctx.WithCurrentUser(
		req.Context(),
		requestctx.CurrentUser{UserID: "test-user"},
	)
	req = req.WithContext(ctx)

	router.ServeHTTP(rec, req)

	var recBody struct {
		Error string `json:"error"`
	}

	if err := json.NewDecoder(rec.Body).Decode(&recBody); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if rec.Code != 400 || recBody.Error != "validation_error" {
		t.Fatalf("real error: %s, code: %v. waited error: validation_error, code: 400 ", recBody.Error, rec.Code)
	}

}

func TestDeleteListingWithoutUser(t *testing.T) {

	handler := NewHandler(NewService(nil, nil))

	router := chi.NewRouter()
	router.Delete("/api/v1/listings/{listingID}", handler.DeleteListing)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/listings/00000000-0000-0000-0000-000000000001", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	var body struct {
		Error string `json:"error"`
	}

	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if rec.Code != 401 || body.Error != "unauthorized" {
		t.Fatalf("real error: %s, code: %v. waited error: unauthorized, code: 401 ", body.Error, rec.Code)
	}

}

func TestReportListingCorrectUUID(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run the database test")
	}

	db, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("create test database pool: %v", err)
	}
	t.Cleanup(db.Close)
	if err := db.Ping(t.Context()); err != nil {
		t.Fatalf("connect to test database: %v", err)
	}

	var userID string
	if err := db.QueryRow(t.Context(), `
		INSERT INTO users (full_name, email, password_hash)
		VALUES ('Test User', 'listing-report-test-' || gen_random_uuid() || '@example.com', 'test-hash')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("create test user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID); err != nil {
			t.Errorf("delete test user: %v", err)
		}
	})

	var listingID string
	if err := db.QueryRow(t.Context(), `
		INSERT INTO listings (author_id, category_id, location_id, kind, title, event_at)
		VALUES ($1, 1, 1, 'lost', 'Test listing', now())
		RETURNING id
	`, userID).Scan(&listingID); err != nil {
		t.Fatalf("create test listing: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(context.Background(), `DELETE FROM listings WHERE id = $1`, listingID); err != nil {
			t.Errorf("delete test listing: %v", err)
		}
	})

	repository := NewRepository(db)
	handler := NewHandler(NewService(repository, nil))

	router := chi.NewRouter()
	router.Post("/api/v1/listings/{listingID}/report", handler.ReportListing)

	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/listings/%s/report", listingID), nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusNoContent, rec.Body.String())
	}

	var reported bool
	if err := db.QueryRow(t.Context(), `SELECT reported FROM listings WHERE id = $1`, listingID).Scan(&reported); err != nil {
		t.Fatalf("read reported flag: %v", err)
	}
	if !reported {
		t.Error("listing was not marked as reported")
	}
}
