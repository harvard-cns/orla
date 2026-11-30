package kittens_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

func TestReconnectAndRestore(t *testing.T) {
	endpoint := os.Getenv("ORLA_KITTEN_TEST_URL")
	if worker := os.Getenv("ORLA_KITTEN_TEST_WORKER"); endpoint == "" && worker != "" {
		t.Setenv("OPEN_SANDBOX_DOMAIN", worker)
		t.Setenv("ORLA_KITTEN_TOKEN", "key")
		server := httptest.NewServer(testRouter(t))
		t.Cleanup(server.Close)
		endpoint = server.URL
		t.Setenv("ORLA_KITTEN_TEST_URL", endpoint)
	}
	if endpoint == "" {
		t.Skip("set ORLA_KITTEN_TEST_URL to a disposable Orla deployment")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	client := sprites.New(os.Getenv("ORLA_KITTEN_TOKEN"), sprites.WithBaseURL(endpoint))
	if name := os.Getenv("ORLA_KITTEN_TEST_CHILD"); name != "" {
		proc := client.Sprite(name).CommandContext(ctx, "sh", "-c", "echo READY=$$; read word; echo result=$word,pid=$$")
		proc.SetTTY(true)
		proc.Stdin = os.Stdin
		proc.Stdout = os.Stdout
		if err := proc.Run(); err != nil {
			t.Fatal(err)
		}
		return
	}
	name := "test-" + uuid.NewString()
	k, err := client.CreateSprite(ctx, name, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.DeleteSprite(ctx, name); err != nil {
			t.Error(err)
		}
	}()
	if _, err := client.CreateSprite(ctx, name, nil); err == nil {
		t.Fatal("duplicate create succeeded")
	}
	list, err := client.ListAllSprites(ctx, name)
	if err != nil || len(list) != 1 || list[0].Name() != name {
		t.Fatalf("list: %v, %v", list, err)
	}
	info, err := client.GetSprite(ctx, name)
	if err != nil || info.Name() != name {
		t.Fatalf("get sprite: %v, %v", info, err)
	}
	files := k.FilesystemAt("/tmp")
	payload := []byte{0, 255, 10, 1}
	if err := files.WriteFileContext(ctx, "results/data.bin", payload, 0600); err != nil {
		t.Fatal(err)
	}
	contents, err := files.ReadFile("results/data.bin")
	if err != nil || !bytes.Equal(payload, contents) {
		t.Fatalf("binary file round trip: %x, %v", contents, err)
	}
	_, err = files.ReadFile("missing.bin")
	require.ErrorIs(t, err, fs.ErrNotExist)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/v1/sprites/"+name+"/fs/read?path=/tmp/results/data.bin", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+os.Getenv("ORLA_KITTEN_TOKEN"))
	req.Header.Set("Range", "bytes=1-2")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	part, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusPartialContent, resp.StatusCode)
	require.Equal(t, "bytes 1-2/4", resp.Header.Get("Content-Range"))
	require.Equal(t, payload[1:3], part)
	arg := "space and 'quote' and $(echo expanded)"
	echo := k.CommandContext(ctx, "printf", "%s\n", arg)
	if out, err := echo.Output(); err != nil || string(out) != arg+"\n" {
		t.Fatalf("argument changed: %q, %v", out, err)
	}
	var stderr bytes.Buffer
	failure := k.CommandContext(ctx, "sh", "-c", "echo failure >&2; exit 7")
	failure.Stderr = &stderr
	var exit *sprites.ExitError
	if err := failure.Run(); !errors.As(err, &exit) || exit.ExitCode() != 7 || stderr.String() != "failure\n" {
		t.Fatalf("exit or stderr lost: %v %q", err, stderr.String())
	}
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestReconnectAndRestore$")
	child.Env = append(os.Environ(), "ORLA_KITTEN_TEST_CHILD="+name)
	child.Stderr = os.Stderr
	input, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close() }()
	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	pid, ok := strings.CutPrefix(strings.TrimSpace(line), "READY=")
	if !ok {
		t.Fatalf("unexpected shell output %q", line)
	}
	if err = child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	sessions, err := k.ListSessions(ctx)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions %v: %v", sessions, err)
	}
	proc := k.AttachSessionContext(ctx, sessions[0].ID)
	proc.SetTTY(true)
	proc.Stdin = strings.NewReader("hello\n")
	result, err := proc.Output()
	if err != nil || !strings.Contains(string(result), "result=hello,pid="+pid) {
		t.Fatalf("reattach: %q, %v", result, err)
	}
	run := func(script string) string {
		t.Helper()
		out, err := k.CommandContext(ctx, "sh", "-c", script).Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	run("echo original >/tmp/state")
	checkpoint, err := k.CreateCheckpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := checkpoint.Next()
	_ = checkpoint.Close()
	if err != nil {
		t.Fatal(err)
	}
	checkpoints, err := k.ListCheckpoints(ctx, "")
	if err != nil || len(checkpoints) != 1 || checkpoints[0].ID != fmt.Sprint(msg.Data) {
		t.Fatalf("checkpoint list %v, %v", checkpoints, err)
	}
	saved, err := k.GetCheckpoint(ctx, checkpoints[0].ID)
	if err != nil || saved.ID != checkpoints[0].ID || !saved.CreateTime.Equal(checkpoints[0].CreateTime) {
		t.Fatalf("checkpoint details %v: %v", saved, err)
	}
	run("echo changed >/tmp/state")
	restore, err := k.RestoreCheckpoint(ctx, fmt.Sprint(msg.Data))
	if err != nil {
		t.Fatal(err)
	}
	_, err = restore.Next()
	_ = restore.Close()
	if err != nil {
		t.Fatal(err)
	}
	if got := run("cat /tmp/state"); got != "original\n" {
		t.Fatalf("restored contents %q", got)
	}
}
