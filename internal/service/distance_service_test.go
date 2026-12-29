package service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGoogleDistanceService_GetDistance_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if got := r.Header.Get("X-Goog-Api-Key"); got != "test-key" {
			t.Errorf("expected X-Goog-Api-Key=test-key, got %q", got)
		}
		if got := r.Header.Get("X-Goog-FieldMask"); got != routesFieldMask {
			t.Errorf("unexpected X-Goog-FieldMask: %q", got)
		}

		body, _ := io.ReadAll(r.Body)
		var payload computeRoutesRequest
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("invalid request body: %v", err)
		}
		if payload.Origin.Location.LatLng.Latitude != 22.3193 ||
			payload.Origin.Location.LatLng.Longitude != 114.1694 {
			t.Errorf("unexpected origin: %+v", payload.Origin)
		}
		if payload.TravelMode != "DRIVE" {
			t.Errorf("expected travelMode DRIVE, got %s", payload.TravelMode)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"routes": [{"distanceMeters": 12345}]}`))
	}))
	defer server.Close()

	svc := &GoogleDistanceService{
		APIKey:     "test-key",
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	}

	dist, err := svc.GetDistance(
		[]string{"22.3193", "114.1694"},
		[]string{"22.3964", "114.1095"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dist != 12345 {
		t.Errorf("expected distance 12345, got %d", dist)
	}
}

func TestGoogleDistanceService_GetDistance_MissingAPIKey(t *testing.T) {
	svc := &GoogleDistanceService{BaseURL: "http://example.com"}
	if _, err := svc.GetDistance(
		[]string{"22.3193", "114.1694"},
		[]string{"22.3964", "114.1095"},
	); err == nil {
		t.Fatal("expected an error when API key is missing, got nil")
	}
}

func TestGoogleDistanceService_GetDistance_InvalidCoordinate(t *testing.T) {
	svc := &GoogleDistanceService{APIKey: "test-key", BaseURL: "http://example.com"}
	if _, err := svc.GetDistance(
		[]string{"not-a-number", "114.1694"},
		[]string{"22.3964", "114.1095"},
	); err == nil {
		t.Fatal("expected an error for an invalid coordinate, got nil")
	}
}

func TestGoogleDistanceService_GetDistance_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	svc := &GoogleDistanceService{
		APIKey:     "test-key",
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	}

	if _, err := svc.GetDistance(
		[]string{"22.3193", "114.1694"},
		[]string{"22.3964", "114.1095"},
	); err == nil || !strings.Contains(err.Error(), "http_status=500") {
		t.Fatalf("expected an http_status=500 error, got %v", err)
	}
}

func TestGoogleDistanceService_GetDistance_RequestDenied(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{
			"error": {
				"code": 403,
				"status": "PERMISSION_DENIED",
				"message": "Routes API has not been used in project or it is disabled."
			}
		}`))
	}))
	defer server.Close()

	svc := &GoogleDistanceService{
		APIKey:     "bad-key",
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	}

	_, err := svc.GetDistance(
		[]string{"22.3193", "114.1694"},
		[]string{"22.3964", "114.1095"},
	)
	if err == nil {
		t.Fatal("expected an error for a denied request, got nil")
	}
	if !strings.Contains(err.Error(), "PERMISSION_DENIED") {
		t.Errorf("expected error to contain status PERMISSION_DENIED, got %v", err)
	}
	if !strings.Contains(err.Error(), "it is disabled") {
		t.Errorf("expected error to surface Google message, got %v", err)
	}
}

func TestGoogleDistanceService_GetDistance_NoRoutes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"routes": []}`))
	}))
	defer server.Close()

	svc := &GoogleDistanceService{
		APIKey:     "test-key",
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	}

	if _, err := svc.GetDistance(
		[]string{"22.3193", "114.1694"},
		[]string{"22.3964", "114.1095"},
	); err == nil || !strings.Contains(err.Error(), "NO_ROUTES") {
		t.Fatalf("expected a NO_ROUTES error, got %v", err)
	}
}
