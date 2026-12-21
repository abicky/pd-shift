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
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/schedules/PSHIFT1" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			if _, err := w.Write([]byte(`{"error":{"code":3004,"message":"Schedule Not Found"}}`)); err != nil {
				t.Errorf("write 404 response body: %v", err)
			}
			return
		}
		if got, want := r.Header.Get("Authorization"), "Token token=test-token"; got != want {
			t.Errorf("Authorization = %q; want %q", got, want)
		}
		q := r.URL.Query()
		if got, want := q.Get("time_zone"), "Asia/Tokyo"; got != want {
			t.Errorf("time_zone = %q; want %q", got, want)
		}
		if got, want := q.Get("since"), "2025-07-01T05:00:00+09:00"; got != want {
			t.Errorf("since = %q; want %q", got, want)
		}
		if got, want := q.Get("until"), "2025-07-08T05:00:00+09:00"; got != want {
			t.Errorf("until = %q; want %q", got, want)
		}
		if got, want := q["include[]"], []string{"final_schedule", "users"}; !reflect.DeepEqual(got, want) {
			t.Errorf("include[] = %q; want %q", got, want)
		}
		if q.Has("overflow") {
			t.Errorf("overflow = %q; want absent", q.Get("overflow"))
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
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
}`))
	}))
	defer ts.Close()

	c := newClient("test-token", ts.URL)

	got, err := c.GetScheduleV3WithContext(t.Context(), "PSHIFT1", GetScheduleV3Options{
		TimeZone: "Asia/Tokyo",
		Since:    "2025-07-01T05:00:00+09:00",
		Until:    "2025-07-08T05:00:00+09:00",
		Includes: []string{"final_schedule", "users"},
	})
	if err != nil {
		t.Fatalf("GetScheduleV3WithContext() = %v; want nil", err)
	}

	want := &ScheduleV3{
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
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetScheduleV3WithContext() = %+v; want %+v", got, want)
	}

	_, err = c.GetScheduleV3WithContext(t.Context(), "PUNKNOWN", GetScheduleV3Options{})
	var apiErr pagerduty.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("GetScheduleV3WithContext() error = %v; want pagerduty.APIError", err)
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("APIError.StatusCode = %d; want %d", apiErr.StatusCode, http.StatusNotFound)
	}
}
