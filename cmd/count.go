package cmd

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/abicky/pd-shift/internal/pd"
	"github.com/abicky/pd-shift/internal/report"
)

const (
	formatText = "text"
	formatHTML = "html"
)

var countCmd = &cobra.Command{
	Use:   "count",
	Short: "Count PagerDuty on-call shifts",
	Long: `This command counts PagerDuty on-call shifts based on the specified configuration.
For full configuration details, refer to https://github.com/abicky/pd-shift#configurations`,
	Args:    cobra.NoArgs,
	GroupID: defaultCommandGroup.ID,
	RunE: func(cmd *cobra.Command, _ []string) error {
		// Prevent showing usage after validation
		cmd.SilenceUsage = true

		v := vipers[cmd]
		format := v.GetString("format")
		if format != formatText && format != formatHTML {
			return fmt.Errorf("unknown count output format %q; choose text or html", format)
		}

		tz, err := time.LoadLocation(v.GetString("time-zone"))
		if err != nil {
			return err
		}

		handoffTimes := v.GetStringSlice("handoff-times")
		slices.Sort(handoffTimes)

		since := v.GetString("since")
		until := v.GetString("until")

		sg, err := pd.NewShiftGenerator(tz, since, until, handoffTimes, v.GetStringSlice("include"), v.GetStringSlice("non-working-days"))
		if err != nil {
			return err
		}

		client := pd.NewClient(viper.GetString("api-key"))

		return runCount(
			cmd.Context(),
			cmd.OutOrStdout(),
			cmd.ErrOrStderr(),
			client,
			tz,
			// Align time to the first handoff time to include entire shifts
			since+" "+handoffTimes[0],
			until+" "+handoffTimes[0],
			v.GetStringSlice("schedule-ids"),
			sg,
			countOutput{format: format, handoffTimes: handoffTimes},
		)
	},
}

func init() {
	rootCmd.AddCommand(countCmd)

	countCmd.Flags().String("time-zone", "UTC", "Time zone used for handoff-times, since, and until")
	countCmd.Flags().StringSlice("schedule-ids", []string{}, "List of scheduled IDs to include in the count")
	cobra.CheckErr(countCmd.MarkFlagRequired("schedule-ids"))
	countCmd.Flags().StringSlice("handoff-times", []string{}, "List of handoff times")
	cobra.CheckErr(countCmd.MarkFlagRequired("handoff-times"))
	countCmd.Flags().StringSlice("include", []string{}, "List of shifts to count")
	countCmd.Flags().StringSlice("non-working-days", []string{}, "List of non-working days used by include")
	countCmd.Flags().String("since", "", "Start of the date range for counting on-call shifts")
	cobra.CheckErr(countCmd.MarkFlagRequired("since"))
	countCmd.Flags().String("until", "", "End of the date range for counting on-call shifts")
	cobra.CheckErr(countCmd.MarkFlagRequired("until"))
	countCmd.Flags().String("format", formatText, "Output format (text or html)")
}

type countOutput struct {
	format       string
	handoffTimes []string
}

func runCount(ctx context.Context, out, errOut io.Writer, client pd.Client, tz *time.Location, since, until string, scheduleIDs []string, sg *pd.ShiftGenerator, output countOutput) error {
	r, err := report.Collect(ctx, errOut, client, tz, since, until, scheduleIDs, sg)
	if err != nil {
		return err
	}

	if output.format != formatHTML {
		return r.WriteText(out)
	}

	if err := r.LoadUserColors(ctx, client, errOut); err != nil {
		return err
	}
	return r.WriteHTML(out, tz, output.handoffTimes)
}
