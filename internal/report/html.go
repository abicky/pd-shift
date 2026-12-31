package report

import (
	_ "embed"
	"html/template"
	"io"
	"slices"
	"time"
)

//go:embed calendar.html.tmpl
var calendarHTML string

var calendarTemplate = template.Must(template.New("calendar").Parse(calendarHTML))

type calendarPage struct {
	Period            string
	TimeZone          string
	Summary           string
	Clipboard         string
	Coverage          calendarCoverage
	Users             []calendarUser
	HasNonWorkingDays bool
	LabelNotes        []calendarLabelNote
	Months            []calendarMonthView
}

// WriteHTML writes a standalone page with the summary and a monthly calendar.
// Call LoadUserColors first to include colors missing from the schedules.
func (report Report) WriteHTML(out io.Writer, tz *time.Location, handoffTimes []string) error {
	users := report.calendarUsers()
	months := report.calendarMonths(tz)
	monthViews := newCalendarBuilder(report, tz, handoffTimes, users).monthViews(months)
	summary := report.summary()

	return calendarTemplate.Execute(out, calendarPage{
		Period:    calendarPeriod(months),
		TimeZone:  tz.String(),
		Summary:   summary,
		Clipboard: summaryHeading + summary,
		Coverage:  newCalendarCoverage(users, report.expectedTotal),
		Users:     users,
		HasNonWorkingDays: slices.ContainsFunc(monthViews, func(month calendarMonthView) bool {
			return month.HasNonWorkingDays
		}),
		LabelNotes: calendarLabelNotes(monthViews),
		Months:     monthViews,
	})
}
