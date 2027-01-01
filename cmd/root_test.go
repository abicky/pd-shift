package cmd

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func Test_Execute(t *testing.T) {
	for _, env := range os.Environ() {
		if strings.HasPrefix(env, "PD_SHIFT_") {
			key, _, _ := strings.Cut(env, "=")
			t.Setenv(key, "")
		}
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())

	tests := []struct {
		name      string
		args      []string
		errPrefix string
	}{
		{
			name:      "help",
			args:      []string{"help"},
			errPrefix: "",
		},
		{
			name:      "completion",
			args:      []string{"completion"},
			errPrefix: "",
		},
		{
			name:      "completion bash",
			args:      []string{"completion", "bash"},
			errPrefix: "",
		},
		{
			name:      "__test__",
			args:      []string{"__test__"},
			errPrefix: "required flag(s) \"api-key\"",
		},
	}

	origOut := rootCmd.OutOrStdout()
	origErr := rootCmd.ErrOrStderr()
	rootCmd.SetOut(io.Discard)
	rootCmd.SetErr(io.Discard)
	testCommand := &cobra.Command{
		Use: "__test__",
		Run: func(_ *cobra.Command, _ []string) {},
	}
	rootCmd.AddCommand(testCommand)

	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(origOut)
		rootCmd.SetErr(origErr)
		rootCmd.RemoveCommand(testCommand)
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootCmd.SetArgs(tt.args)
			t.Cleanup(func() {
				rootCmd.MarkPersistentFlagRequired("api-key")
			})

			err := rootCmd.Execute()
			if tt.errPrefix == "" {
				if err != nil {
					t.Errorf("Execute() = %v; want nil", err)
				}
				return
			}
			if err == nil || !strings.HasPrefix(err.Error(), tt.errPrefix) {
				t.Errorf("Execute() = %v; want error starting with %q", err, tt.errPrefix)
			}
		})
	}
}

func Test_readConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())

	t.Run("missing default file", func(t *testing.T) {
		if err := readConfig(viper.New()); err != nil {
			t.Errorf("readConfig() = %v; want nil", err)
		}
	})

	t.Run("missing explicit file", func(t *testing.T) {
		v := viper.New()
		v.Set("config", filepath.Join(home, "missing.yaml"))
		if err := readConfig(v); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("readConfig() = %v; want a missing file error", err)
		}
	})

	t.Run("malformed default file", func(t *testing.T) {
		dir := filepath.Join(home, toolName)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "config.yaml")
		if err := os.WriteFile(path, []byte("count: ["), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := readConfig(viper.New()); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("readConfig() = %v; want an error identifying %q", err, path)
		}
	})
}

func Test_bindPFlags(t *testing.T) {
	tests := []struct {
		name   string
		value  any
		env    string
		config string
		args   []string
		want   []string
	}{
		{
			name:  "invalid string",
			value: `"unclosed`,
		},
		{
			name:  "invalid list",
			value: []string{"primary", `"unclosed`},
		},
		{
			name:  "configured list",
			value: []string{"primary", "backup"},
			want:  []string{"primary", "backup"},
		},
		{
			name: "environment variable",
			env:  "primary,backup",
			want: []string{"primary", "backup"},
		},
		{
			name:   "config file",
			config: "count:\n  schedule-ids: [primary, backup]\n",
			want:   []string{"primary", "backup"},
		},
		{
			name:  "command line takes precedence",
			value: `"unclosed`,
			args:  []string{"--schedule-ids=primary"},
			want:  []string{"primary"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := viper.New()
			v.SetEnvPrefix(toolName)
			v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
			v.AutomaticEnv()
			// Viper ignores empty variables, so this also isolates the other cases from the environment.
			t.Setenv("PD_SHIFT_COUNT_SCHEDULE_IDS", tt.env)
			if tt.value != nil {
				v.Set("count.schedule-ids", tt.value)
			}
			if tt.config != "" {
				path := filepath.Join(t.TempDir(), "config.yaml")
				if err := os.WriteFile(path, []byte(tt.config), 0o600); err != nil {
					t.Fatal(err)
				}
				v.SetConfigFile(path)
				if err := v.ReadInConfig(); err != nil {
					t.Fatal(err)
				}
			}

			root := &cobra.Command{Use: toolName}
			cmd := &cobra.Command{Use: "count"}
			root.AddCommand(cmd)
			t.Cleanup(func() { delete(vipers, cmd) })
			ids := cmd.Flags().StringSlice("schedule-ids", nil, "")
			if err := cmd.MarkFlagRequired("schedule-ids"); err != nil {
				t.Fatal(err)
			}
			if err := cmd.ParseFlags(tt.args); err != nil {
				t.Fatal(err)
			}

			err := bindPFlags(v, root)
			if tt.want == nil {
				if err == nil || !strings.Contains(err.Error(), "schedule-ids") {
					t.Errorf("bindPFlags() = %v; want a schedule-ids error", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.ValidateRequiredFlags(); err != nil {
				t.Errorf("ValidateRequiredFlags() = %v; want nil", err)
			}
			if !slices.Equal(*ids, tt.want) {
				t.Errorf("schedule-ids = %q; want %q", *ids, tt.want)
			}
		})
	}
}
