package pd_test

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PagerDuty/go-pagerduty"
	"github.com/abicky/pd-shift/internal/pd"
	"github.com/abicky/pd-shift/testing/mock"
	"go.uber.org/mock/gomock"
)

func TestGetRenderedSchedule_LayerBased(t *testing.T) {
	entries := []pagerduty.RenderedScheduleEntry{
		{
			Start: "2025-07-01T05:00:00Z",
			End:   "2025-07-02T05:00:00Z",
			User:  pagerduty.APIObject{ID: "PUSER01", Summary: "John Smith"},
		},
	}
	tests := []struct {
		name     string
		schedule *pagerduty.Schedule
		err      error
		want     pd.RenderedSchedule
	}{
		{
			name: "v2 success",
			schedule: &pagerduty.Schedule{
				Name:          "Weekly Rotation",
				FinalSchedule: pagerduty.ScheduleLayer{RenderedScheduleEntries: slices.Clone(entries)},
			},
			want: pd.RenderedSchedule{Name: "Weekly Rotation", Entries: entries, UserColors: map[string]string{}},
		},
		{
			name: "non-API error",
			err:  errors.New("request failed"),
		},
		{
			name: "other bad request",
			err: pagerduty.APIError{
				StatusCode: http.StatusBadRequest,
				APIError: pagerduty.NullAPIErrorObject{
					Valid:       true,
					ErrorObject: pagerduty.APIErrorObject{Code: 2001},
				},
			},
		},
		{
			name: "bad request without a valid error object",
			err: pagerduty.APIError{
				StatusCode: http.StatusBadRequest,
				APIError: pagerduty.NullAPIErrorObject{
					ErrorObject: pagerduty.APIErrorObject{Code: 3005},
				},
			},
		},
		{
			name: "shift-based error code with a different status",
			err: pagerduty.APIError{
				StatusCode: http.StatusUnauthorized,
				APIError: pagerduty.NullAPIErrorObject{
					Valid:       true,
					ErrorObject: pagerduty.APIErrorObject{Code: 3005},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			opts := pagerduty.GetScheduleOptions{
				TimeZone: "UTC",
				Since:    "2025-07-01 05:00",
				Until:    "2025-07-02 05:00",
			}
			client := mock.NewMockClient(gomock.NewController(t))
			client.EXPECT().GetScheduleWithContext(ctx, "PSCHED1", opts).Return(tt.schedule, tt.err)

			got, err := pd.GetRenderedSchedule(ctx, client, "PSCHED1", time.UTC, opts.Since, opts.Until)
			if !reflect.DeepEqual(err, tt.err) {
				t.Errorf("GetRenderedSchedule() error = %v; want %v", err, tt.err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetRenderedSchedule() = %+v; want %+v", got, tt.want)
			}
		})
	}
}

func TestGetRenderedSchedule_ShiftBased(t *testing.T) {
	const since, until = "2025-07-01 09:00", "2025-07-01 18:00"
	tz := time.FixedZone("Asia/Tokyo", 9*60*60)
	shiftBasedError := fmt.Errorf("get schedule: %w", pagerduty.APIError{
		StatusCode: http.StatusBadRequest,
		APIError: pagerduty.NullAPIErrorObject{
			Valid:       true,
			ErrorObject: pagerduty.APIErrorObject{Code: 3005},
		},
	})
	v3Err := errors.New("v3 request failed")
	missingMember := pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: "PDELETED"}
	missingUser := pagerduty.APIObject{ID: "PDELETED", Type: "user_reference", Summary: "PDELETED"}
	overlap := pagerduty.RenderedScheduleEntry{
		Start: "2025-07-01T11:00:00+09:00",
		End:   "2025-07-01T13:00:00+09:00",
		User:  missingUser,
	}

	tests := []struct {
		name        string
		since       string
		until       string
		schedule    *pd.ScheduleV3
		v3Err       error
		want        pd.RenderedSchedule
		wantErrText string
	}{
		{
			name:  "normalize assignments and return diagnostics",
			since: since,
			until: until,
			schedule: &pd.ScheduleV3{
				Name: "Shift Rotation",
				Users: []pagerduty.User{
					{APIObject: pagerduty.APIObject{ID: "PUSER01"}, Name: "John Smith"},
				},
				FinalSchedule: &pd.FinalScheduleV3{
					ComputedShiftAssignments: []pd.ComputedShiftAssignment{
						{
							StartTime: "2025-07-01T04:00:00Z",
							EndTime:   "2025-07-01T05:00:00Z",
							Member:    missingMember,
						},
						{
							StartTime: "2025-07-01T00:00:00.750Z",
							EndTime:   "2025-07-01T04:00:00.125Z",
							Member:    pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: "PUSER01"},
						},
						{
							StartTime: "2025-07-01T02:00:00Z",
							EndTime:   "2025-07-01T04:00:00Z",
							Member:    missingMember,
						},
						{Member: pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeEmpty}},
					},
				},
			},
			want: pd.RenderedSchedule{
				Name: "Shift Rotation",
				Entries: []pagerduty.RenderedScheduleEntry{
					{
						Start: "2025-07-01T09:00:00+09:00",
						End:   "2025-07-01T13:00:00+09:00",
						User:  pagerduty.APIObject{ID: "PUSER01", Type: "user_reference", Summary: "John Smith"},
					},
					overlap,
					{Start: "2025-07-01T13:00:00+09:00", End: "2025-07-01T14:00:00+09:00", User: missingUser},
				},
				UserColors:     map[string]string{},
				MissingUserIDs: []string{"PDELETED"},
				FirstOverlap:   &overlap,
			},
		},
		{
			name:  "v3 request error",
			since: since,
			until: until,
			v3Err: v3Err,
		},
		{
			name:        "missing final schedule",
			since:       since,
			until:       until,
			schedule:    &pd.ScheduleV3{Name: "Shift Rotation"},
			wantErrText: "the response for the schedule PSHIFT1 contains no final_schedule",
		},
		{
			name:        "invalid since",
			since:       "invalid since",
			until:       until,
			wantErrText: `cannot parse "invalid since"`,
		},
		{
			name:        "invalid until",
			since:       since,
			until:       "invalid until",
			wantErrText: `cannot parse "invalid until"`,
		},
		{
			name:  "retain diagnostics on assignment parse error",
			since: since,
			until: until,
			schedule: &pd.ScheduleV3{
				Name: "Shift Rotation",
				FinalSchedule: &pd.FinalScheduleV3{
					ComputedShiftAssignments: []pd.ComputedShiftAssignment{
						{StartTime: "2025-07-01T02:00:00Z", EndTime: "invalid end", Member: missingMember},
					},
				},
			},
			want: pd.RenderedSchedule{
				Name:           "Shift Rotation",
				UserColors:     map[string]string{},
				MissingUserIDs: []string{"PDELETED"},
			},
			wantErrText: `cannot parse "invalid end"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			client := mock.NewMockClient(gomock.NewController(t))
			v2 := client.EXPECT().GetScheduleWithContext(ctx, "PSHIFT1", pagerduty.GetScheduleOptions{
				TimeZone: "Asia/Tokyo",
				Since:    tt.since,
				Until:    tt.until,
			}).Return(nil, shiftBasedError)
			if tt.schedule != nil || tt.v3Err != nil {
				client.EXPECT().GetScheduleV3WithContext(ctx, "PSHIFT1", pd.GetScheduleV3Options{
					TimeZone: "Asia/Tokyo",
					Since:    "2025-07-01T09:00:00+09:00",
					Until:    "2025-07-01T18:00:00+09:00",
					Includes: []string{"final_schedule", "users"},
				}).After(v2).Return(tt.schedule, tt.v3Err)
			}

			got, err := pd.GetRenderedSchedule(ctx, client, "PSHIFT1", tz, tt.since, tt.until)
			if tt.wantErrText != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrText) {
					t.Errorf("GetRenderedSchedule() error = %v; want an error containing %q", err, tt.wantErrText)
				}
			} else if !errors.Is(err, tt.v3Err) {
				t.Errorf("GetRenderedSchedule() error = %v; want %v", err, tt.v3Err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetRenderedSchedule() = %+v; want %+v", got, tt.want)
			}
		})
	}
}
