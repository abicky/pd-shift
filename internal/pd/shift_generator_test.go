package pd_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/abicky/pd-shift/internal/pd"
)

func TestShiftGenerator_Shifts(t *testing.T) {
	jst, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name           string
		since          string
		until          string
		handoffTimes   []string
		include        []string
		nonWorkingDays []string

		want []pd.Shift
	}{
		{
			name:           "No include",
			since:          "2025-04-27",
			until:          "2025-04-30",
			handoffTimes:   []string{"10:00", "22:00"},
			include:        []string{},
			nonWorkingDays: []string{},
			want: []pd.Shift{
				*pd.NewShift(
					time.Date(2025, time.April, 27, 10, 0, 0, 0, jst),
					time.Date(2025, time.April, 27, 22, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 27, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 28, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 28, 10, 0, 0, 0, jst),
					time.Date(2025, time.April, 28, 22, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 28, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 29, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 29, 10, 0, 0, 0, jst),
					time.Date(2025, time.April, 29, 22, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 29, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 30, 10, 0, 0, 0, jst),
				),
			},
		},
		{
			name:           "With working-days condition",
			since:          "2025-04-27",
			until:          "2025-04-30",
			handoffTimes:   []string{"10:00", "22:00"},
			include:        []string{"non-working-days", "working-days:22:00-10:00"},
			nonWorkingDays: []string{},
			want: []pd.Shift{
				*pd.NewShift(
					time.Date(2025, time.April, 27, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 28, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 28, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 29, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 29, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 30, 10, 0, 0, 0, jst),
				),
			},
		},
		{
			name:           "With common non-working-days",
			since:          "2025-04-27",
			until:          "2025-04-30",
			handoffTimes:   []string{"10:00", "22:00"},
			include:        []string{"non-working-days", "working-days:22:00-10:00"},
			nonWorkingDays: []string{"Sat", "Sunday"},
			want: []pd.Shift{
				*pd.NewShift(
					time.Date(2025, time.April, 27, 10, 0, 0, 0, jst),
					time.Date(2025, time.April, 27, 22, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 27, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 28, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 28, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 29, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 29, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 30, 10, 0, 0, 0, jst),
				),
			},
		},
		{
			name:           "With JP holidays",
			since:          "2025-04-27",
			until:          "2025-04-30",
			handoffTimes:   []string{"10:00", "22:00"},
			include:        []string{"non-working-days", "working-days:22:00-10:00"},
			nonWorkingDays: []string{"Sat", "Sunday", "JP holidays"},
			want: []pd.Shift{
				*pd.NewShift(
					time.Date(2025, time.April, 27, 10, 0, 0, 0, jst),
					time.Date(2025, time.April, 27, 22, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 27, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 28, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 28, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 29, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 29, 10, 0, 0, 0, jst),
					time.Date(2025, time.April, 29, 22, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 29, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 30, 10, 0, 0, 0, jst),
				),
			},
		},
		{
			name:           "With JP holidays and custom holidays",
			since:          "2025-04-27",
			until:          "2025-04-30",
			handoffTimes:   []string{"10:00", "22:00"},
			include:        []string{"non-working-days", "working-days:22:00-10:00"},
			nonWorkingDays: []string{"Sat", "Sunday", "JP holidays", "April 28"},
			want: []pd.Shift{
				*pd.NewShift(
					time.Date(2025, time.April, 27, 10, 0, 0, 0, jst),
					time.Date(2025, time.April, 27, 22, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 27, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 28, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 28, 10, 0, 0, 0, jst),
					time.Date(2025, time.April, 28, 22, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 28, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 29, 10, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 29, 10, 0, 0, 0, jst),
					time.Date(2025, time.April, 29, 22, 0, 0, 0, jst),
				),
				*pd.NewShift(
					time.Date(2025, time.April, 29, 22, 0, 0, 0, jst),
					time.Date(2025, time.April, 30, 10, 0, 0, 0, jst),
				),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sg, err := pd.NewShiftGenerator(
				jst,
				tt.since,
				tt.until,
				tt.handoffTimes,
				tt.include,
				tt.nonWorkingDays,
			)
			if err != nil {
				t.Fatal(err)
			}

			shifts := make([]pd.Shift, 0)
			for shift, included := range sg.Shifts() {
				if included {
					shifts = append(shifts, *shift)
				}
			}

			if !reflect.DeepEqual(shifts, tt.want) {
				t.Errorf("shifts = %v, want %v", shifts, tt.want)
			}
		})
	}
}

func TestNewShiftGenerator(t *testing.T) {
	const (
		springForward = "the clocks in America/New_York change on 2026-03-08, but daylight saving time is not supported"
		fallBack      = "the clocks in America/New_York change on 2026-11-01, but daylight saving time is not supported"
	)

	tests := []struct {
		name     string
		timeZone string
		since    string
		until    string
		handoffs []string
		wantErr  string
	}{
		{
			name:     "clocks change in the middle of the range",
			timeZone: "America/New_York",
			since:    "2026-03-01",
			until:    "2026-04-01",
			handoffs: []string{"09:00", "21:00"},
			wantErr:  springForward,
		},
		{
			name:     "clocks go back during the last shift",
			timeZone: "America/New_York",
			since:    "2026-10-31",
			until:    "2026-11-01",
			handoffs: []string{"02:00"},
			wantErr:  fallBack,
		},
		{
			name:     "range starts after the clocks go back",
			timeZone: "America/New_York",
			since:    "2026-11-01",
			until:    "2026-11-02",
			handoffs: []string{"02:00"},
		},
		{
			name:     "clocks change during the last shift",
			timeZone: "America/New_York",
			since:    "2026-03-01",
			until:    "2026-03-08",
			handoffs: []string{"09:00", "21:00"},
			wantErr:  springForward,
		},
		{
			name:     "clocks change exactly at the final handoff",
			timeZone: "America/New_York",
			since:    "2026-03-07",
			until:    "2026-03-08",
			handoffs: []string{"03:00"},
			wantErr:  springForward,
		},
		{
			name:     "clocks change exactly at the first handoff",
			timeZone: "America/New_York",
			since:    "2026-03-08",
			until:    "2026-03-09",
			handoffs: []string{"03:00"},
		},
		{
			name:     "range ends just before the change",
			timeZone: "America/New_York",
			since:    "2026-03-01",
			until:    "2026-03-08",
			handoffs: []string{"01:59", "09:00"},
		},
		{
			name:     "time zone without clock changes",
			timeZone: "Asia/Tokyo",
			since:    "2026-01-01",
			until:    "2027-01-01",
			handoffs: []string{"09:00", "21:00"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tz, err := time.LoadLocation(tt.timeZone)
			if err != nil {
				t.Fatal(err)
			}

			_, err = pd.NewShiftGenerator(tz, tt.since, tt.until, tt.handoffs, nil, nil)
			var got string
			if err != nil {
				got = err.Error()
			}
			if got != tt.wantErr {
				t.Errorf("error = %q; want %q", got, tt.wantErr)
			}
		})
	}
}
