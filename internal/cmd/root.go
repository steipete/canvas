package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

var version = "dev"

type rootFlags struct {
	jsonOutput bool
}

func newRootCmd(argv []string) *cobra.Command {
	var flags rootFlags

	cmd := &cobra.Command{
		Use:   "canvas",
		Short: "Canvas: a controllable web + browser workspace for agents",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return validateTargets(cmd, argv, args)
		},
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	cmd.SetArgs(argv)
	cmd.PersistentFlags().BoolVar(&flags.jsonOutput, "json", false, "Output JSON when supported")
	cmd.Version = version
	cmd.SetVersionTemplate("{{.Version}}\n")

	cmd.AddCommand(
		newStartCmd(&flags),
		newServeCmd(&flags),
		newDaemonCmd(),
		newStatusCmd(&flags),
		newStopCmd(&flags),
		newFocusCmd(&flags),
		newDevToolsCmd(&flags),
		newGotoCmd(&flags),
		newEvalCmd(&flags),
		newReloadCmd(&flags),
		newDomCmd(&flags),
		newScreenshotCmd(&flags),
	)

	return cmd
}

// Check explicit values before a restart, RPC or filesystem operation.
func validateTargets(cmd *cobra.Command, argv, args []string) error {
	// pflag consumes a following option as a string. Keep the distinction
	// between a missing value and an explicit path such as --out=-file.png.
	for i := 0; i < len(argv); i++ {
		if argv[i] == "--" {
			break
		}
		option, ok := strings.CutPrefix(argv[i], "--")
		if !ok {
			continue
		}
		name, value, inline := strings.Cut(option, "=")
		f := cmd.Flags().Lookup(name)
		if f == nil || f.Value.Type() != "string" {
			continue
		}
		if !inline {
			i++
			if i == len(argv) || (len(argv[i]) > 1 && argv[i][0] == '-') {
				return fmt.Errorf("--%s requires a value (use --%s=value for a leading dash)", name, name)
			}
			value = argv[i]
		}
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("--%s requires a non-blank value", name)
		}
	}
	if len(args) == 0 {
		return nil
	}
	switch {
	case cmd.Name() == "goto" && strings.TrimSpace(args[0]) == "":
		return errors.New("path or URL must not be blank")
	case cmd.Name() == "dom" || cmd.Parent().Name() == "dom":
		if strings.TrimSpace(args[0]) == "" {
			return errors.New("CSS selector must not be blank")
		}
		if cmd.Name() == "attr" && strings.TrimSpace(args[1]) == "" {
			return errors.New("attribute name must not be blank")
		}
	}
	return nil
}
