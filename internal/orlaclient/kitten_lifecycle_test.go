package orlaclient

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestWorkerKittenCheckpoint(t *testing.T) {
	worker := os.Getenv("ORLA_KITTEN_TEST_WORKER")
	if worker == "" {
		t.Skip("requires a disposable OpenSandbox worker")
	}
	t.Setenv("ORLA_KITTEN_TOKEN", "")
	t.Setenv("OPEN_SANDBOX_DOMAIN", worker)
	t.Setenv("AGENT_RESULT", "notes from today's run")

	run := func(args ...string) (string, error) {
		cmd := NewRootCmd()
		var output bytes.Buffer
		cmd.SetOut(&output)
		cmd.SetArgs(append([]string{"kitten"}, args...))
		err := cmd.Execute()
		return strings.TrimSpace(output.String()), err
	}
	mustRun := func(args ...string) string {
		t.Helper()
		out, err := run(args...)
		require.NoError(t, err)
		return out
	}
	name := "test-" + uuid.NewString()
	id := mustRun("create", name)
	defer mustRun("rm", id)
	_, err := run("create", name)
	require.ErrorContains(t, err, "already exists")
	mustRun("exec", "--env", "AGENT_RESULT", name, "--", "sh", "-c", `printf '%s' "$AGENT_RESULT" > /tmp/result`)
	snap := mustRun("checkpoint", name)
	defer mustRun("rm-checkpoint", snap)
	require.Eventually(t, func() bool {
		status, err := run("checkpoint-status", snap)
		return err == nil && strings.HasPrefix(strings.ToLower(status), "ready")
	}, time.Minute, time.Second)
	mustRun("exec", id, "--", "sh", "-c", "echo changed > /tmp/result")
	restored := mustRun("create", "--snapshot", snap)
	defer mustRun("rm", restored)
	require.Equal(t, "notes from today's run", mustRun("exec", restored, "--", "cat", "/tmp/result"))
	require.Equal(t, "changed", mustRun("exec", name, "--", "cat", "/tmp/result"))
}
