package orlaclient

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	sandbox "github.com/alibaba/OpenSandbox/sdks/sandbox/go"
	"github.com/spf13/cobra"
)

func newKittenCmd() *cobra.Command {
	config := sandbox.ConnectionConfig{}
	manager := sandbox.NewSandboxManager(config)
	root := &cobra.Command{Use: "kitten", Short: "Run agents in persistent OpenSandbox environments"}
	var image, snapshot string
	create := &cobra.Command{
		Use: "create", Short: "Create a kitten and print its ID", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts := sandbox.SandboxCreateOptions{Image: image, SnapshotID: snapshot, ManualCleanup: true}
			kitten, err := sandbox.CreateSandbox(cmd.Context(), config, opts)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), kitten.ID())
			return err
		},
	}
	create.Flags().StringVar(&image, "image", "", "Container image")
	create.Flags().StringVar(&snapshot, "snapshot", "", "Ready snapshot ID to restore")
	create.MarkFlagsOneRequired("image", "snapshot")
	create.MarkFlagsMutuallyExclusive("image", "snapshot")
	root.AddCommand(create)
	var envNames []string
	execCmd := &cobra.Command{
		Use: "exec ID -- PROGRAM [ARGS...]", Short: "Run a program and stream its output", Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			kitten, err := sandbox.ConnectSandbox(cmd.Context(), config, args[0])
			if err != nil {
				return err
			}
			words := make([]string, 0, len(args)-1)
			for _, arg := range args[1:] {
				words = append(words, "'"+strings.ReplaceAll(arg, "'", "'\"'\"'")+"'")
			}
			env := make(map[string]string, len(envNames))
			for _, name := range envNames {
				value, ok := os.LookupEnv(name)
				if !ok {
					return fmt.Errorf("environment variable %s is unset", name)
				}
				env[name] = value
			}
			req := sandbox.RunCommandRequest{Command: strings.Join(words, " "), Envs: env}
			result, err := kitten.RunCommandWithOpts(cmd.Context(), req, &sandbox.ExecutionHandlers{
				OnStdout: kittenOutput(cmd.OutOrStdout()), OnStderr: kittenOutput(cmd.ErrOrStderr()), SkipAccumulation: true,
			})
			if err != nil {
				return err
			}
			if result.Error != nil {
				return fmt.Errorf("%s: %s", result.Error.Name, result.Error.Value)
			}
			return nil
		},
	}
	execCmd.Flags().StringArrayVar(&envNames, "env", nil, "Pass a local environment variable by name (repeatable)")
	root.AddCommand(execCmd)
	root.AddCommand(&cobra.Command{
		Use: "list", Short: "List sandbox IDs and states on the configured server", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			for page := 1; ; page++ {
				list, err := manager.ListSandboxInfos(cmd.Context(), sandbox.ListOptions{Page: page})
				if err != nil {
					return err
				}
				for _, item := range list.Items {
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", item.ID, item.Status.State); err != nil {
						return err
					}
				}
				if !list.Pagination.HasNextPage {
					return nil
				}
			}
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "checkpoint ID", Short: "Request a filesystem snapshot and print its ID", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := manager.CreateSnapshot(cmd.Context(), args[0], sandbox.CreateSnapshotRequest{})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), info.ID)
			return err
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "checkpoint-status SNAPSHOT", Short: "Show the snapshot state", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := manager.GetSnapshot(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), info.Status.State, info.Status.Message)
			return err
		},
	})
	for _, action := range []struct {
		use, short string
		run        func(context.Context, string) error
	}{
		{"pause ID", "Pause a kitten", manager.PauseSandbox},
		{"resume ID", "Resume a kitten", manager.ResumeSandbox},
		{"rm-checkpoint SNAPSHOT", "Delete a filesystem snapshot", manager.DeleteSnapshot},
		{"rm ID", "Delete a kitten", manager.KillSandbox},
	} {
		root.AddCommand(&cobra.Command{Use: action.use, Short: action.short, Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error { return action.run(cmd.Context(), args[0]) },
		})
	}
	return root
}

func kittenOutput(w io.Writer) func(sandbox.OutputMessage) error {
	return func(message sandbox.OutputMessage) error {
		_, err := fmt.Fprintln(w, strings.TrimSuffix(message.Text, "\n"))
		return err
	}
}
