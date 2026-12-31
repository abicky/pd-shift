package pd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/PagerDuty/go-pagerduty"
)

const sinceUntilLayout = "2006-01-02 15:04"

// errCodeShiftBasedSchedule is the error code the v2 Schedules API returns
// when the schedule is a shift-based schedule, which requires the v3 Schedules API.
const errCodeShiftBasedSchedule = 3005

// RenderedSchedule holds schedule entries, known user colors, and coverage diagnostics.
type RenderedSchedule struct {
	Name           string
	Entries        []pagerduty.RenderedScheduleEntry
	UserColors     map[string]string // Colors included in the schedule response, keyed by user ID.
	MissingUserIDs []string
	FirstOverlap   *pagerduty.RenderedScheduleEntry
}

// GetRenderedSchedule fetches the final entries of a layer-based or shift-based
// schedule. Warning details collected before an error are still returned.
func GetRenderedSchedule(ctx context.Context, client Client, id string, tz *time.Location, since, until string) (RenderedSchedule, error) {
	schedule, err := client.GetScheduleWithContext(ctx, id, pagerduty.GetScheduleOptions{
		TimeZone: tz.String(),
		Since:    since,
		Until:    until,
	})
	if err == nil {
		return RenderedSchedule{
			Name:       schedule.Name,
			Entries:    schedule.FinalSchedule.RenderedScheduleEntries,
			UserColors: make(map[string]string),
		}, nil
	}

	var pdErr pagerduty.APIError
	if !errors.As(err, &pdErr) || pdErr.StatusCode != http.StatusBadRequest ||
		!pdErr.APIError.Valid || pdErr.APIError.ErrorObject.Code != errCodeShiftBasedSchedule {
		return RenderedSchedule{}, err
	}

	return getRenderedShiftBasedSchedule(ctx, client, id, tz, since, until)
}

func getRenderedShiftBasedSchedule(ctx context.Context, client Client, id string, tz *time.Location, since, until string) (RenderedSchedule, error) {
	// The v3 Schedules API requires ISO 8601 date-time strings
	sinceTime, err := time.ParseInLocation(sinceUntilLayout, since, tz)
	if err != nil {
		return RenderedSchedule{}, err
	}
	untilTime, err := time.ParseInLocation(sinceUntilLayout, until, tz)
	if err != nil {
		return RenderedSchedule{}, err
	}

	schedule, err := client.GetScheduleV3WithContext(ctx, id, GetScheduleV3Options{
		TimeZone: tz.String(),
		Since:    sinceTime.Format(time.RFC3339),
		Until:    untilTime.Format(time.RFC3339),
		Includes: []string{"final_schedule", "users"},
	})
	if err != nil {
		return RenderedSchedule{}, err
	}

	if schedule.FinalSchedule == nil {
		return RenderedSchedule{}, fmt.Errorf("the response for the schedule %s contains no final_schedule", id)
	}

	return renderShiftBasedSchedule(schedule, tz)
}

func renderShiftBasedSchedule(schedule *ScheduleV3, tz *time.Location) (RenderedSchedule, error) {
	type resolvedAssignment struct {
		start time.Time
		end   time.Time
		user  pagerduty.APIObject
	}

	result := RenderedSchedule{Name: schedule.Name, UserColors: make(map[string]string)}
	userNames := make(map[string]string, len(schedule.Users))
	for _, u := range schedule.Users {
		userNames[u.ID] = u.Name
		if u.ID != "" && u.Color != "" {
			result.UserColors[u.ID] = u.Color
		}
	}

	missingUserIDs := make(map[string]bool)
	assignments := make([]resolvedAssignment, 0, len(schedule.FinalSchedule.ComputedShiftAssignments))
	for _, a := range schedule.FinalSchedule.ComputedShiftAssignments {
		if a.Member.Type != MemberTypeUser {
			continue
		}

		userID := a.Member.UserID
		name, ok := userNames[userID]
		if !ok {
			name = userID
			if !missingUserIDs[userID] {
				result.MissingUserIDs = append(result.MissingUserIDs, userID)
				missingUserIDs[userID] = true
			}
		}

		start, err := time.Parse(time.RFC3339, a.StartTime)
		if err != nil {
			return result, err
		}
		end, err := time.Parse(time.RFC3339, a.EndTime)
		if err != nil {
			return result, err
		}

		assignments = append(assignments, resolvedAssignment{
			start: start.Truncate(time.Second),
			end:   end.Truncate(time.Second),
			user: pagerduty.APIObject{
				ID:      a.Member.UserID,
				Type:    "user_reference",
				Summary: name,
			},
		})
	}
	slices.SortStableFunc(assignments, func(a, b resolvedAssignment) int {
		return a.start.Compare(b.start)
	})

	result.Entries = make([]pagerduty.RenderedScheduleEntry, 0, len(assignments))
	var maxEnd time.Time
	for i, a := range assignments {
		entry := pagerduty.RenderedScheduleEntry{
			Start: a.start.In(tz).Format(time.RFC3339),
			End:   a.end.In(tz).Format(time.RFC3339),
			User:  a.user,
		}
		result.Entries = append(result.Entries, entry)

		if result.FirstOverlap == nil && i > 0 && a.start.Before(maxEnd) {
			result.FirstOverlap = &entry
		}
		if a.end.After(maxEnd) {
			maxEnd = a.end
		}
	}

	return result, nil
}
