package orlaclient

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	sprites "github.com/superfly/sprites-go"
	"golang.org/x/term"
)

func managedKittenCmd(client func() *Client) *cobra.Command {
	var api *sprites.Client
	root := &cobra.Command{
		Use:   "kitten",
		Short: "Run agents in named environments",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			token := os.Getenv("ORLA_KITTEN_TOKEN")
			if token == "" {
				return fmt.Errorf("set ORLA_KITTEN_TOKEN to your Orla access token")
			}
			api = sprites.New(token, sprites.WithBaseURL(client().addr))
			return nil
		},
	}
	root.AddCommand(&cobra.Command{
		Use:   "create NAME",
		Short: "Create a kitten",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			k, err := api.CreateSprite(cmd.Context(), args[0], nil)
			if err == nil {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), k.Name())
			}
			return err
		},
	},
		&cobra.Command{
			Use:   "list",
			Short: "List kittens",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				kittens, err := api.ListAllSprites(cmd.Context(), "")
				for _, k := range kittens {
					if _, err := fmt.Fprintln(cmd.OutOrStdout(), k.Name()); err != nil {
						return err
					}
				}
				return err
			},
		},
		&cobra.Command{
			Use:   "rm NAME",
			Short: "Delete a kitten",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				if err := api.DeleteSprite(cmd.Context(), args[0]); err != nil {
					return err
				}
				_, err := fmt.Fprintf(cmd.ErrOrStderr(), "Deleted kitten %s\n", args[0])
				return err
			},
		})
	var tty bool
	var env []string
	execute := &cobra.Command{
		Use:   "exec NAME -- PROGRAM [ARGS...]",
		Short: "Run a program",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			proc := api.Sprite(args[0]).CommandContext(cmd.Context(), args[1], args[2:]...)
			for _, key := range env {
				val, ok := os.LookupEnv(key)
				if !ok {
					return fmt.Errorf("environment variable %s is unset", key)
				}
				proc.Env = append(proc.Env, key+"="+val)
			}
			return runKittenProgram(cmd, proc, tty)
		},
	}
	execute.Flags().BoolVarP(&tty, "tty", "t", false, "Open an interactive terminal")
	execute.Flags().StringArrayVar(&env, "env", nil, "Pass a local environment variable by name")
	root.AddCommand(execute, &cobra.Command{
		Use:   "sessions NAME",
		Short: "List command sessions",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sessions, err := api.Sprite(args[0]).ListSessions(cmd.Context())
			for _, session := range sessions {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), session.ID, session.Command); err != nil {
					return err
				}
			}
			return err
		},
	},
		&cobra.Command{
			Use:   "attach NAME SESSION",
			Short: "Reconnect to an interactive terminal",
			Args:  cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				return runKittenProgram(cmd, api.Sprite(args[0]).AttachSessionContext(cmd.Context(), args[1]), true)
			},
		},
		&cobra.Command{
			Use:   "checkpoint NAME",
			Short: "Save the filesystem and print the checkpoint ID",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				stream, err := api.Sprite(args[0]).CreateCheckpoint(cmd.Context())
				if err != nil {
					return err
				}
				defer func() { _ = stream.Close() }()
				msg, err := stream.Next()
				if err == nil {
					_, err = fmt.Fprintln(cmd.OutOrStdout(), msg.Data)
				}
				return err
			},
		},
		&cobra.Command{
			Use:   "restore NAME CHECKPOINT",
			Short: "Restore a saved filesystem under the same name",
			Args:  cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				stream, err := api.Sprite(args[0]).RestoreCheckpoint(cmd.Context(), args[1])
				if err != nil {
					return err
				}
				defer func() { _ = stream.Close() }()
				if _, err := stream.Next(); err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.ErrOrStderr(), "Restored kitten %s from checkpoint %s\n", args[0], args[1])
				return err
			},
		})
	return root
}

func runKittenProgram(cmd *cobra.Command, proc *sprites.Cmd, tty bool) error {
	proc.Stdout = cmd.OutOrStdout()
	proc.Stderr = cmd.ErrOrStderr()
	proc.SetTTY(tty)
	if tty {
		proc.Stdin = cmd.InOrStdin()
		if f, ok := proc.Stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
			fd := int(f.Fd())
			state, err := term.MakeRaw(fd)
			if err != nil {
				return err
			}
			defer func() { _ = term.Restore(fd, state) }()
		}
	}
	return proc.Run()
}
