package aviation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/FACorreiaa/skyvisor-api/internal/domain"
)

var ErrUnavailable = errors.New("aviation provider is not configured")
var ErrNotFound = errors.New("flight not found")

type Source interface {
	Flight(context.Context, string) (domain.Flight, error)
}

type Client struct {
	apiKey string
	http   *http.Client
}

func New(apiKey string) *Client {
	return &Client{apiKey: apiKey, http: &http.Client{Timeout: 12 * time.Second}}
}

func (c *Client) Flight(ctx context.Context, number string) (domain.Flight, error) {
	if c.apiKey == "" {
		return domain.Flight{}, ErrUnavailable
	}
	endpoint, _ := url.Parse("https://api.aviationstack.com/v1/flights")
	query := endpoint.Query()
	query.Set("access_key", c.apiKey)
	query.Set("flight_iata", strings.ToUpper(number))
	query.Set("limit", "1")
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return domain.Flight{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return domain.Flight{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return domain.Flight{}, fmt.Errorf("aviation provider status %d", resp.StatusCode)
	}

	var payload struct {
		Data []struct {
			Status  string `json:"flight_status"`
			Airline struct {
				Name string `json:"name"`
			} `json:"airline"`
			Flight struct {
				IATA string `json:"iata"`
			} `json:"flight"`
			Departure struct {
				IATA      string    `json:"iata"`
				Scheduled time.Time `json:"scheduled"`
			} `json:"departure"`
			Arrival struct {
				IATA string `json:"iata"`
			} `json:"arrival"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return domain.Flight{}, err
	}
	if len(payload.Data) == 0 {
		return domain.Flight{}, ErrNotFound
	}
	record := payload.Data[0]
	return domain.Flight{Number: record.Flight.IATA, Status: record.Status, Airline: record.Airline.Name, DepartureIATA: record.Departure.IATA, ArrivalIATA: record.Arrival.IATA, ScheduledAt: record.Departure.Scheduled, UpdatedAt: time.Now().UTC()}, nil
}
