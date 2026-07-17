package domain

import "time"

// FlightLive is the most recent airborne position for an active flight.
type FlightLive struct {
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Altitude  float64   `json:"altitude,omitempty"`
	Speed     float64   `json:"speed,omitempty"`
	IsGround  bool      `json:"is_ground"`
	UpdatedAt time.Time `json:"updated_at,omitzero"`
}

// InboundAircraft is the metal currently assigned to operate a departure —
// typically still inbound to the origin airport ("where's my plane").
type InboundAircraft struct {
	Registration         string    `json:"registration,omitempty"`
	FlightNumber         string    `json:"flight_number,omitempty"`
	Status               string    `json:"status,omitempty"`
	OriginIATA           string    `json:"origin_iata,omitempty"`
	DestinationIATA      string    `json:"destination_iata,omitempty"`
	EstimatedArrival     time.Time `json:"estimated_arrival,omitzero"`
	ArrivalDelayMinutes  *int      `json:"arrival_delay_minutes,omitempty"`
	MinutesUntilArrival  *int      `json:"minutes_until_arrival,omitempty"`
	LateRisk             bool      `json:"late_risk"`
	Message              string    `json:"message,omitempty"`
}

// Flight is the rich provider-backed flight record used by track, watches,
// and trip enrichment.
type Flight struct {
	Number                string           `json:"number"`
	Status                string           `json:"status"`
	Airline               string           `json:"airline"`
	DepartureIATA         string           `json:"departure_iata"`
	ArrivalIATA           string           `json:"arrival_iata"`
	DepartureTerminal     string           `json:"departure_terminal,omitempty"`
	DepartureGate         string           `json:"departure_gate,omitempty"`
	DepartureDelayMinutes *int             `json:"departure_delay_minutes,omitempty"`
	ArrivalTerminal       string           `json:"arrival_terminal,omitempty"`
	ArrivalGate           string           `json:"arrival_gate,omitempty"`
	ArrivalBaggage        string           `json:"arrival_baggage,omitempty"`
	ArrivalDelayMinutes   *int             `json:"arrival_delay_minutes,omitempty"`
	ScheduledAt           time.Time        `json:"scheduled_at,omitzero"`
	EstimatedDeparture    time.Time        `json:"estimated_departure,omitzero"`
	EstimatedArrival      time.Time        `json:"estimated_arrival,omitzero"`
	ActualDeparture       time.Time        `json:"actual_departure,omitzero"`
	ActualArrival         time.Time        `json:"actual_arrival,omitzero"`
	AircraftRegistration  string           `json:"aircraft_registration,omitempty"`
	AircraftIATA          string           `json:"aircraft_iata,omitempty"`
	Live                  *FlightLive      `json:"live,omitempty"`
	Inbound               *InboundAircraft `json:"inbound,omitempty"`
	UpdatedAt             time.Time        `json:"updated_at"`
}

// ShareLink is a public, revocable pickup page for a watched flight.
type ShareLink struct {
	Token     string    `json:"token"`
	WatchID   string    `json:"watch_id"`
	URLPath   string    `json:"url_path"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

// PublicShare is the unauthenticated view of a shared flight.
type PublicShare struct {
	FlightNumber string    `json:"flight_number"`
	Flight       *Flight   `json:"flight,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
	Label        string    `json:"label,omitempty"`
}

// PushDevice is a mobile endpoint for APNs/FCM delivery.
type PushDevice struct {
	ID        string    `json:"id"`
	Platform  string    `json:"platform"`
	Token     string    `json:"token"`
	CreatedAt time.Time `json:"created_at"`
}

type RegisterDevice struct {
	Platform string `json:"platform"`
	Token    string `json:"token"`
}

const (
	RiskOK         = "ok"
	RiskTight      = "tight"
	RiskMissLikely = "miss_likely"
	RiskUnknown    = "unknown"
)

// ConnectionRisk describes the transfer between two consecutive segments.
type ConnectionRisk struct {
	FromFlight     string `json:"from_flight"`
	ToFlight       string `json:"to_flight"`
	FromIATA       string `json:"from_iata,omitempty"`
	ToIATA         string `json:"to_iata,omitempty"`
	LayoverMinutes int    `json:"layover_minutes,omitempty"`
	Risk           string `json:"risk"`
	Reason         string `json:"reason"`
}

// TripSegment is one leg of a trip: a flight plus the timeline details the
// traveler cares about. Only the flight number is mandatory. Live is filled
// on read when enrichment is available and is never persisted.
type TripSegment struct {
	FlightNumber     string    `json:"flight_number"`
	DepartureIATA    string    `json:"departure_iata,omitempty"`
	ArrivalIATA      string    `json:"arrival_iata,omitempty"`
	DepartsAt        time.Time `json:"departs_at,omitzero"`
	ArrivesAt        time.Time `json:"arrives_at,omitzero"`
	BookingReference string    `json:"booking_reference,omitempty"`
	Notes            string    `json:"notes,omitempty"`
	Live             *Flight   `json:"live,omitempty"`
	ConnectionRisk   string    `json:"connection_risk,omitempty"`
}

type Trip struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Segments    []TripSegment    `json:"segments"`
	StartsAt    time.Time        `json:"starts_at,omitzero"`
	CreatedAt   time.Time        `json:"created_at"`
	Connections []ConnectionRisk `json:"connections,omitempty"`
	AutoWatches *AutoWatchResult `json:"auto_watches,omitempty"`
}

// AutoWatchResult reports watches started when a trip was created or imported.
type AutoWatchResult struct {
	Started []string           `json:"started"`
	Skipped []AutoWatchSkipped `json:"skipped,omitempty"`
}

type AutoWatchSkipped struct {
	FlightNumber string `json:"flight_number"`
	Reason       string `json:"reason"`
}

type CreateTrip struct {
	Name     string        `json:"name"`
	Segments []TripSegment `json:"segments"`
	StartsAt time.Time     `json:"starts_at,omitzero"`
}

type AssistantRequest struct {
	Question string `json:"question"`
	TripID   string `json:"trip_id,omitempty"`
}

type ImportTripRequest struct {
	Text string `json:"text"`
}

type AssistantResponse struct {
	Answer  string `json:"answer"`
	Model   string `json:"model"`
	TripID  string `json:"trip_id,omitempty"`
	Grounded bool  `json:"grounded"`
}

// Plan identifies the commercial tier of an account.
type Plan string

const (
	PlanFree Plan = "free"
	PlanPro  Plan = "pro"
)

// FreeWatchLimit is concurrent active watches allowed on the free plan.
const FreeWatchLimit = 1

// Entitlements are the product gates for an account.
type Entitlements struct {
	Plan             Plan `json:"plan"`
	WatchLimit       int  `json:"watch_limit"` // -1 means unlimited
	ActiveWatches    int  `json:"active_watches"`
	CanCreateWatch   bool `json:"can_create_watch"`
	ProTrialEligible bool `json:"pro_trial_eligible"`
	EmailAlerts      bool `json:"email_alerts"`
}

// Watch is a continuously monitored flight for one account.
type Watch struct {
	ID            string     `json:"id"`
	FlightNumber  string     `json:"flight_number"`
	TripID        string     `json:"trip_id,omitempty"`
	Status        string     `json:"status"`
	Flight        *Flight    `json:"flight,omitempty"`
	LastEventType string     `json:"last_event_type,omitempty"`
	LastEventAt   time.Time  `json:"last_event_at,omitzero"`
	Share         *ShareLink `json:"share,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type CreateWatch struct {
	FlightNumber string `json:"flight_number"`
	TripID       string `json:"trip_id,omitempty"`
}

// Preferences updates notification settings for an account.
type Preferences struct {
	EmailAlerts *bool `json:"email_alerts,omitempty"`
}

// StreamEvent is pushed on the authenticated SSE channel.
type StreamEvent struct {
	Type      string    `json:"type"`
	AccountID string    `json:"-"`
	WatchID   string    `json:"watch_id,omitempty"`
	Flight    *Flight   `json:"flight,omitempty"`
	Message   string    `json:"message,omitempty"`
	At        time.Time `json:"at"`
}
