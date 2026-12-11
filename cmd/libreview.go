package cmd

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/blutz1982/go-nsexporter-libreview/pkg/libreview"
	"github.com/blutz1982/go-nsexporter-libreview/pkg/nightscout"
	"github.com/blutz1982/go-nsexporter-libreview/pkg/transform"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

func newLibreCommand(ctx context.Context) *cobra.Command {

	const (
		frequencyDeflectionPercent int = 30
	)

	var (
		minInterval       string
		dryRun            bool
		avgScanFrequency  int
		setDevice         bool
		lastTimestampFile string
		measurements      []string
		token             string
		newSensorSerial   string
	)

	cmd := &cobra.Command{
		Use:           "libreview",
		Short:         "export data to libreview",
		PreRun:        preRun(),
		PostRun:       postRun(),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {

			minIntervalDuration, err := parseImportOptions(avgScanFrequency, minInterval)
			if err != nil {
				return err
			}

			dateFrom, dateTo, err := settings.DateRange()
			if err != nil {
				return err
			}

			ns, err := getNightscoutClient(ctx)
			if err != nil {
				return err
			}

			nsInsulinEntries, err := ns.Treatments().List(ctx, nightscout.ListOptions{
				Kind:     nightscout.Insulin,
				DateFrom: dateFrom,
				DateTo:   dateTo,
				Count:    settings.NightscoutMaxEnties(),
			})
			if err != nil {
				log.Warn().
					Err(err).
					Msg("Cannot get insulin entries from Nightscout, insulin export will be skipped")
				nsInsulinEntries = &nightscout.Treatments{}
			}

			nsInsulinEntries = filterTreatmentsWithTimestamp(nsInsulinEntries, "insulin")

			var lastTS *time.Time

			if len(lastTimestampFile) > 0 {
				lastTS, err = getLastTS(lastTimestampFile)
				if err != nil {
					return err
				}
			}

			if lastTS != nil {
				nsInsulinEntries = treatmentsAfterCursor(nsInsulinEntries, lastTS)
			}

			log.Info().
				Int("count", nsInsulinEntries.Len()).
				Time("fromDate", dateFrom).
				Time("toDate", dateTo).
				Msg("Get insulin entries from Nightscout")

			var libreInsulinEntries libreview.InsulinEntries

			nsInsulinEntries.Visit(func(t *nightscout.Treatment, _ error) error {
				libreInsulinEntries.Append(transform.NSToLibreInsulinEntry(t))

				log.Debug().
					Time("ts", t.CreatedAt.Local()).
					Float64("insulin", t.Insulin).
					Str("type", transform.LongActingInsulinMap[t.InsulinInjections.IsLongActing()]).
					Msg("Insulin entry")
				return nil
			})

			nsCarbsEntries, err := ns.Treatments().List(ctx, nightscout.ListOptions{
				Kind:     nightscout.Carbs,
				DateFrom: dateFrom,
				DateTo:   dateTo,
				Count:    settings.NightscoutMaxEnties(),
			})
			if err != nil {
				log.Warn().
					Err(err).
					Msg("Cannot get food entries from Nightscout, food export will be skipped")
				nsCarbsEntries = &nightscout.Treatments{}
			}

			nsCarbsEntries = filterTreatmentsWithTimestamp(nsCarbsEntries, "food")

			if lastTS != nil {
				nsCarbsEntries = treatmentsAfterCursor(nsCarbsEntries, lastTS)
			}

			log.Info().
				Int("count", nsCarbsEntries.Len()).
				Time("fromDate", dateFrom).
				Time("toDate", dateTo).
				Msg("Get food entries from Nightscout")

			var libreFoodEntries libreview.FoodEntries

			nsCarbsEntries.Visit(func(t *nightscout.Treatment, err error) error {
				libreFoodEntries.Append(transform.NSToLibreFoodEntry(t))
				log.Debug().
					Time("ts", t.CreatedAt.Local()).
					Float64("carbs", t.Carbs).
					Msg("Food entry")
				return nil
			})

			nsGlucoseEntries, err := ns.Glucose().List(ctx, nightscout.ListOptions{
				DateFrom: dateFrom,
				DateTo:   dateTo,
				Count:    settings.NightscoutMaxEnties(),
				Kind:     nightscout.Sgv,
			})
			if err != nil {
				return err
			}

			if lastTS != nil {
				nsGlucoseEntries = glucoseAfterCursor(nsGlucoseEntries, lastTS)
			}

			nsGlucoseEntries = nsGlucoseEntries.Downsample(nightscout.DownsampleDuration(minIntervalDuration))

			log.Info().
				Int("count", nsGlucoseEntries.Len()).
				Time("fromDate", dateFrom).
				Time("toDate", dateTo).
				Msg("Get scheduled glucose entries from Nightscout")

			var libreScheduledGlucoseEntries libreview.ScheduledContinuousGlucoseEntries
			nsGlucoseEntries.Visit(func(e *nightscout.GlucoseEntry, err error) error {
				libreScheduledGlucoseEntries.Append(transform.NSToLibreScheduledGlucoseEntry(e))
				log.Debug().
					Time("ts", e.Date.Time().Local()).
					Float64("svg", e.Sgv.Float64()).
					Str("direction", e.Direction).
					Msg("Scheduled Glucose entry")
				return nil
			})

			log.Info().
				Int("count", nsGlucoseEntries.Len()).
				Time("fromDate", dateFrom).
				Time("toDate", dateTo).
				Msg("Prepare unscheduled glucose entries")

			min, max := getRangeSpread(avgScanFrequency, frequencyDeflectionPercent)

			var libreUnscheduledGlucoseEntries libreview.UnscheduledContinuousGlucoseEntries

			nsGlucoseEntries.Downsample(func() time.Duration {
				return (time.Minute * time.Duration(rand.Intn(max-min)+min))

			}).Visit(func(e *nightscout.GlucoseEntry, _ error) error {
				libreUnscheduledGlucoseEntries.Append(transform.NSToLibreUnscheduledGlucoseEntry(e))
				return nil
			})

			libreUnscheduledGlucoseEntries.Visit(func(e *libreview.UnscheduledContinuousGlucoseEntry, _ error) error {
				log.Debug().
					Time("ts", e.Timestamp).
					Float64("svg", e.ValueInMgPerDl).
					Str("direction", e.ExtendedProperties.TrendArrow).
					Msg("Unscheduled Glucose entry")
				return nil
			})

			log.Info().
				Strs("measurements", measurements).
				Msg("Measurements to export")

			var libreGenericEntries libreview.GenericEntries
			lastScan, ok := libreUnscheduledGlucoseEntries.Last()
			if ok {
				libreGenericEntries.Append(transform.LibreUnscheduledContinuousGlucoseEntryToSensorStart(lastScan))
			}

			measurementMap := map[string]libreview.MeasuremenModificator{
				"scheduledContinuousGlucose":   libreview.WithScheduledGlucoseEntries(libreScheduledGlucoseEntries),
				"unscheduledContinuousGlucose": libreview.WithUnscheduledGlucoseEntries(libreUnscheduledGlucoseEntries),
				"insulin":                      libreview.WithInsulinEntries(libreInsulinEntries),
				"food":                         libreview.WithFoodEntries(libreFoodEntries),
				"generic":                      libreview.WithGenericEntries(libreGenericEntries),
			}

			measurementCounts := map[string]int{
				"scheduledContinuousGlucose":   len(libreScheduledGlucoseEntries),
				"unscheduledContinuousGlucose": len(libreUnscheduledGlucoseEntries),
				"insulin":                      len(libreInsulinEntries),
				"food":                         len(libreFoodEntries),
				"generic":                      len(libreGenericEntries),
			}

			var modificators []libreview.MeasuremenModificator

			// selectedEntries counts only the measurements the user asked
			// for. Previously a missing glucose series aborted the whole
			// export even when insulin/food were requested and available.
			selectedEntries := 0
			importGeneric := false

			for _, m := range measurements {
				modificator, ok := measurementMap[m]
				if ok {
					modificators = append(modificators, modificator)
					selectedEntries += measurementCounts[m]
				}
				if m == "generic" {
					importGeneric = len(newSensorSerial) > 0 && len(libreGenericEntries) > 0
				}
			}

			if importGeneric && lastScan != nil {
				log.Info().
					Str("serial", newSensorSerial).
					Time("install time", lastScan.Timestamp).
					Msg("Prepare sensor start generic entry")
			}

			if dryRun || selectedEntries == 0 || len(modificators) == 0 {
				log.Info().
					Bool("dry-run", dryRun).
					Msg("Nothing to post")
				return nil
			}

			lvTimeout := settings.LibreviewHTTPTimeout()
			log.Debug().
				Dur("timeout", lvTimeout).
				Msg("LibreView client timeout")

			lv, err := libreview.NewWithConfig(settings.Libreview(), lvTimeout)
			if err != nil {
				return err
			}

			if len(token) == 0 {
				if err := lv.Auth(setDevice); err != nil {
					return err
				}
			} else {
				lv.SetToken(token)
			}

			log.Debug().
				Str("token", maskToken(lv.Token())).
				Msg("use token for libreview")

			resp, err := lv.ImportMeasurements(modificators...)
			if err != nil {
				return err
			}
			if resp == nil {
				return fmt.Errorf("LibreView returned an empty import response")
			}
			if resp.Result.Status != 0 {
				log.Warn().
					Int("status", resp.Result.Status).
					Str("reason", resp.Reason).
					Msg("LibreView returned a non-zero result status")
			}

			countsReported := resp.Result.MeasurementCounts != nil
			var imported libreview.MeasurementCounts
			if countsReported {
				imported = *resp.Result.MeasurementCounts
			}

			if len(libreGenericEntries) > 0 && importGeneric {
				err := lv.NewSensor(newSensorSerial)
				if err != nil {
					log.Error().
						Err(err).
						Msg("Possible new sensor install failed")
				}
			}

			preparedScheduled := len(libreScheduledGlucoseEntries)
			preparedUnscheduled := len(libreUnscheduledGlucoseEntries)

			log.Info().
				Int("preparedScheduledGlucoseEntries", preparedScheduled).
				Int("preparedUnscheduledGlucoseEntries", preparedUnscheduled).
				Int("libreViewScheduledGlucoseEntries", imported.ScheduledGlucoseCount).
				Int("libreViewUnscheduledGlucoseEntries", imported.UnScheduledGlucoseCount).
				Int("libreViewInsulinEntries", imported.InsulinCount).
				Int("libreViewFoodEntries", imported.FoodCount).
				Int("libreViewTotalEntries", imported.TotalCount).
				Int("libreViewResultStatus", resp.Result.Status).
				Msg("Export measurements response")

			// Some LibreView API versions omit MeasurementCounts entirely.
			// When the field is present but TotalCount is zero while entries
			// were sent, they were most likely rejected (usually due
			// to invalid timestamps).
			if selectedEntries > 0 {
				switch {
				case !countsReported:
					log.Debug().
						Msg("LibreView did not report MeasurementCounts; cannot verify imported entries")
				case imported.TotalCount == 0:
					log.Warn().
						Msg("LibreView reported zero imported entries; data may have been rejected (check timestamps)")
				}
			}

			lastTS = lv.LastImported()
			if lastTS != nil && len(lastTimestampFile) > 0 && !dryRun {
				if !shouldAdvanceLastTimestamp(countsReported, imported) {
					log.Warn().
						Time("ts", *lastTS).
						Msg("LibreView reported no imported entries; timestamp file was not updated")
				} else {
					if err := saveTS(lastTimestampFile, *lastTS); err != nil {
						return err
					}
					log.Info().
						Time("ts", *lastTS).
						Str("timestampFile", lastTimestampFile).
						Msg("Last imported entry timestamp")
				}
			}

			return nil

		},
	}

	fs := cmd.Flags()

	settings.AddListFlags(fs)

	fs.StringVar(&minInterval, "min-interval", "10m10s", "Filter: minimum sample interval (duration)")
	fs.IntVar(&avgScanFrequency, "scan-frequency", 90, "Average scan frequency (minutes). e.g. scan internal min=avg-30%, max=avg+30%")
	fs.BoolVar(&dryRun, "dry-run", false, "Do not post measurement to LibreView")
	fs.BoolVar(&setDevice, "set-device", true, "Set this app as main user device. Necessary if the main device was set by another application (e.g. Librelink)")
	fs.StringVar(&lastTimestampFile, "last-ts-file", "", "Path to last timestamp file (for example ./last.ts )")
	fs.StringSliceVar(&measurements, "measurements", libreview.AllMeasurements, "measurements to upload")
	fs.StringVar(&token, "token", "", "use existing libreview token (beta)")
	fs.StringVar(&newSensorSerial, "install-new-sensor-sn", "", "new sensor serial number")

	err := fs.MarkHidden("token")
	if err != nil {
		panic(err)
	}

	return cmd
}

func saveTS(tsfile string, ts time.Time) error {
	// RFC3339Nano keeps sub-second precision so the next export can use the
	// exact cursor without an artificial gap.
	return os.WriteFile(tsfile, []byte(ts.Format(time.RFC3339Nano)), 0644)
}

func getLastTS(tsfile string) (*time.Time, error) {
	data, err := os.ReadFile(tsfile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	t, err := time.Parse(time.RFC3339, string(data))
	if err != nil {
		return nil, err
	}

	return &t, nil
}

func parseImportOptions(avgScanFrequency int, minInterval string) (time.Duration, error) {
	if avgScanFrequency <= 0 {
		return 0, fmt.Errorf("scan-frequency must be greater than 0, got %d", avgScanFrequency)
	}

	d, err := time.ParseDuration(minInterval)
	if err != nil {
		return 0, fmt.Errorf("invalid min-interval %q: %w", minInterval, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("min-interval must be greater than 0, got %q", minInterval)
	}

	return d, nil
}

func filterTreatmentsWithTimestamp(entries *nightscout.Treatments, kind string) *nightscout.Treatments {
	if entries == nil {
		return &nightscout.Treatments{}
	}

	before := entries.Len()
	filtered := entries.Filter(nightscout.TreatmentHasTimestamp())

	if skipped := before - filtered.Len(); skipped > 0 {
		log.Warn().
			Str("kind", kind).
			Int("count", skipped).
			Msg("Skipping entries without created_at")
	}

	return filtered
}

// treatmentsAfterCursor keeps treatments strictly newer than the export cursor.
// The cursor already points at an imported entry, so no slack is needed; the
// old "+1 minute" guard permanently skipped entries created right after it.
func treatmentsAfterCursor(entries *nightscout.Treatments, lastTS *time.Time) *nightscout.Treatments {
	if lastTS == nil {
		return entries
	}
	return entries.Filter(nightscout.TreatmentOnlyAfter(lastTS.UTC()))
}

// glucoseAfterCursor keeps glucose entries strictly newer than the cursor.
func glucoseAfterCursor(entries *nightscout.GlucoseEntries, lastTS *time.Time) *nightscout.GlucoseEntries {
	if lastTS == nil {
		return entries
	}
	return entries.Filter(nightscout.OnlyAfter(lastTS.UTC()))
}

func maskToken(token string) string {
	if token == "" {
		return ""
	}
	if len(token) <= 8 {
		return "********"
	}
	return token[:8] + "..."
}

// shouldAdvanceLastTimestamp reports whether --last-ts-file may be moved
// forward. When LibreView omits MeasurementCounts we cannot verify the import,
// so keep the previous behaviour and advance. A reported zero total means the
// request was accepted but nothing was stored, so the cursor must not move.
func shouldAdvanceLastTimestamp(countsReported bool, imported libreview.MeasurementCounts) bool {
	return !countsReported || imported.TotalCount > 0
}

func Percent(percent int, all int) float64 {
	return ((float64(all) * float64(percent)) / float64(100))
}

func getRangeSpread(avgVal, percentSpread int) (min, max int) {
	return int(float64(avgVal) - Percent(percentSpread, avgVal)),
		int(float64(avgVal) + Percent(percentSpread, avgVal))
}
