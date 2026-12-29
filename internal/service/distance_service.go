package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"delivery-service/internal/logger"
)

type DistanceCalculator interface {
	GetDistance(origin, destination []string) (int, error)
}

// routesFieldMask declares which fields the Routes API should return. It is
// required by the API; requests without it are rejected.
const routesFieldMask = "routes.distanceMeters,routes.duration"

// defaultHTTPClient has a timeout so a slow/hung Google API cannot block
// request handlers indefinitely.
var defaultHTTPClient = &http.Client{Timeout: 10 * time.Second}

type GoogleDistanceService struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
}

func (g *GoogleDistanceService) httpClient() *http.Client {
	if g.HTTPClient != nil {
		return g.HTTPClient
	}
	return defaultHTTPClient
}

// ---- Routes API (v2) payloads ----

type latLng struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type waypoint struct {
	Location struct {
		LatLng latLng `json:"latLng"`
	} `json:"location"`
}

type computeRoutesRequest struct {
	Origin      waypoint `json:"origin"`
	Destination waypoint `json:"destination"`
	TravelMode  string   `json:"travelMode"`
}

type computeRoutesResponse struct {
	Routes []struct {
		DistanceMeters int64 `json:"distanceMeters"`
	} `json:"routes"`
}

// routesErrorResponse mirrors the standard Google API error envelope returned
// by the Routes API for non-2xx responses.
type routesErrorResponse struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

func waypointFromCoordinates(coord []string) (waypoint, error) {
	var wp waypoint
	if len(coord) != 2 {
		return wp, fmt.Errorf("coordinate must contain exactly two values")
	}
	lat, err := strconv.ParseFloat(coord[0], 64)
	if err != nil {
		return wp, fmt.Errorf("invalid latitude %q: %w", coord[0], err)
	}
	lng, err := strconv.ParseFloat(coord[1], 64)
	if err != nil {
		return wp, fmt.Errorf("invalid longitude %q: %w", coord[1], err)
	}
	wp.Location.LatLng = latLng{Latitude: lat, Longitude: lng}
	return wp, nil
}

func (g *GoogleDistanceService) GetDistance(origin, destination []string) (int, error) {
	logger.Info("GetDistance called with origin=%v destination=%v", origin, destination)

	apiKey := g.APIKey
	if apiKey == "" {
		logger.Error("GOOGLE_MAPS_API_KEY is missing")
		return 0, fmt.Errorf("GOOGLE_MAPS_API_KEY is missing")
	}

	originWP, err := waypointFromCoordinates(origin)
	if err != nil {
		logger.Error("invalid origin coordinate: %v", err)
		return 0, err
	}
	destinationWP, err := waypointFromCoordinates(destination)
	if err != nil {
		logger.Error("invalid destination coordinate: %v", err)
		return 0, err
	}

	reqBody, err := json.Marshal(computeRoutesRequest{
		Origin:      originWP,
		Destination: destinationWP,
		TravelMode:  "DRIVE",
	})
	if err != nil {
		logger.Error("failed to marshal Routes API request: %v", err)
		return 0, err
	}

	req, err := http.NewRequest(http.MethodPost, g.BaseURL, bytes.NewReader(reqBody))
	if err != nil {
		logger.Error("failed to build Routes API request: %v", err)
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", apiKey)
	req.Header.Set("X-Goog-FieldMask", routesFieldMask)

	logger.Info("calling Google Routes API: %s", g.BaseURL)
	resp, err := g.httpClient().Do(req)
	if err != nil {
		logger.Error("failed to call Google Routes API: %v", err)
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var apiErr routesErrorResponse
		_ = json.NewDecoder(resp.Body).Decode(&apiErr) // best effort
		logger.Error("Routes API rejected the request: http_status=%d status=%s message=%s",
			resp.StatusCode, apiErr.Error.Status, apiErr.Error.Message)
		if apiErr.Error.Message != "" {
			return 0, fmt.Errorf("google routes API error: http_status=%d status=%s error_message=%s",
				resp.StatusCode, apiErr.Error.Status, apiErr.Error.Message)
		}
		return 0, fmt.Errorf("google routes API error: http_status=%d", resp.StatusCode)
	}

	var data computeRoutesResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		logger.Error("failed to decode Routes API response: %v", err)
		return 0, err
	}

	if len(data.Routes) == 0 {
		logger.Error("Routes API returned no routes")
		return 0, fmt.Errorf("google routes API error: status=NO_ROUTES")
	}

	distance := data.Routes[0].DistanceMeters
	if distance <= 0 {
		logger.Error("Routes API returned an invalid distance: %d", distance)
		return 0, fmt.Errorf("google routes API error: status=INVALID_DISTANCE")
	}

	logger.Info("GetDistance succeeded with distance=%d", distance)
	return int(distance), nil
}
