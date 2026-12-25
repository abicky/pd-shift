package pd

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/PagerDuty/go-pagerduty"
)

func TestClient_GetScheduleV3WithContext(t *testing.T) {
	const scheduleResponse = `{
  "schedule": {
    "id": "PSHIFT1",
    "type": "schedule_v3",
    "name": "Weekly Rotation",
    "time_zone": "Asia/Tokyo",
    "final_schedule": {
      "type": "final_schedule",
      "rendered_coverage_percentage": 100,
      "computed_shift_assignments": [
        {
          "type": "computed_shift_assignment",
          "start_time": "2025-06-30T20:00:00Z",
          "end_time": "2025-07-07T20:00:00Z",
          "member": {"type": "user_member", "user_id": "PUSER01"},
          "source": {"type": "schedule_rotation", "rotation_id": "PROT001"}
        }
      ]
    },
    "users": [
      {"id": "PUSER01", "type": "user", "name": "John Smith", "email": "john@example.com"}
    ]
  }
}`
	wantSchedule := &ScheduleV3{
		ID:       "PSHIFT1",
		Type:     "schedule_v3",
		Name:     "Weekly Rotation",
		TimeZone: "Asia/Tokyo",
		FinalSchedule: &FinalScheduleV3{
			ComputedShiftAssignments: []ComputedShiftAssignment{
				{
					StartTime: "2025-06-30T20:00:00Z",
					EndTime:   "2025-07-07T20:00:00Z",
					Member:    ComputedShiftAssignmentMember{Type: MemberTypeUser, UserID: "PUSER01"},
				},
			},
		},
		Users: []pagerduty.User{
			{APIObject: pagerduty.APIObject{ID: "PUSER01", Type: "user"}, Name: "John Smith", Email: "john@example.com"},
		},
	}

	tokyoOpts := GetScheduleV3Options{
		TimeZone: "Asia/Tokyo",
		Since:    "2025-07-01T05:00:00+09:00",
		Until:    "2025-07-08T05:00:00+09:00",
		Includes: []string{"final_schedule", "users"},
	}
	utcOpts := tokyoOpts
	utcOpts.TimeZone = "UTC"

	tests := []struct {
		name         string
		id           string
		opts         GetScheduleV3Options
		wantTimeZone string
		wantStatus   int
	}{
		{
			name:         "Asia/Tokyo",
			id:           "PSHIFT1",
			opts:         tokyoOpts,
			wantTimeZone: "Asia/Tokyo",
			wantStatus:   http.StatusOK,
		},
		{
			name:         "UTC",
			id:           "PSHIFT1",
			opts:         utcOpts,
			wantTimeZone: "Etc/UTC",
			wantStatus:   http.StatusOK,
		},
		{
			name:       "schedule not found",
			id:         "PUNKNOWN",
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if want := "/v3/schedules/" + tt.id; r.URL.Path != want {
					t.Errorf("path = %q; want %q", r.URL.Path, want)
				}
				if got, want := r.Header.Get("Authorization"), "Token token=test-token"; got != want {
					t.Errorf("Authorization = %q; want %q", got, want)
				}
				q := r.URL.Query()
				if got := q.Get("time_zone"); got != tt.wantTimeZone {
					t.Errorf("time_zone = %q; want %q", got, tt.wantTimeZone)
				}
				if got := q.Get("since"); got != tt.opts.Since {
					t.Errorf("since = %q; want %q", got, tt.opts.Since)
				}
				if got := q.Get("until"); got != tt.opts.Until {
					t.Errorf("until = %q; want %q", got, tt.opts.Until)
				}
				if got := q["include[]"]; !reflect.DeepEqual(got, tt.opts.Includes) {
					t.Errorf("include[] = %q; want %q", got, tt.opts.Includes)
				}
				if q.Has("overflow") {
					t.Errorf("overflow = %q; want absent", q.Get("overflow"))
				}

				body := scheduleResponse
				if tt.wantStatus == http.StatusNotFound {
					body = `{"error":{"code":3004,"message":"Schedule Not Found"}}`
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.wantStatus)
				if _, err := w.Write([]byte(body)); err != nil {
					t.Errorf("write response body: %v", err)
				}
			}))
			t.Cleanup(server.Close)

			c := newClient("test-token", server.URL)
			got, err := c.GetScheduleV3WithContext(t.Context(), tt.id, tt.opts)
			if tt.wantStatus == http.StatusNotFound {
				apiErr, ok := errors.AsType[pagerduty.APIError](err)
				if !ok {
					t.Fatalf("GetScheduleV3WithContext() error = %v; want pagerduty.APIError", err)
				}
				if apiErr.StatusCode != tt.wantStatus {
					t.Errorf("APIError.StatusCode = %d; want %d", apiErr.StatusCode, tt.wantStatus)
				}
				return
			}

			if err != nil {
				t.Fatalf("GetScheduleV3WithContext() error = %v; want nil", err)
			}
			if !reflect.DeepEqual(got, wantSchedule) {
				t.Errorf("GetScheduleV3WithContext() = %+v; want %+v", got, wantSchedule)
			}
		})
	}
}
