package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/FACorreiaa/skyvisor-api/internal/accounts"
	"github.com/FACorreiaa/skyvisor-api/internal/assistant"
	"github.com/FACorreiaa/skyvisor-api/internal/auth"
	"github.com/FACorreiaa/skyvisor-api/internal/aviation"
	"github.com/FACorreiaa/skyvisor-api/internal/domain"
	"github.com/FACorreiaa/skyvisor-api/internal/trips"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

type Dependencies struct {
	Auth      auth.Verifier
	Accounts  accounts.Store
	Trips     trips.Store
	Flights   aviation.Source
	Assistant assistant.Service
	Importer  assistant.Importer
	Ready     func(context.Context) error
}

func New(deps Dependencies) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer)
	r.Use(securityHeaders)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if deps.Ready != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := deps.Ready(ctx); err != nil {
				slog.WarnContext(r.Context(), "readiness check failed", "error", err)
				writeError(w, http.StatusServiceUnavailable, "not_ready", "Service dependencies are unavailable")
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	r.Route("/v1", func(api chi.Router) {
		api.Use(bearerAuth(deps.Auth))
		api.Use(resolveAccount(deps.Accounts))
		api.Get("/me", currentPrincipal())
		api.Get("/flights/{number}", flightHandler(deps.Flights))
		api.Get("/trips", listTrips(deps.Trips))
		api.Post("/trips", createTrip(deps.Trips))
		api.Post("/trips/import", importTrip(deps.Importer, deps.Trips))
		api.Delete("/trips/{id}", deleteTrip(deps.Trips))
		api.Post("/assistant", assistantHandler(deps.Assistant))
		api.Get("/events", eventStream())
	})
	return r
}

func flightHandler(source aviation.Source) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		flight, err := source.Flight(r.Context(), chi.URLParam(r, "number"))
		if errors.Is(err, aviation.ErrNotFound) {
			writeError(w, http.StatusNotFound, "flight_not_found", "Flight not found")
			return
		}
		if errors.Is(err, aviation.ErrUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "provider_unavailable", "Flight provider is not configured")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "flight lookup", "error", err)
			writeError(w, http.StatusBadGateway, "provider_error", "Flight data is temporarily unavailable")
			return
		}
		writeJSON(w, http.StatusOK, flight)
	}
}

func listTrips(store trips.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		account, ok := accounts.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
			return
		}
		items, err := store.List(r.Context(), account.ID)
		if err != nil {
			slog.ErrorContext(r.Context(), "list trips", "error", err)
			writeError(w, 500, "internal_error", "Unable to list trips")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": items})
	}
}

func createTrip(store trips.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		account, ok := accounts.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
			return
		}
		var input domain.CreateTrip
		if err := decodeJSON(w, r, &input); err != nil {
			return
		}
		if err := normalizeTrip(&input); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_trip", err.Error())
			return
		}
		created, err := store.Create(r.Context(), account.ID, input)
		if err != nil {
			slog.ErrorContext(r.Context(), "create trip", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Unable to create trip")
			return
		}
		writeJSON(w, http.StatusCreated, created)
	}
}

func importTrip(importer assistant.Importer, store trips.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if importer == nil {
			writeError(w, http.StatusServiceUnavailable, "import_unavailable", "Itinerary import is not configured")
			return
		}
		account, ok := accounts.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
			return
		}
		var request domain.ImportTripRequest
		if err := decodeJSON(w, r, &request); err != nil {
			return
		}
		request.Text = strings.TrimSpace(request.Text)
		if request.Text == "" || len(request.Text) > 20000 {
			writeError(w, http.StatusUnprocessableEntity, "invalid_text", "Provide the booking text, at most 20000 characters")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		itinerary, err := importer.ExtractItinerary(ctx, request.Text)
		if errors.Is(err, assistant.ErrNoItinerary) {
			writeError(w, http.StatusUnprocessableEntity, "no_itinerary", "No flights were found in the provided text")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "extract itinerary", "error", err)
			writeError(w, http.StatusBadGateway, "import_error", "Itinerary import is temporarily unavailable")
			return
		}

		input := itinerary.ToCreateTrip()
		if err := normalizeTrip(&input); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_itinerary", "The extracted itinerary is invalid: "+err.Error())
			return
		}
		created, err := store.Create(r.Context(), account.ID, input)
		if err != nil {
			slog.ErrorContext(r.Context(), "create imported trip", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Unable to save the imported trip")
			return
		}
		writeJSON(w, http.StatusCreated, created)
	}
}

func deleteTrip(store trips.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		account, ok := accounts.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
			return
		}
		id := chi.URLParam(r, "id")
		if _, err := uuid.Parse(id); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_trip_id", "Trip ID must be a UUID")
			return
		}
		err := store.Delete(r.Context(), account.ID, id)
		if errors.Is(err, trips.ErrNotFound) {
			writeError(w, http.StatusNotFound, "trip_not_found", "Trip not found")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "delete trip", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Unable to delete trip")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func assistantHandler(service assistant.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if service == nil {
			writeError(w, 503, "assistant_unavailable", "Assistant is not configured")
			return
		}
		var input domain.AssistantRequest
		if err := decodeJSON(w, r, &input); err != nil {
			return
		}
		input.Question = strings.TrimSpace(input.Question)
		if input.Question == "" || len(input.Question) > 2000 {
			writeError(w, 422, "invalid_question", "Question must contain 1 to 2000 characters")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		answer, err := service.Ask(ctx, input.Question)
		if err != nil {
			slog.ErrorContext(r.Context(), "assistant request", "error", err)
			writeError(w, 502, "assistant_error", "Assistant is temporarily unavailable")
			return
		}
		writeJSON(w, 200, domain.AssistantResponse{Answer: answer, Model: service.Model()})
	}
}

func eventStream() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			writeError(w, 500, "stream_unsupported", "Streaming is unavailable")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		_, _ = w.Write([]byte("event: ready\ndata: {\"status\":\"connected\"}\n\n"))
		flusher.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case now := <-ticker.C:
				_, _ = w.Write([]byte("event: heartbeat\ndata: {\"at\":\"" + now.UTC().Format(time.RFC3339) + "\"}\n\n"))
				flusher.Flush()
			}
		}
	}
}

func currentPrincipal() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := auth.PrincipalFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
			return
		}
		account, ok := accounts.FromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"account":  account,
			"identity": principal,
		})
	}
}

func resolveAccount(store accounts.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := auth.PrincipalFromContext(r.Context())
			if !ok || store == nil {
				writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
				return
			}
			account, err := store.Resolve(r.Context(), accounts.Identity{
				Issuer:  principal.Issuer,
				Subject: principal.Subject,
			})
			if errors.Is(err, accounts.ErrInvalidIdentity) {
				writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
				return
			}
			if err != nil {
				slog.ErrorContext(r.Context(), "resolve account", "error", err)
				writeError(w, http.StatusInternalServerError, "internal_error", "Unable to resolve the account")
				return
			}
			next.ServeHTTP(w, r.WithContext(accounts.WithAccount(r.Context(), account)))
		})
	}
}

func bearerAuth(verifier auth.Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawToken, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok || verifier == nil {
				writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
				return
			}
			principal, err := verifier.Verify(r.Context(), rawToken)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "unauthorized", "A valid identity token is required")
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), principal)))
		})
	}
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

var flightNumberPattern = regexp.MustCompile(`^[A-Z0-9]{2,3}[0-9]{1,4}[A-Z]?$`)
var iataAirportPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func normalizeTrip(input *domain.CreateTrip) error {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 120 {
		return errors.New("name must contain 1 to 120 characters")
	}
	if len(input.Segments) > 20 {
		return errors.New("a trip may contain at most 20 segments")
	}
	for index := range input.Segments {
		segment := &input.Segments[index]
		segment.FlightNumber = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(segment.FlightNumber), " ", ""))
		if !flightNumberPattern.MatchString(segment.FlightNumber) {
			return errors.New("every segment must use an IATA flight number such as TP1363")
		}
		segment.DepartureIATA = strings.ToUpper(strings.TrimSpace(segment.DepartureIATA))
		if segment.DepartureIATA != "" && !iataAirportPattern.MatchString(segment.DepartureIATA) {
			return errors.New("departure airports must use a three-letter IATA code such as LIS")
		}
		segment.ArrivalIATA = strings.ToUpper(strings.TrimSpace(segment.ArrivalIATA))
		if segment.ArrivalIATA != "" && !iataAirportPattern.MatchString(segment.ArrivalIATA) {
			return errors.New("arrival airports must use a three-letter IATA code such as LHR")
		}
		if !segment.DepartsAt.IsZero() && !segment.ArrivesAt.IsZero() && !segment.ArrivesAt.After(segment.DepartsAt) {
			return errors.New("a segment must arrive after it departs")
		}
		segment.BookingReference = strings.ToUpper(strings.TrimSpace(segment.BookingReference))
		if len(segment.BookingReference) > 32 {
			return errors.New("booking references may contain at most 32 characters")
		}
		segment.Notes = strings.TrimSpace(segment.Notes)
		if len(segment.Notes) > 500 {
			return errors.New("segment notes may contain at most 500 characters")
		}
	}
	return nil
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, 400, "invalid_json", "Request body must be valid JSON")
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must contain one JSON object")
		return errors.New("request body contains multiple JSON values")
	}
	return nil
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
