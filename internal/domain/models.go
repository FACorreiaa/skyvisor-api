package domain

import "time"

type Flight struct {
	Number        string    `json:"number"`
	Status        string    `json:"status"`
	Airline       string    `json:"airline"`
	DepartureIATA string    `json:"departure_iata"`
	ArrivalIATA   string    `json:"arrival_iata"`
	ScheduledAt   time.Time `json:"scheduled_at,omitzero"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// TripSegment is one leg of a trip: a flight plus the timeline details the
// traveler cares about. Only the flight number is mandatory.
type TripSegment struct {
	FlightNumber     string    `json:"flight_number"`
	DepartureIATA    string    `json:"departure_iata,omitempty"`
	ArrivalIATA      string    `json:"arrival_iata,omitempty"`
	DepartsAt        time.Time `json:"departs_at,omitzero"`
	ArrivesAt        time.Time `json:"arrives_at,omitzero"`
	BookingReference string    `json:"booking_reference,omitempty"`
	Notes            string    `json:"notes,omitempty"`
}

type Trip struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Segments  []TripSegment `json:"segments"`
	StartsAt  time.Time     `json:"starts_at,omitzero"`
	CreatedAt time.Time     `json:"created_at"`
}

type CreateTrip struct {
	Name     string        `json:"name"`
	Segments []TripSegment `json:"segments"`
	StartsAt time.Time     `json:"starts_at,omitzero"`
}

type AssistantRequest struct {
	Question string `json:"question"`
}

type ImportTripRequest struct {
	Text string `json:"text"`
}

type AssistantResponse struct {
	Answer string `json:"answer"`
	Model  string `json:"model"`
}
