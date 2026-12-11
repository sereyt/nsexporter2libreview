package cmd

import (
	"context"
	"fmt"
	"reflect"
	"strconv"

	"github.com/blutz1982/go-nsexporter-libreview/pkg/env"
	"github.com/gookit/config/v2"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
)

func newConfigCommand(ctx context.Context) *cobra.Command {

	cmd := &cobra.Command{
		Use:           "config",
		PreRun:        preRun(),
		PostRun:       postRun(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	cmd.AddCommand(
		newConfigSet(ctx),
		newPrintConfigCommand(ctx),
		newDefaultConfigCommand(ctx),
	)

	return cmd
}

func newPrintConfigCommand(_ context.Context) *cobra.Command {

	cmd := &cobra.Command{
		Use:           "print",
		Short:         "print config",
		PreRun:        preRun(),
		PostRun:       postRun(),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {

			if err := settings.LoadConfig(); err != nil {
				return err
			}

			return settings.DumpConfig(cmd.OutOrStdout())
		},
	}

	return cmd
}

func newDefaultConfigCommand(_ context.Context) *cobra.Command {

	cmd := &cobra.Command{
		Use:           "default",
		Short:         "generate default config",
		PreRun:        preRun(),
		PostRun:       postRun(),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {

			if err := settings.LoadDefaultConfig(); err != nil {
				return err
			}

			return settings.SaveConfig()
		},
	}

	return cmd
}

func newConfigSet(_ context.Context) *cobra.Command {

	cmd := &cobra.Command{
		Use:           "set [KEY] [VALUE]",
		Short:         "set config key",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {

			key := args[0]
			value := args[1]

			cfg := env.NewConfig()

			if err := cfg.LoadFiles(settings.ConfigPath); err != nil {
				return err
			}

			t, err := defaultTypeOf(key)
			if err != nil {
				return err
			}

			switch t.Kind() {
			case reflect.Uint64:
				val, err := strconv.Atoi(value)
				if err != nil {
					return errors.Wrap(err, "can't convert value to int")
				}
				err = cfg.Set(key, val)
				if err != nil {
					return err
				}

			default:
				err := cfg.Set(key, value)
				if err != nil {
					return err
				}

			}

			fmt.Printf("key: %s\nvalue: %s\nOK\n", key, value)

			return env.SaveConfigFile(cfg, settings.ConfigPath)
		},
	}

	return cmd
}

func defaultTypeOf(key string) (reflect.Type, error) {

	cfg := env.NewConfig()
	if err := cfg.LoadStrings(config.Yaml, env.DefaultConfigYaml); err != nil {
		return nil, err
	}

	value, ok := cfg.GetValue(key)
	if !ok {
		return nil, errors.Errorf("bad key %s", key)
	}
	return reflect.TypeOf(value), nil
}
