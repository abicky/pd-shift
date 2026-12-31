package report

import "strings"

const missingCalendarColor = "#64748b"

// These sRGB colors were sampled from the PagerDuty schedule color picker.
var pagerDutyCalendarColors = map[string]string{
	"darkmagenta":     "#a81794",
	"darkred":         "#7a3163",
	"deeppink":        "#a75e88",
	"crimson":         "#4e1538",
	"mediumvioletred": "#ac1763",
	"red":             "#7e1c2c",
	"chocolate":       "#4a1a1e",
	"firebrick":       "#a8000f",
	"maroon":          "#720200",
	"orangered":       "#ac4f3e",
	"orange":          "#c03800",
	"cayenne":         "#883b01",
	"saddlebrown":     "#3d2618",
	"brown":           "#654321",
	"darkorange":      "#975800",
	"darkgoldenrod":   "#9b6f08",
	"darkolivegreen":  "#574d00",
	"forestgreen":     "#807600",
	"limegreen":       "#6f7340",
	"olivedrab":       "#3d441e",
	"darkgreen":       "#305900",
	"seagreen":        "#5e7f5b",
	"lime":            "#208921",
	"green":           "#016333",
	"darkcyan":        "#013d32",
	"turquoise":       "#015c65",
	"teal":            "#00788f",
	"darkslateblue":   "#001828",
	"steelblue":       "#427bab",
	"blue":            "#025ea2",
	"royalblue":       "#28408b",
	"slateblue":       "#566795",
	"midnightblue":    "#141a62",
	"blueviolet":      "#5439ff",
	"indigo":          "#4b0082",
	"purple":          "#7926ab",
	"darkorchid":      "#a34bd5",
	"grey":            "#333333",
	"darkslategrey":   "#5a706e",
}

func calendarColor(name string) string {
	key := strings.ToLower(strings.Join(strings.Fields(name), ""))
	key = strings.ReplaceAll(key, "-", "")
	if color, ok := pagerDutyCalendarColors[key]; ok {
		return color
	}
	return missingCalendarColor
}
