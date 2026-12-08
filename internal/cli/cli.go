// Package cli wires the hints run and its config options into Cobra and
// Carapace. It is the only place that parses command-line arguments.
package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/carapace-sh/carapace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/bogorad/hints-golang-wayland/internal/config"
)

var runExit int

// Execute builds and runs the command tree, returning the process exit code:
// 0 click/help, 1 cancel, 2 error or usage error.
func Execute() int {
	runExit = 0
	root := newRootCmd()
	if err := root.Execute(); err != nil {
		return 2
	}
	return runExit
}

func defaultConfigPath() string {
	p, err := config.Path()
	if err != nil {
		return ""
	}
	return p
}

// loadEffective resolves defaults < config file < flags.
func loadEffective(cmd *cobra.Command) (config.Config, error) {
	path, err := cmd.Flags().GetString("config")
	if err != nil {
		return config.Config{}, err
	}
	// The default path may be absent (defaults apply). A path the user named
	// with --config must exist: a typo must not silently mean "defaults".
	if cmd.Flags().Changed("config") {
		if _, err := os.Stat(path); err != nil {
			return config.Config{}, fmt.Errorf("--config %s: %w", path, err)
		}
	}
	cfg, err := config.LoadPath(path)
	if err != nil {
		return config.Config{}, err
	}
	for _, o := range config.Options {
		f := cmd.Flags().Lookup(o.Flag)
		if f == nil || !f.Changed {
			continue
		}
		if err := o.Set(&cfg, f.Value.String()); err != nil {
			return config.Config{}, err
		}
	}
	rules, err := cmd.Flags().GetStringArray(config.AppRuleFlag)
	if err != nil {
		return config.Config{}, err
	}
	for _, spec := range rules {
		if err := config.ApplyAppRule(&cfg, spec); err != nil {
			return config.Config{}, err
		}
	}
	return cfg, nil
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:          "hints-golang-wayland",
		Short:        "Show key hints over the focused Sway window and click one",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadEffective(cmd)
			if err != nil {
				return err
			}
			runExit = runHints(cfg)
			return nil
		},
	}

	fs := root.PersistentFlags()
	fs.StringP("config", "c", defaultConfigPath(),
		"Config file path (flag only, not a config-file key)")

	// Register one flag per option table entry so the two never diverge.
	for _, o := range config.Options {
		usage := fmt.Sprintf("%s (JSON: %s)", o.Help, o.JSONKey)
		switch o.Kind {
		case config.KindBool:
			fs.Bool(o.Flag, o.Default == "true", usage)
		case config.KindNumber:
			def, _ := strconv.ParseFloat(o.Default, 64)
			fs.Float64(o.Flag, def, usage)
		default:
			fs.String(o.Flag, o.Default, usage)
		}
	}
	fs.StringArray(config.AppRuleFlag, nil,
		`Per-app rules as APP_ID={...}, same object as one "apps" entry; repeatable, overrides the file per field (JSON: apps)`)

	root.AddCommand(newCheckConfigCmd())

	cp := carapace.Gen(root)
	root.AddCommand(newCompletionCmd(root, cp))

	return root
}

func newCheckConfigCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check-config",
		Short: "Validate the config and print the effective merged config as JSON",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadEffective(cmd)
			if err != nil {
				return err
			}
			b, err := cfg.JSON()
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), string(b))
			return nil
		},
	}
}

func newCompletionCmd(root *cobra.Command, cp *carapace.Carapace) *cobra.Command {
	return &cobra.Command{
		Use:   "completion [bash|zsh|fish]",
		Short: "Generate a shell completion script (Carapace)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			snippet, err := cp.Snippet(args[0])
			if err != nil {
				return fmt.Errorf("completion: unsupported shell %q", args[0])
			}
			var b strings.Builder
			fmt.Fprintf(&b, "# %s completion for %s\n# options:", root.Name(), args[0])
			root.PersistentFlags().VisitAll(func(f *pflag.Flag) {
				b.WriteString(" --" + f.Name)
			})
			b.WriteString("\n")
			b.WriteString(snippet)
			fmt.Fprint(cmd.OutOrStdout(), b.String())
			return nil
		},
	}
}
