package pd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/PagerDuty/go-pagerduty"
)

const defaultAPIEndpoint = "https://api.pagerduty.com"

type Client interface {
	GetScheduleWithContext(ctx context.Context, id string, o pagerduty.GetScheduleOptions) (*pagerduty.Schedule, error)
	GetScheduleV3WithContext(ctx context.Context, id string, o GetScheduleV3Options) (*ScheduleV3, error)
	GetUserWithContext(ctx context.Context, id string, o pagerduty.GetUserOptions) (*pagerduty.User, error)
}

// GetScheduleV3Options is the set of query parameters of the v3 Schedules API.
// cf. https://docs.pagerduty.com/developer/api/reference/rest/schedules_v3/get-schedule-v3
type GetScheduleV3Options struct {
	TimeZone string
	Since    string
	Until    string
	Overflow bool
	Includes []string
}

// ScheduleV3 is a shift-based schedule returned by the v3 Schedules API.
type ScheduleV3 struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	TimeZone string `json:"time_zone"`
	// FinalSchedule is nil unless include[]=final_schedule is specified
	FinalSchedule *FinalScheduleV3 `json:"final_schedule"`
	// Users is nil unless include[]=users is specified
	Users []pagerduty.User `json:"users"`
}

type FinalScheduleV3 struct {
	ComputedShiftAssignments []ComputedShiftAssignment `json:"computed_shift_assignments"`
}

type ComputedShiftAssignment struct {
	StartTime string                        `json:"start_time"`
	EndTime   string                        `json:"end_time"`
	Member    ComputedShiftAssignmentMember `json:"member"`
}

const (
	MemberTypeUser  = "user_member"
	MemberTypeEmpty = "empty_member"
)

type ComputedShiftAssignmentMember struct {
	Type   string `json:"type"`
	UserID string `json:"user_id"`
}

type client struct {
	*pagerduty.Client
	apiEndpoint string
}

// NewClient returns a Client that supports both layer-based schedules (v2 API)
// and shift-based schedules (v3 API).
func NewClient(authToken string) Client {
	return newClient(authToken, defaultAPIEndpoint)
}

func newClient(authToken, apiEndpoint string) *client {
	return &client{
		Client:      pagerduty.NewClient(authToken, pagerduty.WithAPIEndpoint(apiEndpoint)),
		apiEndpoint: apiEndpoint,
	}
}

// GetScheduleV3WithContext fetches a shift-based schedule.
func (c *client) GetScheduleV3WithContext(ctx context.Context, id string, o GetScheduleV3Options) (*ScheduleV3, error) {
	q := url.Values{}
	// The v3 API accepts Etc/UTC for the UTC time zone.
	if o.TimeZone == "UTC" {
		o.TimeZone = "Etc/UTC"
	}
	if o.TimeZone != "" {
		q.Set("time_zone", o.TimeZone)
	}
	if o.Since != "" {
		q.Set("since", o.Since)
	}
	if o.Until != "" {
		q.Set("until", o.Until)
	}
	if o.Overflow {
		q.Set("overflow", "true")
	}
	for _, include := range o.Includes {
		q.Add("include[]", include)
	}

	u := c.apiEndpoint + "/v3/schedules/" + url.PathEscape(id)
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.Do(req, true)
	if err != nil {
		return nil, fmt.Errorf("error calling the API endpoint: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var apiErr pagerduty.APIError
		// Preserve the HTTP status even when the error body cannot be decoded.
		_ = json.Unmarshal(body, &apiErr)
		apiErr.StatusCode = resp.StatusCode
		return nil, apiErr
	}

	var payload struct {
		Schedule ScheduleV3 `json:"schedule"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("failed to decode JSON response: %w", err)
	}
	return &payload.Schedule, nil
}
