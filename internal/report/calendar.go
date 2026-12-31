package report

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/abicky/pd-shift/internal/pd"
)

const calendarMonthLayout = "January 2006"

const (
	labelColumn      = 1
	firstDayColumn   = labelColumn + 1
	dayNumberRow     = 1
	firstScheduleRow = dayNumberRow
)

const (
	labelExcluded     = "Excluded"
	labelUnassigned   = "Unassigned"
	labelOutsideRange = "Outside range"
)

type calendarUser struct {
	Name            string
	Code            string
	Color           string
	Total           float64
	BarWidthPercent string
}

type calendarMonth struct {
	firstDay         time.Time
	shiftsByStartDay map[int][]reportShift
}

type calendarMonthView struct {
	Name              string
	HasNonWorkingDays bool
	Weeks             []calendarWeekView
}

// calendarWeekView is a Sunday-to-Saturday week placed on a CSS grid.
// With two schedules and two handoff times, wide screens show:
//
//	Column 1              | 2     | 3     | ... | 8
//	Row 1  PRIMARY        | 3 Sun | 4 Mon | ... | 9 Sat   schedule name, day numbers
//	Row 2  05:00–17:00    | cell  | cell  | ... |         window 1
//	Row 3  17:00–05:00 +1 | cell  | cell  | ... |         window 2
//	Row 4  BACKUP         |       |       | ... |         schedule name
//	Row 5  05:00–17:00    | cell  | cell  | ... |         window 1
//	Row 6  17:00–05:00 +1 | cell  | cell  | ... |         window 2
//
// Each day spans every row, behind its cells. Days without shifts have no cells.
//
// Phones show a separate grid for each schedule, with a row for each day and a
// column for each window:
//
//	PRIMARY | 05:00–17:00 | 17:00–05:00 +1
//	3 Sun   | cell        | cell
//	4 Mon   | cell        | cell
type calendarWeekView struct {
	RowCount    int
	WindowCount int
	Days        []calendarDayView
	Schedules   []calendarScheduleView
}

type calendarDayView struct {
	Column            int
	InMonth           bool
	Number            int
	Weekday           string
	HasShifts         bool
	Status            string
	NonWorkingInRange bool
}

type calendarScheduleView struct {
	Row     int
	Name    string
	Windows []calendarWindowView
}

type calendarWindowView struct {
	Row    int
	Number int
	Label  string
	Cells  []calendarCellView
}

type calendarCellView struct {
	Row    int
	Column int
	Lines  []calendarLine
}

type calendarLine struct {
	Status     string
	Assignment *calendarAssignment
	Window     string
}

type calendarAssignment struct {
	User         calendarUser
	PartialShare string
	Title        string
}

func (line calendarLine) IsUnassigned() bool {
	return line.Status == labelUnassigned
}

func (report Report) calendarUsers() []calendarUser {
	highest := 0.0
	for _, user := range report.users {
		highest = max(highest, user.count)
	}

	users := make([]calendarUser, len(report.users))
	for i, user := range report.users {
		users[i] = calendarUser{
			Name:  user.name,
			Code:  fmt.Sprintf("U%d", i+1),
			Color: calendarColor(user.color),
			Total: user.count,
		}
		if highest > 0 {
			users[i].BarWidthPercent = fmt.Sprintf("%.1f", user.count/highest*100)
		}
	}
	return users
}

type calendarCoverage struct {
	Total    float64
	Text     string
	Mismatch bool
}

func newCalendarCoverage(users []calendarUser, expected int) calendarCoverage {
	total := 0.0
	for _, user := range users {
		total += user.Total
	}

	coverage := calendarCoverage{Total: total}
	difference := roundToHundredths(total - float64(expected))
	amount := strconv.FormatFloat(math.Abs(difference), 'f', -1, 64)
	switch {
	case difference < 0:
		coverage.Text = fmt.Sprintf("%s short of the %d expected", amount, expected)
		coverage.Mismatch = true
	case difference > 0:
		coverage.Text = fmt.Sprintf("%s over the %d expected", amount, expected)
		coverage.Mismatch = true
	default:
		coverage.Text = fmt.Sprintf("matches the %d expected", expected)
	}
	return coverage
}

func roundToHundredths(value float64) float64 {
	return math.Round(value*100) / 100
}

type calendarLabelNote struct {
	Label       string
	Description string
}

func calendarLabelNotes(months []calendarMonthView) []calendarLabelNote {
	used := make(map[string]bool)
	for _, month := range months {
		for _, week := range month.Weeks {
			week.collectLabels(used)
		}
	}

	notes := []calendarLabelNote{
		{Label: labelExcluded, Description: "the shift doesn't match the report's conditions, so it isn't counted"},
		{Label: labelUnassigned, Description: "no one was on call for all or part of a counted shift"},
		{Label: labelOutsideRange, Description: "the date isn't part of this report"},
	}
	return slices.DeleteFunc(notes, func(note calendarLabelNote) bool { return !used[note.Label] })
}

func (week calendarWeekView) collectLabels(used map[string]bool) {
	for _, day := range week.Days {
		used[day.Status] = true
	}

	for _, schedule := range week.Schedules {
		for _, window := range schedule.Windows {
			for _, cell := range window.Cells {
				for _, line := range cell.Lines {
					used[line.Status] = true
				}
			}
		}
	}
}

func (report Report) calendarMonths(tz *time.Location) []calendarMonth {
	var months []calendarMonth
	for _, shift := range report.shifts {
		year, month, day := shift.Start.In(tz).Date()
		firstDay := time.Date(year, month, 1, 0, 0, 0, 0, tz)
		if len(months) == 0 || !months[len(months)-1].firstDay.Equal(firstDay) {
			months = append(months, calendarMonth{firstDay: firstDay, shiftsByStartDay: make(map[int][]reportShift)})
		}

		shiftsByStartDay := months[len(months)-1].shiftsByStartDay
		shiftsByStartDay[day] = append(shiftsByStartDay[day], shift)
	}
	return months
}

func calendarPeriod(months []calendarMonth) string {
	if len(months) == 0 {
		return ""
	}

	period := months[0].firstDay.Format(calendarMonthLayout)
	if len(months) > 1 {
		period += " – " + months[len(months)-1].firstDay.Format(calendarMonthLayout)
	}
	return period
}

type calendarBuilder struct {
	report       Report
	tz           *time.Location
	windowLabels []string
	usersByName  map[string]calendarUser
}

func newCalendarBuilder(report Report, tz *time.Location, handoffTimes []string, users []calendarUser) calendarBuilder {
	usersByName := make(map[string]calendarUser, len(users))
	for _, user := range users {
		usersByName[user.Name] = user
	}

	return calendarBuilder{
		report:       report,
		tz:           tz,
		windowLabels: windowLabels(handoffTimes),
		usersByName:  usersByName,
	}
}

func windowLabels(handoffTimes []string) []string {
	labels := make([]string, len(handoffTimes))
	for i, start := range handoffTimes {
		if i < len(handoffTimes)-1 {
			labels[i] = start + "–" + handoffTimes[i+1]
		} else {
			labels[i] = start + "–" + handoffTimes[0] + " +1"
		}
	}
	return labels
}

func (b calendarBuilder) monthViews(months []calendarMonth) []calendarMonthView {
	views := make([]calendarMonthView, len(months))
	for i, month := range months {
		views[i] = b.monthView(month)
	}
	return views
}

func (b calendarBuilder) monthView(month calendarMonth) calendarMonthView {
	view := calendarMonthView{Name: month.firstDay.Format(calendarMonthLayout)}

	firstSunday := 1 - int(month.firstDay.Weekday())
	lastDay := month.firstDay.AddDate(0, 1, -1).Day()
	for sunday := firstSunday; sunday <= lastDay; sunday += 7 {
		week := b.weekView(month, sunday, lastDay)
		view.Weeks = append(view.Weeks, week)
		if slices.ContainsFunc(week.Days, func(day calendarDayView) bool { return day.NonWorkingInRange }) {
			view.HasNonWorkingDays = true
		}
	}
	return view
}

func (b calendarBuilder) weekView(month calendarMonth, sunday, lastDay int) calendarWeekView {
	var week calendarWeekView
	for weekday := range 7 {
		week.Days = append(week.Days, b.dayView(month, sunday+weekday, lastDay, dayColumn(weekday)))
	}

	windowCount := len(b.windowLabels)
	for i, schedule := range b.report.schedules {
		view := calendarScheduleView{
			Row:  scheduleRow(i, windowCount),
			Name: schedule.name,
		}
		for windowIndex := range b.windowLabels {
			window := b.windowView(month, sunday, schedule.name, windowIndex, view.Row+1+windowIndex)
			window.Number = windowIndex + 1
			view.Windows = append(view.Windows, window)
		}
		week.Schedules = append(week.Schedules, view)
	}

	scheduleCount := len(b.report.schedules)
	week.WindowCount = windowCount
	week.RowCount = max(dayNumberRow, scheduleRow(scheduleCount, windowCount)-1)
	return week
}

func scheduleRow(scheduleIndex, windowCount int) int {
	rowsPerSchedule := 1 + windowCount
	return firstScheduleRow + scheduleIndex*rowsPerSchedule
}

func dayColumn(weekday int) int {
	return firstDayColumn + weekday
}

func (b calendarBuilder) dayView(month calendarMonth, day, lastDay, column int) calendarDayView {
	if day < 1 || day > lastDay {
		return calendarDayView{Column: column}
	}

	date := month.firstDay.AddDate(0, 0, day-1)
	view := calendarDayView{
		Column:    column,
		InMonth:   true,
		Number:    day,
		Weekday:   date.Format("Mon"),
		HasShifts: month.shiftsByStartDay[day] != nil,
	}

	if !view.HasShifts {
		view.Status = labelOutsideRange
		return view
	}

	view.NonWorkingInRange = b.report.isNonWorkingDay(date)
	return view
}

func (b calendarBuilder) windowView(month calendarMonth, sunday int, scheduleName string, windowIndex, row int) calendarWindowView {
	view := calendarWindowView{Row: row, Label: b.windowLabels[windowIndex]}
	for weekday := range 7 {
		shifts := month.shiftsByStartDay[sunday+weekday]
		if windowIndex >= len(shifts) {
			continue
		}

		view.Cells = append(view.Cells, calendarCellView{
			Row:    row,
			Column: dayColumn(weekday),
			Lines:  b.shiftLines(shifts[windowIndex], scheduleName),
		})
	}
	return view
}

func (b calendarBuilder) shiftLines(shift reportShift, scheduleName string) []calendarLine {
	details := shift.Details[scheduleName]

	switch {
	case !shift.included:
		return []calendarLine{{Status: labelExcluded}}
	case len(details) == 0:
		return []calendarLine{{Status: labelUnassigned}}
	case len(details) == 1 && details[0].Proportion == 1:
		return []calendarLine{{Assignment: b.assignment(details[0])}}
	default:
		return b.splitShiftLines(shift.Start.In(b.tz), shift.End.In(b.tz), details)
	}
}

func (b calendarBuilder) splitShiftLines(shiftStart, shiftEnd time.Time, details []pd.ShiftDetail) []calendarLine {
	var lines []calendarLine
	coveredUntil := shiftStart
	for _, detail := range details {
		start, end := detail.Start.In(b.tz), detail.End.In(b.tz)
		if start.After(coveredUntil) {
			lines = append(lines, gapLine(coveredUntil, start, shiftStart))
		}

		assignment := b.assignment(detail)
		assignment.PartialShare = fmt.Sprintf("%.2f", detail.Proportion)
		lines = append(lines, calendarLine{Assignment: assignment, Window: coverageWindow(start, end, shiftStart)})

		if end.After(coveredUntil) {
			coveredUntil = end
		}
	}

	if shiftEnd.After(coveredUntil) {
		lines = append(lines, gapLine(coveredUntil, shiftEnd, shiftStart))
	}
	return lines
}

func (b calendarBuilder) assignment(detail pd.ShiftDetail) *calendarAssignment {
	start, end := detail.Start.In(b.tz), detail.End.In(b.tz)
	return &calendarAssignment{
		User:  b.usersByName[detail.User],
		Title: fmt.Sprintf("%s, %s – %s", detail.User, start.Format(time.RFC3339), end.Format(time.RFC3339)),
	}
}

func gapLine(start, end, shiftStart time.Time) calendarLine {
	return calendarLine{Status: labelUnassigned, Window: coverageWindow(start, end, shiftStart)}
}

func coverageWindow(start, end, shiftStart time.Time) string {
	return windowTime(start, shiftStart) + "–" + windowTime(end, shiftStart)
}

func windowTime(t, shiftStart time.Time) string {
	layout := "15:04"
	if t.Second() != 0 {
		layout = time.TimeOnly
	}

	text := t.Format(layout)
	if t.Format(time.DateOnly) != shiftStart.Format(time.DateOnly) {
		text += " +1"
	}
	return text
}
