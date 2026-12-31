package cmd

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/PagerDuty/go-pagerduty"
	"github.com/abicky/pd-shift/internal/pd"
	"github.com/abicky/pd-shift/testing/mock"
	"go.uber.org/mock/gomock"
)

func Test_runCount(t *testing.T) {
	const wantOutput = `# Summary

- John Smith: 6.75
- Takeshi Arabiki: 1.50
- Total: 8.25
- Expected total: 9

# Details

- Tue, 2025-07-01 17:00+0000 - Wed, 2025-07-02 05:00+0000
    - Weekly Rotation
        - John Smith: 1.00 (17:00 - 05:00)
- Wed, 2025-07-02 17:00+0000 - Thu, 2025-07-03 05:00+0000
    - Weekly Rotation
        - John Smith: 1.00 (17:00 - 05:00)
- Thu, 2025-07-03 17:00+0000 - Fri, 2025-07-04 05:00+0000
    - Weekly Rotation
        - John Smith: 1.00 (17:00 - 05:00)
- Fri, 2025-07-04 17:00+0000 - Sat, 2025-07-05 05:00+0000
    - Weekly Rotation
        - John Smith: 0.58 (17:00 - 09:00)
        - Takeshi Arabiki: 0.42 (09:00 - 05:00)
- Sat, 2025-07-05 05:00+0000 - Sat, 2025-07-05 17:00+0000
    - Weekly Rotation
        - Takeshi Arabiki: 0.08 (05:00 - 15:00)
        - John Smith: 0.92 (15:00 - 17:00)
- Sat, 2025-07-05 17:00+0000 - Sun, 2025-07-06 05:00+0000
    - Weekly Rotation
        - John Smith: 1.00 (17:00 - 05:00)
- Sun, 2025-07-06 05:00+0000 - Sun, 2025-07-06 17:00+0000
    - Weekly Rotation
        - John Smith: 1.00 (05:00 - 17:00)
- Sun, 2025-07-06 17:00+0000 - Mon, 2025-07-07 05:00+0000
    - Weekly Rotation
        - John Smith: 0.25 (17:00 - 05:00)
        - Takeshi Arabiki: 0.75 (05:00 - 05:00)
- Mon, 2025-07-07 17:00+0000 - Tue, 2025-07-08 05:00+0000
    - Weekly Rotation
        - Takeshi Arabiki: 0.25 (17:00 - 05:00)

# PagerDuty schedules

## Weekly Rotation

- 2025-07-01T05:00:00+09:00 - 2025-07-05T09:00:00+09:00: John Smith
- 2025-07-05T09:00:00+09:00 - 2025-07-05T15:00:00+09:00: Takeshi Arabiki
- 2025-07-05T15:00:00+09:00 - 2025-07-07T05:00:00+09:00: John Smith
- 2025-07-07T05:00:00+09:00 - 2025-07-08T05:00:00+09:00: Takeshi Arabiki
`

	const since, until = "2025-07-01", "2025-07-08"
	scheduleTZ := time.FixedZone("Asia/Tokyo", 9*60*60)
	const scheduleSince, scheduleUntil = "2025-07-01 14:00", "2025-07-08 14:00"
	handoffTimes := []string{"05:00", "17:00"}
	include := []string{"working-days:17:00-05:00", "non-working-days"}
	nonWorkingDays := []string{"JP holidays", "Sat", "Sun", "Dec 29", "Dec 30", "Dec 31", "Jan 1", "Jan 2", "Jan 3"}

	tests := []struct {
		name       string
		scheduleID string
		schedule   *pagerduty.Schedule
		v2Error    error
		scheduleV3 *pd.ScheduleV3
	}{
		{
			name:       "legacy schedule",
			scheduleID: "P4DRALL",
			schedule: &pagerduty.Schedule{
				Name: "Weekly Rotation",
				FinalSchedule: pagerduty.ScheduleLayer{
					RenderedScheduleEntries: []pagerduty.RenderedScheduleEntry{
						{
							Start: "2025-07-01T05:00:00+09:00",
							End:   "2025-07-05T09:00:00+09:00",
							User: pagerduty.APIObject{
								Summary: "John Smith",
							},
						},
						{
							Start: "2025-07-05T09:00:00+09:00",
							End:   "2025-07-05T15:00:00+09:00",
							User: pagerduty.APIObject{
								Summary: "Takeshi Arabiki",
							},
						},
						{
							Start: "2025-07-05T15:00:00+09:00",
							End:   "2025-07-07T05:00:00+09:00",
							User: pagerduty.APIObject{
								Summary: "John Smith",
							},
						},
						{
							Start: "2025-07-07T05:00:00+09:00",
							End:   "2025-07-08T05:00:00+09:00",
							User: pagerduty.APIObject{
								Summary: "Takeshi Arabiki",
							},
						},
					},
				},
			},
		},
		{
			name:       "shift-based schedule",
			scheduleID: "PSHIFT1",
			v2Error: pagerduty.APIError{
				StatusCode: http.StatusBadRequest,
				APIError: pagerduty.NullAPIErrorObject{
					Valid: true,
					ErrorObject: pagerduty.APIErrorObject{
						Code:    3005,
						Message: "This is a shift-based schedule. Use the v3 Schedules API to access it.",
					},
				},
			},
			scheduleV3: &pd.ScheduleV3{
				Name: "Weekly Rotation",
				FinalSchedule: &pd.FinalScheduleV3{
					ComputedShiftAssignments: []pd.ComputedShiftAssignment{
						{
							StartTime: "2025-07-05T00:00:00Z",
							EndTime:   "2025-07-05T06:00:00Z",
							Member:    pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: "PUSER02"},
						},
						{
							StartTime: "2025-06-30T20:00:00Z",
							EndTime:   "2025-07-05T00:00:00Z",
							Member:    pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: "PUSER01"},
						},
						{
							StartTime: "2025-07-05T06:00:00Z",
							EndTime:   "2025-07-06T20:00:00Z",
							Member:    pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: "PUSER01"},
						},
						{
							StartTime: "2025-07-06T20:00:00Z",
							EndTime:   "2025-07-07T20:00:00Z",
							Member:    pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: "PUSER02"},
						},
						{
							StartTime: "2025-07-07T20:00:00Z",
							EndTime:   "2025-07-08T05:00:00Z",
							Member:    pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeEmpty},
						},
					},
				},
				Users: []pagerduty.User{
					{APIObject: pagerduty.APIObject{ID: "PUSER01"}, Name: "John Smith"},
					{APIObject: pagerduty.APIObject{ID: "PUSER02"}, Name: "Takeshi Arabiki"},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			client := mock.NewMockClient(ctrl)
			client.EXPECT().GetScheduleWithContext(t.Context(), tt.scheduleID, pagerduty.GetScheduleOptions{
				TimeZone: scheduleTZ.String(),
				Since:    scheduleSince,
				Until:    scheduleUntil,
			}).Return(tt.schedule, tt.v2Error)
			if tt.scheduleV3 != nil {
				client.EXPECT().GetScheduleV3WithContext(t.Context(), tt.scheduleID, pd.GetScheduleV3Options{
					TimeZone: scheduleTZ.String(),
					Since:    "2025-07-01T14:00:00+09:00",
					Until:    "2025-07-08T14:00:00+09:00",
					Includes: []string{"final_schedule", "users"},
				}).Return(tt.scheduleV3, nil)
			}

			sg, err := pd.NewShiftGenerator(time.UTC, since, until, handoffTimes, include, nonWorkingDays)
			if err != nil {
				t.Fatal(err)
			}

			var b bytes.Buffer
			if err = runCount(t.Context(), &b, io.Discard, client, scheduleTZ, scheduleSince, scheduleUntil, []string{tt.scheduleID}, sg, countOutput{}); err != nil {
				t.Fatalf("runCount() = %v; want nil", err)
			}
			if b.String() != wantOutput {
				t.Errorf("b.String() = %v; want %v", b.String(), wantOutput)
			}
		})
	}
}

func Test_runCount_doesNotFallbackForUnrelatedBadRequest(t *testing.T) {
	ctrl := gomock.NewController(t)
	client := mock.NewMockClient(ctrl)
	client.EXPECT().GetScheduleWithContext(gomock.Any(), "PXXXXXX", gomock.Any()).Return(nil, pagerduty.APIError{
		StatusCode: http.StatusBadRequest,
		APIError: pagerduty.NullAPIErrorObject{
			Valid:       true,
			ErrorObject: pagerduty.APIErrorObject{Code: 2001, Message: "Invalid Input Provided"},
		},
	})

	sg, err := pd.NewShiftGenerator(time.UTC, "2025-07-01", "2025-07-08", []string{"05:00"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	var b bytes.Buffer
	err = runCount(t.Context(), &b, io.Discard, client, time.UTC, "2025-07-01 05:00", "2025-07-08 05:00", []string{"PXXXXXX"}, sg, countOutput{})
	if err == nil || !strings.Contains(err.Error(), "Invalid Input Provided") {
		t.Errorf("runCount() = %v, want an error containing %q", err, "Invalid Input Provided")
	}
}

func Test_runCount_shiftBasedScheduleWarningsAndErrors(t *testing.T) {
	opts := pd.GetScheduleV3Options{
		TimeZone: "UTC",
		Since:    "2025-07-01T05:00:00Z",
		Until:    "2025-07-08T05:00:00Z",
		Includes: []string{"final_schedule", "users"},
	}

	run := func(t *testing.T, out, errOut io.Writer, schedule *pd.ScheduleV3) error {
		t.Helper()

		const id = "PSHIFT1"
		const since, until = "2025-07-01", "2025-07-08"
		sg, err := pd.NewShiftGenerator(time.UTC, since, until, []string{"05:00"}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}

		ctrl := gomock.NewController(t)
		client := mock.NewMockClient(ctrl)
		client.EXPECT().GetScheduleWithContext(t.Context(), id, pagerduty.GetScheduleOptions{
			TimeZone: "UTC",
			Since:    since + " 05:00",
			Until:    until + " 05:00",
		}).Return(nil, pagerduty.APIError{
			StatusCode: http.StatusBadRequest,
			APIError: pagerduty.NullAPIErrorObject{
				Valid:       true,
				ErrorObject: pagerduty.APIErrorObject{Code: 3005},
			},
		})
		client.EXPECT().GetScheduleV3WithContext(t.Context(), id, opts).Return(schedule, nil)

		return runCount(t.Context(), out, errOut, client, time.UTC, since+" 05:00", until+" 05:00", []string{id}, sg, countOutput{})
	}

	t.Run("missing final_schedule", func(t *testing.T) {
		err := run(t, io.Discard, io.Discard, &pd.ScheduleV3{Name: "Weekly Rotation"})
		if err == nil || !strings.Contains(err.Error(), "no final_schedule") {
			t.Errorf("runCount() = %v; want an error containing %q", err, "no final_schedule")
		}
	})

	t.Run("user missing from users and overlapping entries", func(t *testing.T) {
		schedule := &pd.ScheduleV3{
			Name: "Weekly Rotation",
			FinalSchedule: &pd.FinalScheduleV3{
				ComputedShiftAssignments: []pd.ComputedShiftAssignment{
					{StartTime: "2025-07-01T05:00:00Z", EndTime: "2025-07-01T17:00:00Z", Member: pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: "PUSER01"}},
					{StartTime: "2025-07-01T06:00:00Z", EndTime: "2025-07-01T08:00:00Z", Member: pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: "PDELETED"}},
				},
			},
			Users: []pagerduty.User{
				{APIObject: pagerduty.APIObject{ID: "PUSER01"}, Name: "John Smith"},
			},
		}

		var out, errOut bytes.Buffer
		if err := run(t, &out, &errOut, schedule); err != nil {
			t.Fatalf("runCount() = %v; want nil", err)
		}
		wantSchedule := `## Weekly Rotation

- 2025-07-01T05:00:00Z - 2025-07-01T17:00:00Z: John Smith
- 2025-07-01T06:00:00Z - 2025-07-01T08:00:00Z: PDELETED
`
		if !strings.HasSuffix(out.String(), wantSchedule) {
			t.Errorf("stdout = %q; want suffix %q", out.String(), wantSchedule)
		}
		for _, warning := range []string{
			`PagerDuty user "PDELETED" is not found in the schedule's users`,
			`overlapping on-call entries (e.g. "PDELETED" at 2025-07-01T06:00:00Z)`,
		} {
			if !strings.Contains(errOut.String(), warning) {
				t.Errorf("stderr = %q; want it to contain %q", errOut.String(), warning)
			}
		}
		if strings.Contains(out.String(), "Warning:") {
			t.Errorf("stdout = %q; want no warnings", out.String())
		}
	})

	t.Run("warning before invalid timestamp", func(t *testing.T) {
		schedule := &pd.ScheduleV3{
			FinalSchedule: &pd.FinalScheduleV3{
				ComputedShiftAssignments: []pd.ComputedShiftAssignment{
					{StartTime: "invalid", Member: pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: "PDELETED"}},
				},
			},
		}

		var errOut bytes.Buffer
		if err := run(t, io.Discard, &errOut, schedule); err == nil || !strings.Contains(err.Error(), "cannot parse") {
			t.Errorf("runCount() = %v; want a timestamp parse error", err)
		}
		const warning = `PagerDuty user "PDELETED" is not found in the schedule's users`
		if !strings.Contains(errOut.String(), warning) {
			t.Errorf("stderr = %q; want it to contain %q", errOut.String(), warning)
		}
	})
}
