package orlaclient

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManagedKittenCommands(t *testing.T) {
	t.Setenv("ORLA_KITTEN_TOKEN", "test-token")
	for _, tc := range []struct {
		args                       []string
		method, path, body, output string
	}{
		{[]string{"create", "research"}, "POST", "/v1/sprites", `{"name":"research"}`, "research\n"},
		{[]string{"list"}, "GET", "/v1/sprites", `{"sprites":[{"name":"research"}]}`, "research\n"},
		{[]string{"sessions", "research"}, "GET", "/v1/sprites/research/exec", `{"sessions":[{"id":"123","command":"sh"}]}`, "123 sh\n"},
		{[]string{"rm", "research"}, "DELETE", "/v1/sprites/research", "", ""},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/sprites/research/control" {
					http.NotFound(w, r)
					return
				}
				assert.Equal(t, tc.method, r.Method)
				assert.Equal(t, tc.path, r.URL.Path)
				assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
				if r.Method == "POST" {
					w.WriteHeader(http.StatusCreated)
				}
				if r.Method == "DELETE" {
					w.WriteHeader(http.StatusNoContent)
				}
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()

			cmd := NewRootCmd()
			var output bytes.Buffer
			cmd.SetOut(&output)
			cmd.SetArgs(append([]string{"--addr", server.URL, "kitten"}, tc.args...))
			require.NoError(t, cmd.ExecuteContext(t.Context()))
			assert.Equal(t, tc.output, output.String())
		})
	}
}
