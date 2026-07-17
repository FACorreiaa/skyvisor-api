package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"strings"

	"github.com/FACorreiaa/skyvisor-api/internal/accounts"
	"github.com/FACorreiaa/skyvisor-api/internal/assistant"
	"github.com/FACorreiaa/skyvisor-api/internal/auth"
	"github.com/FACorreiaa/skyvisor-api/internal/aviation"
	"github.com/FACorreiaa/skyvisor-api/internal/billing"
	"github.com/FACorreiaa/skyvisor-api/internal/devices"
	"github.com/FACorreiaa/skyvisor-api/internal/domain"
	"github.com/FACorreiaa/skyvisor-api/internal/shares"
	"github.com/FACorreiaa/skyvisor-api/internal/trips"
	"github.com/FACorreiaa/skyvisor-api/internal/watches"
)

type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, token string) (auth.Principal, error) {
	switch token {
	case "alice-token":
		return auth.Principal{Issuer: "https://issuer.test", Subject: "oidc|alice", Email: "alice@example.com", EmailVerified: true}, nil
	case "bob-token":
		return auth.Principal{Issuer: "https://issuer.test", Subject: "oidc|bob", Email: "bob@example.com", EmailVerified: true}, nil
	default:
		return auth.Principal{}, auth.ErrInvalidToken
	}
}

type fakeImporter struct{}

func (fakeImporter) ExtractItinerary(_ context.Context, text string) (assistant.Itinerary, error) {
	if !strings.Contains(text, "TP1363") {
		return assistant.Itinerary{}, assistant.ErrNoItinerary
	}
	return assistant.Itinerary{
		Name: "Lisbon to London",
		Segments: []assistant.ItinerarySegment{{
			FlightNumber:     "tp1363",
			DepartureIATA:    "lis",
			ArrivalIATA:      "lhr",
			DepartsAt:        "2026-08-10T15:00:00+01:00",
			BookingReference: "abc123",
		}},
	}, nil
}

func testRouter() http.Handler {
	return testRouterWithFlights(aviation.StaticSource{
		Flights: map[string]domain.Flight{
			"TP1363": {
				Number:        "TP1363",
				Status:        "scheduled",
				Airline:       "TAP",
				DepartureIATA: "LIS",
				ArrivalIATA:   "LHR",
				DepartureGate: "A12",
			},
		},
	})
}

func testRouterWithFlights(flights aviation.Source) http.Handler {
	return New(Dependencies{
		Auth:     fakeVerifier{},
		Accounts: accounts.NewMemoryStore(),
		Trips:    trips.NewMemoryStore(),
		Watches:  watches.NewMemoryStore(),
		Shares:   shares.NewMemoryStore(),
		Devices:  devices.NewMemoryStore(),
		Flights:  flights,
		Importer: fakeImporter{},
		Billing:  billing.New(billing.Config{DevMode: true}),
		Ready:    func(context.Context) error { return nil },
	})
}

func authenticatedRequest(method, target, body, token string) *http.Request {
	request := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	request.Header.Set("Authorization", "Bearer "+token)
	return request
}

func TestHealthAndAuthentication(t *testing.T) {
	t.Parallel()
	router := testRouter()

	health := httptest.NewRecorder()
	router.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d", health.Code)
	}

	tests := []struct {
		name          string
		authorization string
	}{
		{name: "missing header"},
		{name: "wrong scheme", authorization: "Basic alice-token"},
		{name: "invalid token", authorization: "Bearer rejected-token"},
		{name: "extra token parts", authorization: "Bearer alice-token extra"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
			request.Header.Set("Authorization", tt.authorization)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
			}
		})
	}

	me := httptest.NewRecorder()
	router.ServeHTTP(me, authenticatedRequest(http.MethodGet, "/v1/me", "", "alice-token"))
	if me.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", me.Code, me.Body.String())
	}
	var first struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
		Identity auth.Principal `json:"identity"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &first); err != nil {
		t.Fatalf("decode me response: %v", err)
	}
	if first.Account.ID == "" || first.Identity.Subject != "oidc|alice" {
		t.Fatalf("me response = %s", me.Body.String())
	}

	again := httptest.NewRecorder()
	router.ServeHTTP(again, authenticatedRequest(http.MethodGet, "/v1/me", "", "alice-token"))
	var second struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(again.Body.Bytes(), &second); err != nil {
		t.Fatalf("decode second me response: %v", err)
	}
	if second.Account.ID != first.Account.ID {
		t.Fatalf("account ID changed between requests: %q then %q", first.Account.ID, second.Account.ID)
	}
}

func TestTripsAreScopedToOIDCSubject(t *testing.T) {
	t.Parallel()
	router := testRouter()

	create := httptest.NewRecorder()
	router.ServeHTTP(create, authenticatedRequest(
		http.MethodPost,
		"/v1/trips",
		`{"name":"Lisbon to London","segments":[{"flight_number":" tp 1363 ","departure_iata":"lis","arrival_iata":"lhr"}]}`,
		"alice-token",
	))
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", create.Code, create.Body.String())
	}
	var created domain.Trip
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created trip: %v", err)
	}
	if len(created.Segments) != 1 || created.Segments[0].FlightNumber != "TP1363" ||
		created.Segments[0].DepartureIATA != "LIS" || created.Segments[0].ArrivalIATA != "LHR" {
		t.Fatalf("normalized segments = %#v", created.Segments)
	}

	invalid := httptest.NewRecorder()
	router.ServeHTTP(invalid, authenticatedRequest(
		http.MethodPost,
		"/v1/trips",
		`{"name":"Bad","segments":[{"flight_number":"TP1","departure_iata":"LISBON"}]}`,
		"alice-token",
	))
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid segment status = %d, body = %s", invalid.Code, invalid.Body.String())
	}

	for _, test := range []struct {
		name      string
		token     string
		wantCount int
	}{
		{name: "owner sees trip", token: "alice-token", wantCount: 1},
		{name: "different subject is isolated", token: "bob-token", wantCount: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/trips", "", test.token))
			if response.Code != http.StatusOK {
				t.Fatalf("list status = %d, body = %s", response.Code, response.Body.String())
			}
			var payload struct {
				Data []domain.Trip `json:"data"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode trip list: %v", err)
			}
			if len(payload.Data) != test.wantCount {
				t.Fatalf("trip count = %d, want %d", len(payload.Data), test.wantCount)
			}
		})
	}

	deleteOtherOwner := httptest.NewRecorder()
	router.ServeHTTP(deleteOtherOwner, authenticatedRequest(http.MethodDelete, "/v1/trips/"+created.ID, "", "bob-token"))
	if deleteOtherOwner.Code != http.StatusNotFound {
		t.Fatalf("other-owner delete status = %d, want %d", deleteOtherOwner.Code, http.StatusNotFound)
	}
}

func TestImportTrip(t *testing.T) {
	t.Parallel()
	router := testRouter()

	imported := httptest.NewRecorder()
	router.ServeHTTP(imported, authenticatedRequest(
		http.MethodPost,
		"/v1/trips/import",
		`{"text":"Booking ABC123: flight TP1363 Lisbon to London on 10 Aug"}`,
		"alice-token",
	))
	if imported.Code != http.StatusCreated {
		t.Fatalf("import status = %d, body = %s", imported.Code, imported.Body.String())
	}
	var created domain.Trip
	if err := json.Unmarshal(imported.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode imported trip: %v", err)
	}
	if len(created.Segments) != 1 || created.Segments[0].FlightNumber != "TP1363" ||
		created.Segments[0].DepartureIATA != "LIS" || created.Segments[0].BookingReference != "ABC123" {
		t.Fatalf("imported segments = %#v", created.Segments)
	}

	noFlights := httptest.NewRecorder()
	router.ServeHTTP(noFlights, authenticatedRequest(
		http.MethodPost,
		"/v1/trips/import",
		`{"text":"Dinner reservation for two at 8pm"}`,
		"alice-token",
	))
	if noFlights.Code != http.StatusUnprocessableEntity {
		t.Fatalf("no-flights import status = %d, body = %s", noFlights.Code, noFlights.Body.String())
	}

	blank := httptest.NewRecorder()
	router.ServeHTTP(blank, authenticatedRequest(http.MethodPost, "/v1/trips/import", `{"text":"  "}`, "alice-token"))
	if blank.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank import status = %d", blank.Code)
	}

	unavailable := New(Dependencies{
		Auth:     fakeVerifier{},
		Accounts: accounts.NewMemoryStore(),
		Trips:    trips.NewMemoryStore(),
		Flights:  aviation.New(""),
		Ready:    func(context.Context) error { return nil },
	})
	disabled := httptest.NewRecorder()
	unavailable.ServeHTTP(disabled, authenticatedRequest(http.MethodPost, "/v1/trips/import", `{"text":"TP1363"}`, "alice-token"))
	if disabled.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled import status = %d", disabled.Code)
	}
}

func TestImportTripPDF(t *testing.T) {
	t.Parallel()
	router := testRouter()

	// Missing file part.
	noFile := &bytes.Buffer{}
	noFileWriter := multipart.NewWriter(noFile)
	_ = noFileWriter.WriteField("other", "x")
	_ = noFileWriter.Close()
	missing := httptest.NewRequest(http.MethodPost, "/v1/trips/import/pdf", noFile)
	missing.Header.Set("Authorization", "Bearer alice-token")
	missing.Header.Set("Content-Type", noFileWriter.FormDataContentType())
	missingResp := httptest.NewRecorder()
	router.ServeHTTP(missingResp, missing)
	if missingResp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing-file status = %d, body = %s", missingResp.Code, missingResp.Body.String())
	}

	// Non-PDF bytes in the file field -> unreadable.
	garbage := &bytes.Buffer{}
	garbageWriter := multipart.NewWriter(garbage)
	part, _ := garbageWriter.CreateFormFile("file", "ticket.pdf")
	_, _ = part.Write([]byte("this is not a pdf"))
	_ = garbageWriter.Close()
	bad := httptest.NewRequest(http.MethodPost, "/v1/trips/import/pdf", garbage)
	bad.Header.Set("Authorization", "Bearer alice-token")
	bad.Header.Set("Content-Type", garbageWriter.FormDataContentType())
	badResp := httptest.NewRecorder()
	router.ServeHTTP(badResp, bad)
	if badResp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("garbage-pdf status = %d, body = %s", badResp.Code, badResp.Body.String())
	}
}

func TestReadinessFailure(t *testing.T) {
	t.Parallel()
	router := New(Dependencies{
		Auth:     fakeVerifier{},
		Accounts: accounts.NewMemoryStore(),
		Trips:    trips.NewMemoryStore(),
		Watches:  watches.NewMemoryStore(),
		Flights:  aviation.New(""),
		Ready:    func(context.Context) error { return errors.New("database unavailable") },
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestWatchesAndSoftPaywall(t *testing.T) {
	t.Parallel()
	router := testRouter()

	create := httptest.NewRecorder()
	router.ServeHTTP(create, authenticatedRequest(
		http.MethodPost,
		"/v1/watches",
		`{"flight_number":"tp1363"}`,
		"alice-token",
	))
	if create.Code != http.StatusCreated {
		t.Fatalf("create watch status = %d, body = %s", create.Code, create.Body.String())
	}
	var first domain.Watch
	if err := json.Unmarshal(create.Body.Bytes(), &first); err != nil {
		t.Fatalf("decode watch: %v", err)
	}
	if first.FlightNumber != "TP1363" || first.Flight == nil || first.Flight.DepartureGate != "A12" {
		t.Fatalf("created watch = %#v", first)
	}

	second := httptest.NewRecorder()
	router.ServeHTTP(second, authenticatedRequest(
		http.MethodPost,
		"/v1/watches",
		`{"flight_number":"BA492"}`,
		"alice-token",
	))
	if second.Code != http.StatusPaymentRequired {
		t.Fatalf("second watch status = %d, body = %s", second.Code, second.Body.String())
	}

	upgrade := httptest.NewRecorder()
	router.ServeHTTP(upgrade, authenticatedRequest(http.MethodPost, "/v1/billing/dev-activate-pro", "", "alice-token"))
	if upgrade.Code != http.StatusOK {
		t.Fatalf("dev upgrade status = %d, body = %s", upgrade.Code, upgrade.Body.String())
	}

	allowed := httptest.NewRecorder()
	router.ServeHTTP(allowed, authenticatedRequest(
		http.MethodPost,
		"/v1/watches",
		`{"flight_number":"BA492"}`,
		"alice-token",
	))
	if allowed.Code != http.StatusCreated {
		t.Fatalf("pro second watch status = %d, body = %s", allowed.Code, allowed.Body.String())
	}

	list := httptest.NewRecorder()
	router.ServeHTTP(list, authenticatedRequest(http.MethodGet, "/v1/watches", "", "alice-token"))
	if list.Code != http.StatusOK {
		t.Fatalf("list watches status = %d", list.Code)
	}
	var payload struct {
		Data []domain.Watch `json:"data"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(payload.Data) != 2 {
		t.Fatalf("watch count = %d, want 2", len(payload.Data))
	}

	me := httptest.NewRecorder()
	router.ServeHTTP(me, authenticatedRequest(http.MethodGet, "/v1/me", "", "alice-token"))
	if me.Code != http.StatusOK {
		t.Fatalf("me status = %d", me.Code)
	}
	if !strings.Contains(me.Body.String(), `"plan":"pro"`) {
		t.Fatalf("me body missing pro plan: %s", me.Body.String())
	}
}

func TestImportTripUnavailableStillHasWatchesNilSafe(t *testing.T) {
	t.Parallel()
	unavailable := New(Dependencies{
		Auth:     fakeVerifier{},
		Accounts: accounts.NewMemoryStore(),
		Trips:    trips.NewMemoryStore(),
		Watches:  watches.NewMemoryStore(),
		Flights:  aviation.New(""),
		Ready:    func(context.Context) error { return nil },
	})
	disabled := httptest.NewRecorder()
	unavailable.ServeHTTP(disabled, authenticatedRequest(http.MethodPost, "/v1/trips/import", `{"text":"TP1363"}`, "alice-token"))
	if disabled.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled import status = %d", disabled.Code)
	}
}

func TestTripAutoWatchAndConnectionRisk(t *testing.T) {
	t.Parallel()
	router := testRouter()

	create := httptest.NewRecorder()
	router.ServeHTTP(create, authenticatedRequest(
		http.MethodPost,
		"/v1/trips",
		`{"name":"Multi","segments":[
			{"flight_number":"TP1363","departure_iata":"LIS","arrival_iata":"LHR","departs_at":"2026-08-10T10:00:00Z","arrives_at":"2026-08-10T12:00:00Z"},
			{"flight_number":"BA492","departure_iata":"LHR","arrival_iata":"CDG","departs_at":"2026-08-10T12:40:00Z","arrives_at":"2026-08-10T14:00:00Z"}
		]}`,
		"alice-token",
	))
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", create.Code, create.Body.String())
	}
	var trip domain.Trip
	if err := json.Unmarshal(create.Body.Bytes(), &trip); err != nil {
		t.Fatalf("decode trip: %v", err)
	}
	if trip.AutoWatches == nil || len(trip.AutoWatches.Started) != 1 || trip.AutoWatches.Started[0] != "TP1363" {
		t.Fatalf("auto watches = %#v", trip.AutoWatches)
	}
	if len(trip.AutoWatches.Skipped) != 1 || trip.AutoWatches.Skipped[0].Reason != "watch_limit_reached" {
		t.Fatalf("skipped = %#v", trip.AutoWatches.Skipped)
	}
	if len(trip.Connections) != 1 || trip.Connections[0].Risk != domain.RiskMissLikely {
		t.Fatalf("connections = %#v", trip.Connections)
	}

	prefs := httptest.NewRecorder()
	router.ServeHTTP(prefs, authenticatedRequest(
		http.MethodPatch,
		"/v1/me/preferences",
		`{"email_alerts":false}`,
		"alice-token",
	))
	if prefs.Code != http.StatusOK {
		t.Fatalf("preferences status = %d body=%s", prefs.Code, prefs.Body.String())
	}
	if !strings.Contains(prefs.Body.String(), `"email_alerts":false`) {
		t.Fatalf("preferences body = %s", prefs.Body.String())
	}
}

func TestShareLinkAndDeviceRegistration(t *testing.T) {
	t.Parallel()
	router := testRouter()

	createWatch := httptest.NewRecorder()
	router.ServeHTTP(createWatch, authenticatedRequest(
		http.MethodPost, "/v1/watches", `{"flight_number":"TP1363"}`, "alice-token",
	))
	if createWatch.Code != http.StatusCreated {
		t.Fatalf("create watch = %d %s", createWatch.Code, createWatch.Body.String())
	}
	var watch domain.Watch
	if err := json.Unmarshal(createWatch.Body.Bytes(), &watch); err != nil {
		t.Fatalf("decode watch: %v", err)
	}

	share := httptest.NewRecorder()
	router.ServeHTTP(share, authenticatedRequest(
		http.MethodPost, "/v1/watches/"+watch.ID+"/share", `{"label":"Pickup"}`, "alice-token",
	))
	if share.Code != http.StatusCreated {
		t.Fatalf("create share = %d %s", share.Code, share.Body.String())
	}
	var link domain.ShareLink
	if err := json.Unmarshal(share.Body.Bytes(), &link); err != nil || link.Token == "" {
		t.Fatalf("share link = %#v err=%v", link, err)
	}

	public := httptest.NewRecorder()
	router.ServeHTTP(public, httptest.NewRequest(http.MethodGet, "/public/shares/"+link.Token, nil))
	if public.Code != http.StatusOK {
		t.Fatalf("public share = %d %s", public.Code, public.Body.String())
	}
	if !strings.Contains(public.Body.String(), "TP1363") {
		t.Fatalf("public share body = %s", public.Body.String())
	}

	device := httptest.NewRecorder()
	router.ServeHTTP(device, authenticatedRequest(
		http.MethodPost, "/v1/devices", `{"platform":"ios","token":"device-token-1"}`, "alice-token",
	))
	if device.Code != http.StatusCreated {
		t.Fatalf("register device = %d %s", device.Code, device.Body.String())
	}
}
