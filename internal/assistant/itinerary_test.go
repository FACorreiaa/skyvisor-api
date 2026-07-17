package assistant

import (
	"errors"
	"testing"
	"time"
)

func TestParseItinerary(t *testing.T) {
	t.Parallel()

	fenced := "```json\n{\"name\":\"Lisbon to London\",\"starts_at\":\"2026-08-10T15:00:00Z\",\"segments\":[{\"flight_number\":\"TP1363\",\"departure_iata\":\"LIS\",\"arrival_iata\":\"LHR\",\"departs_at\":\"2026-08-10T15:00:00+01:00\",\"arrives_at\":\"2026-08-10T17:45:00+01:00\",\"booking_reference\":\"ABC123\",\"notes\":\"\"}]}\n```"
	itinerary, err := ParseItinerary(fenced)
	if err != nil {
		t.Fatalf("ParseItinerary(fenced) error = %v", err)
	}
	if itinerary.Name != "Lisbon to London" || len(itinerary.Segments) != 1 || itinerary.Segments[0].FlightNumber != "TP1363" {
		t.Fatalf("ParseItinerary(fenced) = %#v", itinerary)
	}

	if _, err := ParseItinerary(`{"name":"","starts_at":"","segments":[]}`); !errors.Is(err, ErrNoItinerary) {
		t.Fatalf("ParseItinerary(empty segments) error = %v, want ErrNoItinerary", err)
	}
	if _, err := ParseItinerary("this is not JSON at all"); err == nil {
		t.Fatal("ParseItinerary(garbage) expected an error")
	}
}

func TestToCreateTrip(t *testing.T) {
	t.Parallel()
	itinerary := Itinerary{
		Segments: []ItinerarySegment{{
			FlightNumber:  "TP1363",
			DepartureIATA: "LIS",
			ArrivalIATA:   "LHR",
			DepartsAt:     "2026-08-10T15:00:00+01:00",
			ArrivesAt:     "not a timestamp",
		}},
	}
	input := itinerary.ToCreateTrip()
	if input.Name != "LIS to LHR" {
		t.Fatalf("fallback name = %q", input.Name)
	}
	wantDeparts := time.Date(2026, time.August, 10, 14, 0, 0, 0, time.UTC)
	if !input.Segments[0].DepartsAt.Equal(wantDeparts) {
		t.Fatalf("departs_at = %v, want %v", input.Segments[0].DepartsAt, wantDeparts)
	}
	if !input.Segments[0].ArrivesAt.IsZero() {
		t.Fatalf("unparsable arrives_at should be zero, got %v", input.Segments[0].ArrivesAt)
	}
	if !input.StartsAt.Equal(wantDeparts) {
		t.Fatalf("starts_at should fall back to first departure, got %v", input.StartsAt)
	}
}
