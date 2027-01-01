package report

import (
	"io"
	"testing"
	"time"

	"github.com/PagerDuty/go-pagerduty"
	"go.uber.org/mock/gomock"

	"github.com/abicky/pd-shift/internal/pd"
	"github.com/abicky/pd-shift/testing/mock"
)

func Test_Collect_duplicateUserNames(t *testing.T) {
	const since, until = "2025-07-01", "2025-07-03"

	tests := []struct {
		name         string
		secondUserID string
		wantErr      string
	}{
		{
			name:         "same user twice",
			secondUserID: "PUSER01",
		},
		{
			name:         "different users with the same name",
			secondUserID: "PUSER02",
			wantErr:      `PagerDuty users "PUSER01" and "PUSER02" have the same name "John Smith", so their shifts cannot be counted separately`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := mock.NewMockClient(gomock.NewController(t))
			client.EXPECT().GetScheduleWithContext(gomock.Any(), "PSCHED1", gomock.Any()).Return(&pagerduty.Schedule{
				Name: "Weekly Rotation",
				FinalSchedule: pagerduty.ScheduleLayer{
					RenderedScheduleEntries: []pagerduty.RenderedScheduleEntry{
						{
							Start: "2025-07-01T05:00:00Z",
							End:   "2025-07-02T05:00:00Z",
							User:  pagerduty.APIObject{ID: "PUSER01", Summary: "John Smith"},
						},
						{
							Start: "2025-07-02T05:00:00Z",
							End:   "2025-07-03T05:00:00Z",
							User:  pagerduty.APIObject{ID: tt.secondUserID, Summary: "John Smith"},
						},
					},
				},
			}, nil)

			sg, err := pd.NewShiftGenerator(time.UTC, since, until, []string{"05:00"}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}

			_, err = Collect(t.Context(), io.Discard, client, time.UTC, since+" 05:00", until+" 05:00", []string{"PSCHED1"}, sg)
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
