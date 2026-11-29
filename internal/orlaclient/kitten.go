package orlaclient

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/google/uuid"
	"strings"

	sandbox "github.com/alibaba/OpenSandbox/sdks/sandbox/go"
	"github.com/spf13/cobra"
)

const kittenNameKey = "orla-kitten-name"

var kittenNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

func resolveKitten(ctx context.Context, manager *sandbox.SandboxManager, ref string) (string, error) {
	if _, err := uuid.Parse(ref); err == nil {
		return ref, nil
	}
	matches, err := manager.ListSandboxInfos(ctx, sandbox.ListOptions{Metadata: map[string]string{kittenNameKey: ref}, PageSize: 2})
	if err != nil {
		return "", err
	}
	switch len(matches.Items) {
	case 0:
		return "", nil
	case 1:
		return matches.Items[0].ID, nil
	default:
		return "", fmt.Errorf("multiple kittens named %q; select an ID from kitten list", ref)
	}
}

func kittenID(cmd *cobra.Command, manager *sandbox.SandboxManager, ref string) (string, error) {
	id, err := resolveKitten(cmd.Context(), manager, ref)
	if err == nil && id == "" {
		return "", fmt.Errorf("unknown kitten %q", ref)
	}
	return id, err
}

func newKittenCmd() *cobra.Command {
	config := sandbox.ConnectionConfig{}
	manager := sandbox.NewSandboxManager(config)
	root := &cobra.Command{Use: "kitten", Short: "Run agents in persistent OpenSandbox environments"}
	var image, snapshot string
	create := &cobra.Command{
		Use: "create [NAME]", Short: "Create a kitten and print its ID", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := sandbox.SandboxCreateOptions{Image: image, SnapshotID: snapshot, ManualCleanup: true}
			if image == "" && snapshot == "" {
				opts.Image = "python:3.12-slim"
			}
			if len(args) == 1 {
				name := args[0]
				if !kittenNamePattern.MatchString(name) {
					return fmt.Errorf("use a name of up to 63 lowercase letters, digits, or hyphens starting with a letter")
				}
				if _, err := uuid.Parse(name); err == nil {
					return fmt.Errorf("choose a name other than a sandbox ID")
				}
				id, err := resolveKitten(cmd.Context(), manager, name)
				if err != nil {
					return err
				}
				if id != "" {
					return fmt.Errorf("kitten %q already exists", name)
				}
				opts.Metadata = map[string]string{kittenNameKey: name}
			}
			kitten, err := sandbox.CreateSandbox(cmd.Context(), config, opts)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), kitten.ID())
			return err
		},
	}
	create.Flags().StringVar(&image, "image", "", "Container image (default python:3.12-slim)")
	create.Flags().StringVar(&snapshot, "snapshot", "", "Ready snapshot ID to restore")

	create.MarkFlagsMutuallyExclusive("image", "snapshot")
	root.AddCommand(create)
	var envNames []string
	execCmd := &cobra.Command{
		Use: "exec NAME|ID -- PROGRAM [ARGS...]", Short: "Run a program and stream its output", Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := kittenID(cmd, manager, args[0])
			if err != nil {
				return err
			}
			kitten, err := sandbox.ConnectSandbox(cmd.Context(), config, id)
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
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", item.ID, item.Status.State, item.Metadata[kittenNameKey]); err != nil {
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
		Use: "checkpoint NAME|ID", Short: "Request a filesystem snapshot and print its ID", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := kittenID(cmd, manager, args[0])
			if err != nil {
				return err
			}
			info, err := manager.CreateSnapshot(cmd.Context(), id, sandbox.CreateSnapshotRequest{})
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
	root.AddCommand(&cobra.Command{
		Use: "rm-checkpoint SNAPSHOT", Short: "Delete a filesystem snapshot", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return manager.DeleteSnapshot(cmd.Context(), args[0]) },
	})
	for _, action := range []struct {
		use, short string
		run        func(context.Context, string) error
	}{
		{"pause NAME|ID", "Pause a kitten", manager.PauseSandbox},
		{"resume NAME|ID", "Resume a kitten", manager.ResumeSandbox},
		{"rm NAME|ID", "Delete a kitten", manager.KillSandbox},
	} {
		root.AddCommand(&cobra.Command{Use: action.use, Short: action.short, Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				id, err := kittenID(cmd, manager, args[0])
				if err != nil {
					return err
				}
				return action.run(cmd.Context(), id)
			},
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
