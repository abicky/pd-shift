package cmd

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PagerDuty/go-pagerduty"
	"github.com/PuerkitoBio/goquery"
	"github.com/abicky/pd-shift/internal/pd"
	"github.com/abicky/pd-shift/testing/mock"
	"go.uber.org/mock/gomock"
)

func Test_runCount_html(t *testing.T) {
	const since, until = "2026-11-01", "2026-12-02"
	client := newTwoScheduleClient(t, since, until)

	run := func(format string) (output, warnings string) {
		t.Helper()

		handoffs := []string{"05:00", "13:00", "21:00"}
		included := []string{"working-days:21:00-05:00", "non-working-days"}
		sg, err := pd.NewShiftGenerator(time.UTC, since, until, handoffs, included, []string{"Sat", "Sun"})
		if err != nil {
			t.Fatal(err)
		}

		var out, errOut bytes.Buffer
		err = runCount(t.Context(), &out, &errOut, client, time.UTC, since+" 05:00", until+" 05:00",
			[]string{"PRIMARY", "BACKUP"}, sg, countOutput{format: format, handoffTimes: handoffs})
		if err != nil {
			t.Fatalf("runCount(%q) = %v; want nil", format, err)
		}
		return out.String(), errOut.String()
	}

	text, _ := run("text")
	page, warnings := run("html")

	// "make preview" opens this file. Without -artifacts, it is removed after the test.
	if err := os.WriteFile(filepath.Join(t.ArtifactDir(), "calendar.html"), []byte(page), 0o644); err != nil {
		t.Error(err)
	}

	doc := parseHTML(t, page)
	calendar := doc.Find(".calendar")

	t.Run("color lookup warning", func(t *testing.T) {
		if want := `could not get PagerDuty color for user "PUSER3"`; !strings.Contains(warnings, want) {
			t.Errorf("warnings = %q; want them to contain %q", warnings, want)
		}
	})

	t.Run("page structure", func(t *testing.T) {
		if !strings.HasPrefix(page, "<!doctype html>") || !strings.HasSuffix(strings.TrimSpace(page), "</html>") {
			t.Error("HTML lacks a doctype or closing tag; want a complete page")
		}
		if got, want := doc.Find("button#copy-summary[hidden]").Text(), "Copy summary"; got != want {
			t.Errorf("hidden copy button = %q; want %q", got, want)
		}
		if got, want := doc.Find(".report-title h1").Text(), "November 2026 – December 2026"; got != want {
			t.Errorf("heading = %q; want %q", got, want)
		}
		if got, want := doc.Find(".report-title p").Text(), "On-call shifts, UTC time"; got != want {
			t.Errorf("subheading = %q; want %q", got, want)
		}
		if got, want := texts(calendar.Find(".month h2")), []string{"November 2026", "December 2026"}; !slices.Equal(got, want) {
			t.Errorf("month headings = %q; want %q", got, want)
		}
	})

	t.Run("summary matches text output", func(t *testing.T) {
		want, _, _ := strings.Cut(text, "\n# Details\n")

		if got := "# Summary\n\n" + doc.Find("#summary-text").Text(); got != want {
			t.Errorf("HTML summary = %q; want %q", got, want)
		}
		if got := clipboardSummary(t, doc); got != want {
			t.Errorf("clipboard summary = %q; want %q", got, want)
		}
	})

	t.Run("users", func(t *testing.T) {
		type userRow struct {
			radioID, name, barStyle, total string
		}

		var got []userRow
		for _, user := range doc.Find(".users li:not(.everyone)").EachIter() {
			got = append(got, userRow{
				radioID:  user.Find("input[type=radio][name=user]").AttrOr("id", ""),
				name:     user.Find(".user-name").Text(),
				barStyle: user.Find(".bar").AttrOr("style", ""),
				total:    user.Find(".total").Text(),
			})
		}
		want := []userRow{
			{"user-U1", "U1 A & B", "width: 100.0%; background: #208921", "2.25"},
			{"user-U2", "U2 B", "width: 22.2%; background: #001828", "0.50"},
			{"user-U3", "U3 C", "width: 44.4%; background: #64748b", "1.00"},
		}
		checkRows(t, "users", got, want)
	})

	t.Run("user filter styles", func(t *testing.T) {
		styles := doc.Find("style").Text()
		for _, code := range []string{"U1", "U2", "U3"} {
			rule := fmt.Sprintf(`main:has(#user-%[1]s:checked) .line:not([data-user="%[1]s"])`, code)
			if !strings.Contains(styles, rule) {
				t.Errorf("styles lack %q; want a rule fading other users' lines", rule)
			}
		}
	})

	t.Run("label notes", func(t *testing.T) {
		got := texts(doc.Find(".calendar-notes .label-notes strong"))
		if want := []string{"Excluded", "Unassigned", "Outside range"}; !slices.Equal(got, want) {
			t.Errorf("explained labels = %q; want %q", got, want)
		}
	})

	t.Run("assigned lines", func(t *testing.T) {
		type assignedLine struct {
			user, style, code, name, share, window string
		}

		var got []assignedLine
		for _, line := range calendar.Find(".line.assigned").EachIter() {
			got = append(got, assignedLine{
				user:   line.AttrOr("data-user", ""),
				style:  line.AttrOr("style", ""),
				code:   line.Find(".user-code").Text(),
				name:   line.Find(".line-name").Text(),
				share:  line.Find(".line-share").Text(),
				window: line.Find(".line-window").Text(),
			})
		}
		want := []assignedLine{
			{"U1", "background: #208921", "U1", "A & B", "0.25", "05:00–07:00"},
			{"U2", "background: #001828", "U2", "B", "0.50", "09:00–13:00"},
			{"U1", "background: #208921", "U1", "A & B", "", ""},
			{"U3", "background: #64748b", "U3", "C", "", ""},
			{"U1", "background: #208921", "U1", "A & B", "", ""},
		}
		checkRows(t, "assigned lines", got, want)
	})

	t.Run("other calendar labels", func(t *testing.T) {
		for _, tt := range []struct {
			selector string
			want     []string
		}{
			{selector: ".schedule", want: []string{"Rotation <A>", "Rotation <B>"}},
			{selector: ".window", want: []string{"05:00–13:00", "13:00–21:00", "21:00–05:00 +1"}},
			{selector: ".line.unassigned span", want: []string{"07:00–09:00", "Unassigned"}},
			{selector: ".line:not(.assigned, .unassigned) span", want: []string{"Excluded"}},
			{selector: ".day-status", want: []string{"Outside range"}},
		} {
			got := texts(calendar.Find(tt.selector))
			slices.Sort(got)
			got = slices.Compact(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("sorted distinct texts of %q = %q; want %q", tt.selector, got, tt.want)
			}
		}
	})
}

func Test_runCount_htmlSingleMonthHeading(t *testing.T) {
	tz, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}

	const since, until = "2027-01-01", "2027-02-01"
	handoffs := []string{"05:00", "17:00"}
	sg, err := pd.NewShiftGenerator(tz, since, until, handoffs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	err = runCount(t.Context(), &out, io.Discard, nil, tz, since+" 05:00", until+" 05:00", nil, sg,
		countOutput{format: "html", handoffTimes: handoffs})
	if err != nil {
		t.Fatalf("runCount(html) = %v; want nil", err)
	}

	doc := parseHTML(t, out.String())
	if got, want := doc.Find(".report-title h1").Text(), "January 2027"; got != want {
		t.Errorf("heading = %q; want %q", got, want)
	}
	if got, want := doc.Find(".report-title p").Text(), "On-call shifts, Asia/Tokyo time"; got != want {
		t.Errorf("subheading = %q; want %q", got, want)
	}
	if got := texts(doc.Find(".month h2")); len(got) > 0 {
		t.Errorf("month headings = %q; want none, because the page heading shows the month", got)
	}
}

// newTwoScheduleClient returns a client that serves one text report and one HTML report.
//
// PRIMARY has no one on call from 07:00 to 09:00 on November 1.
// BACKUP is a shift-based schedule, which is available only from the v3 API.
//
// Each user gets a color in a different way: PUSER1 from their profile, PUSER2 from
// the BACKUP schedule, and PUSER3 from the fallback because the profile lookup fails.
func newTwoScheduleClient(t *testing.T, since, until string) pd.Client {
	t.Helper()

	entry := func(start, end, id, name string) pagerduty.RenderedScheduleEntry {
		return pagerduty.RenderedScheduleEntry{
			Start: start, End: end, User: pagerduty.APIObject{ID: id, Summary: name},
		}
	}
	primary := &pagerduty.Schedule{
		Name: "Rotation <A>",
		FinalSchedule: pagerduty.ScheduleLayer{RenderedScheduleEntries: []pagerduty.RenderedScheduleEntry{
			entry("2026-11-01T05:00:00Z", "2026-11-01T07:00:00Z", "PUSER1", "A & B"),
			entry("2026-11-01T09:00:00Z", "2026-11-01T13:00:00Z", "PUSER2", "B"),
			entry("2026-11-30T21:00:00Z", "2026-12-01T05:00:00Z", "PUSER1", "A & B"),
		}},
	}

	assignment := func(start, end, id string) pd.ComputedShiftAssignment {
		return pd.ComputedShiftAssignment{
			StartTime: start, EndTime: end,
			Member: pd.ComputedShiftAssignmentMember{Type: pd.MemberTypeUser, UserID: id},
		}
	}
	backup := &pd.ScheduleV3{
		Name: "Rotation <B>",
		Users: []pagerduty.User{
			{APIObject: pagerduty.APIObject{ID: "PUSER1"}, Name: "A & B"},
			{APIObject: pagerduty.APIObject{ID: "PUSER2"}, Name: "B", Color: "dark-slate-blue"},
			{APIObject: pagerduty.APIObject{ID: "PUSER3"}, Name: "C"},
		},
		FinalSchedule: &pd.FinalScheduleV3{ComputedShiftAssignments: []pd.ComputedShiftAssignment{
			assignment("2026-11-01T05:00:00Z", "2026-11-01T13:00:00Z", "PUSER1"),
			assignment("2026-11-01T13:00:00Z", "2026-11-01T21:00:00Z", "PUSER3"),
		}},
	}
	shiftBasedScheduleErr := pagerduty.APIError{
		StatusCode: http.StatusBadRequest,
		APIError: pagerduty.NullAPIErrorObject{
			Valid:       true,
			ErrorObject: pagerduty.APIErrorObject{Code: 3005},
		},
	}

	options := pagerduty.GetScheduleOptions{
		TimeZone: "UTC", Since: since + " 05:00", Until: until + " 05:00",
	}
	optionsV3 := pd.GetScheduleV3Options{
		TimeZone: "UTC", Since: since + "T05:00:00Z", Until: until + "T05:00:00Z",
		Includes: []string{"final_schedule", "users"},
	}

	client := mock.NewMockClient(gomock.NewController(t))

	// Both reports fetch the schedules.
	client.EXPECT().GetScheduleWithContext(t.Context(), "PRIMARY", options).Return(primary, nil).Times(2)
	client.EXPECT().GetScheduleWithContext(t.Context(), "BACKUP", options).Return(nil, shiftBasedScheduleErr).Times(2)
	client.EXPECT().GetScheduleV3WithContext(t.Context(), "BACKUP", optionsV3).Return(backup, nil).Times(2)

	// Only the HTML report looks up colors missing from the schedules.
	client.EXPECT().GetUserWithContext(t.Context(), "PUSER1", pagerduty.GetUserOptions{}).
		Return(&pagerduty.User{Color: "lime"}, nil).Times(1)
	client.EXPECT().GetUserWithContext(t.Context(), "PUSER3", pagerduty.GetUserOptions{}).
		Return(nil, errors.New("user profile unavailable")).Times(1)

	return client
}

func parseHTML(t *testing.T, page string) *goquery.Document {
	t.Helper()

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func texts(selection *goquery.Selection) []string {
	return selection.Map(func(_ int, element *goquery.Selection) string { return element.Text() })
}

var summaryTextPattern = regexp.MustCompile(`(?m)^const summaryText = (.*);$`)

// clipboardSummary returns the text that the "Copy summary" button copies.
func clipboardSummary(t *testing.T, doc *goquery.Document) string {
	t.Helper()

	match := summaryTextPattern.FindStringSubmatch(doc.Find("script").Text())
	if match == nil {
		t.Fatal("script lacks summaryText; want a JSON string")
	}

	var summary string
	if err := json.Unmarshal([]byte(match[1]), &summary); err != nil {
		t.Fatalf("decode clipboard summary: %v; want a JSON string", err)
	}
	return summary
}

func checkRows[T comparable](t *testing.T, name string, got, want []T) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Errorf("%s =\n%swant\n%s", name, formatRows(got), formatRows(want))
	}
}

func formatRows[T any](rows []T) string {
	var lines strings.Builder
	for _, row := range rows {
		fmt.Fprintf(&lines, "%+v\n", row)
	}
	return lines.String()
}
