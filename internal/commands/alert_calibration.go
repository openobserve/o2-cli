package commands

import (
	"context"
	"errors"
	"fmt"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/spf13/cobra"
)

var _ = registerCommand("alert", newAlertCalibrationCmd)

func newAlertCalibrationCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "calibration",
		Short: "Show and change the organization's alert calibration config (Enterprise)",
		Long:  longAlertCalibration,
	}
	cmd.AddCommand(newAlertCalibrationGetCmd(), newAlertCalibrationSetCmd())
	return cmd
}

func newAlertCalibrationGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get",
		Short:   "Show the alert calibration config",
		Example: "  o2 alert calibration get -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runAlertCalibrationGet() },
	}
}

func newAlertCalibrationSetCmd() *cobra.Command {
	var enabled bool
	var frequency, window int64
	var yes bool
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Change the alert calibration config; fields not given keep their values",
		Example: `  o2 alert calibration set --frequency-minutes 720 --yes
  o2 alert calibration set --enabled=false --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAlertCalibrationSet(cmd, enabled, frequency, window, yes)
		},
	}
	cmd.Flags().BoolVar(&enabled, "enabled", true, "run alert calibration for the organization")
	cmd.Flags().Int64Var(&frequency, "frequency-minutes", 0, "how often a run starts, 60 to 43200 minutes")
	cmd.Flags().Int64Var(&window, "window-minutes", 0, "how much alert history a run reads, 1 to 129600 minutes")
	addYesFlag(cmd, &yes, "changing the alert calibration of the whole organization")
	return cmd
}

func runAlertCalibrationGet() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	got, err := s.client.GetAlertCalibrationConfig(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "read the alert calibration config")
	}
	if printed, err := printAPIObject(got); printed || err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "Enabled:           %t\nFrequency minutes: %d\nWindow minutes:    %d\n", got.Enabled, got.FrequencyMinutes, got.WindowMinutes)
	return nil
}

func runAlertCalibrationSet(cmd *cobra.Command, enabled bool, frequency, window int64, yes bool) error {
	setEnabled, setFrequency, setWindow := cmd.Flags().Changed("enabled"), cmd.Flags().Changed("frequency-minutes"), cmd.Flags().Changed("window-minutes")
	if !setEnabled && !setFrequency && !setWindow {
		return errors.New("give --enabled, --frequency-minutes or --window-minutes")
	}
	if setFrequency && (frequency < 60 || frequency > 43200) {
		return fmt.Errorf("--frequency-minutes must be 60 to 43200, got %d", frequency)
	}
	if setWindow && (window < 1 || window > 129600) {
		return fmt.Errorf("--window-minutes must be 1 to 129600, got %d", window)
	}
	if err := requireYes(yes, "alert calibration settings apply to the whole organization"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	// The PUT writes every field, so the ones not given are read first and sent back unchanged.
	cfg, err := s.client.GetAlertCalibrationConfig(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "read the alert calibration config")
	}
	if setEnabled {
		cfg.Enabled = enabled
	}
	if setFrequency {
		cfg.FrequencyMinutes = frequency
	}
	if setWindow {
		cfg.WindowMinutes = window
	}
	if err := s.client.PutAlertCalibrationConfig(ctx, s.org, *cfg); err != nil {
		return enterpriseFail(err, "write the alert calibration config")
	}
	output.PrintSuccess(fmt.Sprintf("Alert calibration: enabled=%t frequency=%dm window=%dm", cfg.Enabled, cfg.FrequencyMinutes, cfg.WindowMinutes))
	return nil
}
