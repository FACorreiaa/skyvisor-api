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

type Trip struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Flights   []string  `json:"flights"`
	StartsAt  time.Time `json:"starts_at,omitzero"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateTrip struct {
	Name     string    `json:"name"`
	Flights  []string  `json:"flights"`
	StartsAt time.Time `json:"starts_at,omitzero"`
}

type AssistantRequest struct {
	Question string `json:"question"`
}

type AssistantResponse struct {
	Answer string `json:"answer"`
	Model  string `json:"model"`
}
