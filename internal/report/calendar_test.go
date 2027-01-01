package report

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/abicky/pd-shift/internal/pd"
)

func Test_newCalendarCoverage(t *testing.T) {
	for _, tt := range []struct {
		name     string
		totals   []float64
		expected int
		want     string
		mismatch bool
	}{
		{name: "no shifts", want: "matches the 0 expected"},
		{name: "rounding error in the sum", totals: []float64{0.7, 0.2, 0.1}, expected: 1, want: "matches the 1 expected"},
		{name: "short", totals: []float64{1, 0.5}, expected: 3, want: "1.5 short of the 3 expected", mismatch: true},
		{name: "over", totals: []float64{1, 1.25}, expected: 2, want: "0.25 over the 2 expected", mismatch: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var users []calendarUser
			for _, total := range tt.totals {
				users = append(users, calendarUser{Total: total})
			}

			got := newCalendarCoverage(users, tt.expected)
			if got.Text != tt.want || got.Mismatch != tt.mismatch {
				t.Errorf("coverage = %q, mismatch %t; want %q, mismatch %t", got.Text, got.Mismatch, tt.want, tt.mismatch)
			}
		})
	}
}

func Test_calendarColor(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  string
	}{
		{input: "Red", want: "#7e1c2c"},
		{input: "Dark Slate Blue", want: "#001828"},
		{input: "darkolive-green", want: "#574d00"},
		{input: "unknown", want: missingCalendarColor},
	} {
		if got := calendarColor(tt.input); got != tt.want {
			t.Errorf("calendarColor(%q) = %q; want %q", tt.input, got, tt.want)
		}
	}
}

func Test_calendarLabelNotes(t *testing.T) {
	withLine := func(line calendarLine) calendarWeekView {
		cell := calendarCellView{Lines: []calendarLine{line}}
		window := calendarWindowView{Cells: []calendarCellView{cell}}
		return calendarWeekView{Schedules: []calendarScheduleView{{Windows: []calendarWindowView{window}}}}
	}
	withStatus := func(status string) calendarWeekView {
		return calendarWeekView{Days: []calendarDayView{{InMonth: true, Number: 1, Status: status}}}
	}

	for _, tt := range []struct {
		name  string
		weeks []calendarWeekView
		want  []string
	}{
		{
			name: "assigned shifts only",
			weeks: []calendarWeekView{
				withStatus(""),
				withLine(calendarLine{Assignment: &calendarAssignment{PartialShare: "0.50"}}),
			},
		},
		{
			name:  "one shift label",
			weeks: []calendarWeekView{withLine(calendarLine{Status: labelExcluded})},
			want:  []string{labelExcluded},
		},
		{
			name: "all labels",
			weeks: []calendarWeekView{
				withStatus(labelOutsideRange),
				withLine(calendarLine{Status: labelUnassigned}),
				withLine(calendarLine{Status: labelExcluded}),
			},
			want: []string{labelExcluded, labelUnassigned, labelOutsideRange},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, note := range calendarLabelNotes([]calendarMonthView{{Weeks: tt.weeks}}) {
				got = append(got, note.Label)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("explained labels = %q; want %q", got, tt.want)
			}
		})
	}
}

func Test_Report_WriteHTML(t *testing.T) {
	t.Run("week layout", func(t *testing.T) {
		weeks := renderHTML(t, newTwoDayReport()).Find(".week")
		if weeks.Length() != 6 {
			t.Fatalf("number of weeks in January 2027 = %d; want 6", weeks.Length())
		}

		week := weeks.Eq(1) // January 3–9, which has every shift in the report
		if got, want := week.AttrOr("style", ""), "--row-count: 6; --window-count: 2"; got != want {
			t.Errorf("week style = %q; want %q", got, want)
		}

		var got []weekElement
		for _, element := range week.Find(".week > .has-shifts, .schedule-block > .schedule, .schedule-block > .window, .schedule-block > .cell > .line").EachIter() {
			got = append(got, newWeekElement(element))
		}
		want := []weekElement{
			{"day has-shifts non-working", "3 Sun", "--column: 2"},
			{"day has-shifts", "4 Mon", "--column: 3"},

			{"schedule", "PRIMARY", "--row: 1"},
			{"window", "05:00–17:00", "--row: 2; --window: 1"},
			{"line assigned", "U1 Alice", "--row: 2; --column: 2; --window: 1"},
			{"line", "Excluded", "--row: 2; --column: 3; --window: 1"},
			{"window", "17:00–05:00 +1", "--row: 3; --window: 2"},
			{"line assigned", "U2 Bob", "--row: 3; --column: 2; --window: 2"},
			{"line assigned", "U3 Carol", "--row: 3; --column: 3; --window: 2"},

			{"schedule", "BACKUP", "--row: 4"},
			{"window", "05:00–17:00", "--row: 5; --window: 1"},
			{"line assigned", "U4 Dave", "--row: 5; --column: 2; --window: 1"},
			{"line", "Excluded", "--row: 5; --column: 3; --window: 1"},
			{"window", "17:00–05:00 +1", "--row: 6; --window: 2"},
			{"line assigned", "U5 Eve", "--row: 6; --column: 2; --window: 2"},
			{"line unassigned", "Unassigned", "--row: 6; --column: 3; --window: 2"},
		}
		if !slices.Equal(got, want) {
			t.Errorf("week =\n%swant\n%s", formatWeekElements(got), formatWeekElements(want))
		}
	})

	t.Run("with a non-working day", func(t *testing.T) {
		doc := renderHTML(t, newTwoDayReport())

		if got := doc.Find(".week > .non-working").Length(); got != 1 {
			t.Errorf("number of non-working days = %d; want 1, because other Sundays are outside the range", got)
		}
		if got := doc.Find(".non-working-legend").Length(); got != 1 {
			t.Errorf("number of notes about non-working days = %d; want 1", got)
		}
	})

	t.Run("without non-working days", func(t *testing.T) {
		report := newTwoDayReport()
		report.isNonWorkingDay = func(time.Time) bool { return false }

		if got := renderHTML(t, report).Find(".non-working-legend").Length(); got != 0 {
			t.Errorf("number of notes about non-working days = %d; want 0", got)
		}
	})
}

// newTwoDayReport returns a report of 12-hour shifts on Sunday, January 3 and
// Monday, January 4, 2027. Sundays are non-working days.
func newTwoDayReport() Report {
	report := Report{
		schedules:       []reportSchedule{{name: "PRIMARY"}, {name: "BACKUP"}},
		isNonWorkingDay: func(date time.Time) bool { return date.Weekday() == time.Sunday },
	}
	for _, name := range []string{"Alice", "Bob", "Carol", "Dave", "Eve"} {
		report.users = append(report.users, &reportUser{name: name, count: 1})
	}

	for _, s := range []struct {
		day, startHour  int
		primary, backup string // empty if no one is on call
		excluded        bool
	}{
		{day: 3, startHour: 5, primary: "Alice", backup: "Dave"},
		{day: 3, startHour: 17, primary: "Bob", backup: "Eve"},
		{day: 4, startHour: 5, excluded: true},
		{day: 4, startHour: 17, primary: "Carol"},
	} {
		start := time.Date(2027, 1, s.day, s.startHour, 0, 0, 0, time.UTC)
		shift := pd.NewShift(start, start.Add(12*time.Hour))
		shift.Details = make(map[string][]pd.ShiftDetail)
		for schedule, user := range map[string]string{"PRIMARY": s.primary, "BACKUP": s.backup} {
			if user != "" {
				shift.Details[schedule] = []pd.ShiftDetail{{User: user, Start: shift.Start, End: shift.End, Proportion: 1}}
			}
		}
		report.shifts = append(report.shifts, reportShift{Shift: shift, included: !s.excluded})
	}
	return report
}

func renderHTML(t *testing.T, report Report) *goquery.Document {
	t.Helper()

	var out bytes.Buffer
	if err := report.WriteHTML(&out, time.UTC, []string{"05:00", "17:00"}); err != nil {
		t.Fatal(err)
	}
	doc, err := goquery.NewDocumentFromReader(&out)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

type weekElement struct {
	class, text, position string
}

func newWeekElement(element *goquery.Selection) weekElement {
	text := element.Text()
	if spans := element.Find("span"); spans.Length() > 0 {
		text = strings.Join(spans.Map(func(_ int, span *goquery.Selection) string { return span.Text() }), " ")
	}

	// The cell that contains a line sets its position.
	positioned := element
	if element.HasClass("line") {
		positioned = element.Parent()
	}

	return weekElement{
		class:    element.AttrOr("class", ""),
		text:     text,
		position: positioned.AttrOr("style", ""),
	}
}

func formatWeekElements(elements []weekElement) string {
	var lines strings.Builder
	for _, element := range elements {
		fmt.Fprintf(&lines, "%q\n", element)
	}
	return lines.String()
}
