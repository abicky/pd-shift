package main

import (
	_ "time/tzdata" // Embed time zone data for systems without it.

	"github.com/abicky/pd-shift/cmd"
)

func main() {
	cmd.Execute()
}
