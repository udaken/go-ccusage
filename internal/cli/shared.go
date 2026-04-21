package cli

import (
	"fmt"
	"regexp"
	"time"

	"github.com/spf13/cobra"
	"github.com/udaken/go-ccusage/internal/dateutil"
	"github.com/udaken/go-ccusage/internal/loader"
	"github.com/udaken/go-ccusage/internal/pricing"
	"github.com/udaken/go-ccusage/internal/types"
)

// SharedFlags captures the command-line options common to most subcommands.
type SharedFlags struct {
	Since     string
	Until     string
	JSON      bool
	Mode      string
	Offline   bool
	Timezone  string
	Locale    string
	Order     string
	Breakdown bool
	Compact   bool
}

// AttachShared registers the shared flags on a cobra command. includeOrder controls
// whether --order is added (session omits it).
func AttachShared(cmd *cobra.Command, f *SharedFlags, includeOrder bool, offlineDefault bool) {
	cmd.Flags().StringVarP(&f.Since, "since", "s", "", "Filter from date (YYYYMMDD)")
	cmd.Flags().StringVarP(&f.Until, "until", "u", "", "Filter until date (YYYYMMDD)")
	cmd.Flags().BoolVarP(&f.JSON, "json", "j", false, "Output as JSON")
	cmd.Flags().StringVarP(&f.Mode, "mode", "m", "auto", "Cost calculation mode: auto|calculate|display")
	cmd.Flags().BoolVarP(&f.Offline, "offline", "O", offlineDefault, "Use cached pricing data (no network)")
	cmd.Flags().StringVarP(&f.Timezone, "timezone", "z", "", "IANA timezone (default: system)")
	cmd.Flags().StringVarP(&f.Locale, "locale", "l", dateutil.DefaultLocale, "Locale for date formatting")
	cmd.Flags().BoolVarP(&f.Breakdown, "breakdown", "b", false, "Show per-model cost breakdown")
	cmd.Flags().BoolVar(&f.Compact, "compact", false, "Force compact table")
	if includeOrder {
		cmd.Flags().StringVarP(&f.Order, "order", "o", "asc", "Sort order: asc|desc")
	} else {
		f.Order = "desc" // natural default for session (latest activity first)
	}
}

var dateFilter = regexp.MustCompile(`^\d{8}$`)

// Validate checks shared flag values.
func (f *SharedFlags) Validate() error {
	if f.Since != "" && !dateFilter.MatchString(f.Since) {
		return fmt.Errorf("--since must be YYYYMMDD")
	}
	if f.Until != "" && !dateFilter.MatchString(f.Until) {
		return fmt.Errorf("--until must be YYYYMMDD")
	}
	switch f.Mode {
	case "auto", "calculate", "display":
	default:
		return fmt.Errorf("--mode must be auto|calculate|display")
	}
	switch f.Order {
	case "asc", "desc":
	default:
		return fmt.Errorf("--order must be asc|desc")
	}
	return nil
}

// BuildLoaderOptions converts flags into loader options.
func (f *SharedFlags) BuildLoaderOptions(project string) (loader.Options, *time.Location, error) {
	loc, err := dateutil.LoadLocation(f.Timezone)
	if err != nil {
		return loader.Options{}, nil, err
	}
	var pf pricing.Fetcher
	switch types.CostMode(f.Mode) {
	case types.CostModeDisplay:
		pf = pricing.NewNoop()
	default:
		pf = pricing.New(f.Offline)
	}
	return loader.Options{
		Since:         f.Since,
		Until:         f.Until,
		Mode:          types.CostMode(f.Mode),
		Offline:       f.Offline,
		ProjectFilter: project,
		Pricing:       pf,
		Timezone:      loc,
	}, loc, nil
}

// SortType returns the parsed SortOrder.
func (f *SharedFlags) SortType() types.SortOrder {
	if f.Order == "desc" {
		return types.SortDesc
	}
	return types.SortAsc
}
