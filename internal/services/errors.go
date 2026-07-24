package services

import "errors"

var (
	ErrInvalidAirport          = errors.New("invalid airport IATA code")
	ErrInvalidDirection        = errors.New("direction must be arrivals, departures, or both")
	ErrAnalyticsFilterRequired = errors.New("airline or airport filter is required")
	ErrWhatIfUnavailable       = errors.New("what-if evaluation is unavailable")
	ErrInvalidWhatIfSegment    = errors.New("segment_index is out of range")
	ErrWhatIfDelayRequired     = errors.New("provide delay_departure_minutes and/or delay_arrival_minutes")
	ErrInvalidWhatIfDelay      = errors.New("delay minutes must be between 0 and 1440")
)
