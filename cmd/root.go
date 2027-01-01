package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

const (
	toolName       = "pd-shift"
	defaultVersion = "dev"
)

// These variables should be overwritten by -ldflags
var (
	version  = defaultVersion
	revision string
)

var vipers = make(map[*cobra.Command]*viper.Viper)

var (
	defaultCommandGroup = &cobra.Group{
		ID:    "default",
		Title: "Commands:",
	}
	auxiliaryCommandGroup = &cobra.Group{
		ID:    "auxiliary",
		Title: "Auxiliary Commands:",
	}
)

var rootCmd = &cobra.Command{
	Use:     toolName,
	Short:   "A CLI tool for managing PagerDuty on-call shifts",
	Long:    "A CLI tool for managing PagerDuty on-call shifts",
	Version: version,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Workaround for https://github.com/spf13/cobra/issues/1918
		for c := cmd; c != nil; c = c.Parent() {
			if c.GroupID == auxiliaryCommandGroup.ID {
				c.Root().PersistentFlags().Lookup("api-key").Annotations[cobra.BashCompOneRequiredFlag] = []string{"false"}
				break
			}
		}
		return nil
	},
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	if version == defaultVersion {
		if bi, ok := debug.ReadBuildInfo(); ok {
			version = strings.TrimPrefix(bi.Main.Version, "v")
			rootCmd.Version = version
		}
	}
	if revision != "" {
		rootCmd.SetVersionTemplate(fmt.Sprintf(
			`{{with .Name}}{{printf "%%s " .}}{{end}}{{printf "version %%s" .Version}} (revision %s)
`, revision))
	}

	rootCmd.AddGroup(defaultCommandGroup, auxiliaryCommandGroup)
	rootCmd.SetHelpCommandGroupID(auxiliaryCommandGroup.ID)
	rootCmd.SetCompletionCommandGroupID(auxiliaryCommandGroup.ID)

	rootCmd.PersistentFlags().String("config", "", "Path to config file")
	rootCmd.PersistentFlags().String("api-key", "", "PagerDuty API key")
	cobra.CheckErr(rootCmd.MarkPersistentFlagRequired("api-key"))
}

func initConfig() {
	v := viper.GetViper()

	// Allow using "PD_SHIFT_SOME_FLAG" environment variable for "some-flag" flag
	// and "PD_SHIFT_SOME_NESTED_FLAG" environment variable for "some.nested-flag" flag
	v.SetEnvPrefix(toolName)
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()

	// Bind persistent flags to reflect the config flag
	cobra.CheckErr(v.BindPFlags(rootCmd.PersistentFlags()))
	cobra.CheckErr(readConfig(v))
	cobra.CheckErr(bindPFlags(v, rootCmd))
}

func readConfig(v *viper.Viper) error {
	if cfgFile := v.GetString("config"); cfgFile != "" {
		v.SetConfigFile(cfgFile)
		return v.ReadInConfig()
	}

	v.SetConfigName("config")

	// Add config paths according to https://specifications.freedesktop.org/basedir-spec/0.8/
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		configHome = filepath.Join(home, ".config")
	}
	v.AddConfigPath(filepath.Join(configHome, toolName))

	configDirs := os.Getenv("XDG_CONFIG_DIRS")
	if configDirs == "" {
		configDirs = "/etc/xdg"
	}
	for dir := range strings.SplitSeq(configDirs, ":") {
		v.AddConfigPath(filepath.Join(dir, toolName))
	}

	if err := v.ReadInConfig(); err != nil {
		if _, ok := errors.AsType[viper.ConfigFileNotFoundError](err); ok {
			return nil
		}
		return fmt.Errorf("read config %q: %w", v.ConfigFileUsed(), err)
	}
	return nil
}

func bindPFlags(v *viper.Viper, cmd *cobra.Command) error {
	flags := cmd.Flags()
	if err := v.BindPFlags(flags); err != nil {
		return err
	}
	for _, c := range cmd.Commands() {
		name := c.Name()
		// Set the default value to prevent Viper.Sub from returning nil
		v.SetDefault(name, make(map[string]any))
		subv := v.Sub(name)
		if err := bindPFlags(subv, c); err != nil {
			return err
		}
		vipers[c] = subv
	}

	// Workaround for MarkFlagRequired
	// cf. https://github.com/spf13/viper/issues/397#issuecomment-544272457
	var setErr error
	flags.VisitAll(func(f *pflag.Flag) {
		if setErr != nil || f.Changed || !v.IsSet(f.Name) {
			return
		}

		if value := v.GetString(f.Name); value != "" {
			setErr = flags.Set(f.Name, value)
		} else if value := v.GetStringSlice(f.Name); len(value) > 0 {
			setErr = flags.Set(f.Name, strings.Join(value, ","))
		}
	})

	return setErr
}
