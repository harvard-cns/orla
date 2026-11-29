package kittens

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	sb "github.com/alibaba/OpenSandbox/sdks/sandbox/go"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	sprites "github.com/superfly/sprites-go"
)

func (s *server) exec(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	ctx := r.Context()
	id, err := s.sandboxID(ctx, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !websocket.IsWebSocketUpgrade(r) {
		rows, err := s.db.Query(ctx, "SELECT id,program,tty,created_at FROM kitten_sessions WHERE kitten=$1 ORDER BY created_at", name)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		defer rows.Close()
		list := []sprites.Session{}
		for rows.Next() {
			var v sprites.Session
			if err = rows.Scan(&v.ID, &v.Command, &v.TTY, &v.Created); err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			list = append(list, v)
		}
		if err = rows.Err(); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sessions": list})
		return
	}
	kitten, err := sb.ConnectSandbox(ctx, s.config, id)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	ep, err := kitten.GetEndpoint(ctx, sb.DefaultExecdPort)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	base := s.config.RewriteEndpointURL(s.config.GetProtocol() + "://" + ep.Endpoint)
	headers := http.Header{}
	for k, v := range ep.Headers {
		headers.Set(k, v)
	}
	q := r.URL.Query()
	sid := chi.URLParam(r, "session")
	if sid == "" {
		sid = q.Get("id")
	}
	tty := q.Get("tty") == "true"
	attach := sid != ""
	if attach {
		err = s.db.QueryRow(ctx, "SELECT tty FROM kitten_sessions WHERE kitten=$1 AND id=$2", name, sid).Scan(&tty)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	} else {
		argv := q["cmd"]
		if len(argv) == 0 {
			http.Error(w, "missing command", http.StatusBadRequest)
			return
		}
		words := slices.Concat([]string{"env", "--"}, q["env"], argv)
		for i, a := range words {
			words[i] = "'" + strings.ReplaceAll(a, "'", "'\"'\"'") + "'"
		}
		if !tty {
			if q.Get("stdin") == "true" {
				http.Error(w, "use a terminal for interactive input", http.StatusUnprocessableEntity)
				return
			}
			runForeground(w, r, kitten, strings.Join(words, " "), q.Get("dir"))
			return
		}
		// A late attach to an exited execd PTY can launch its command again.
		command := "mkdir /tmp/orla-session-" + uuid.NewString() + " || exit 1; exec " + strings.Join(words, " ")
		payload, _ := json.Marshal(map[string]string{"command": command, "cwd": q.Get("dir")})
		req, err := http.NewRequestWithContext(ctx, "POST", base+"/pty", bytes.NewReader(payload))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		req.Header = headers.Clone()
		req.Header.Set("Content-Type", "application/json")
		resp, err := (&http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		if err != nil {
			writeError(w, http.StatusBadGateway, err)
			return
		}
		defer func() { _ = resp.Body.Close() }()
		var session struct {
			ID string `json:"session_id"`
		}
		if resp.StatusCode != http.StatusCreated || json.NewDecoder(resp.Body).Decode(&session) != nil || session.ID == "" {
			http.Error(w, "worker PTY unavailable", http.StatusBadGateway)
			return
		}
		sid = session.ID
		_, err = s.db.Exec(ctx, "INSERT INTO kitten_sessions(kitten,id,program,tty) VALUES($1,$2,$3,$4)", name, sid, argv[0], tty)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	params := url.Values{}
	if attach {
		params.Set("since", q.Get("output_offset"))
		if params.Get("since") == "" {
			params.Set("since", "0")
		}
		params.Set("takeover", "1")
	}
	remote, resp, err := websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(base, "http")+"/pty/"+url.PathEscape(sid)+"/ws?"+params.Encode(), headers)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	defer func() { _ = remote.Close() }()
	upgrader := websocket.Upgrader{}
	client, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = client.Close() }()
	if client.WriteJSON(map[string]any{"type": "session_info", "session_id": sid, "tty": tty}) != nil {
		return
	}
	if q.Has("rows") {
		size := map[string]any{"type": "resize"}
		for _, k := range []string{"rows", "cols"} {
			var n int
			if json.Unmarshal([]byte(q.Get(k)), &n) == nil {
				size[k] = n
			}
		}
		if remote.WriteJSON(size) != nil {
			return
		}
	}
	client.SetReadLimit(1 << 20)
	remote.SetReadLimit(8 << 20)
	go func() {
		defer func() { _ = remote.Close() }()
		for {
			kind, msg, err := client.ReadMessage()
			if err != nil {
				return
			}
			if kind == websocket.BinaryMessage {
				msg = append([]byte{0}, msg...)
			}
			if remote.WriteMessage(kind, msg) != nil {
				return
			}
		}
	}()
	for {
		kind, msg, err := remote.ReadMessage()
		if err != nil {
			return
		}
		if kind == websocket.BinaryMessage && len(msg) > 0 {
			if msg[0] == 3 && len(msg) >= 9 {
				msg = append([]byte{1}, msg[9:]...)
			}
			msg = msg[1:]
		}
		if kind == websocket.TextMessage {
			var event struct{ Type string }
			if json.Unmarshal(msg, &event) != nil || event.Type != "exit" {
				continue
			}
			_, _ = s.db.Exec(ctx, "DELETE FROM kitten_sessions WHERE kitten=$1 AND id=$2", name, sid)
			_ = client.WriteMessage(kind, msg)
			return
		}
		if client.WriteMessage(kind, msg) != nil {
			return
		}
	}
}

func runForeground(w http.ResponseWriter, r *http.Request, k *sb.Sandbox, command, dir string) {
	upgrader := websocket.Upgrader{}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	output := func(stream byte) func(sb.OutputMessage) error {
		return func(m sb.OutputMessage) error {
			return conn.WriteMessage(websocket.BinaryMessage, append(append([]byte{stream}, m.Text...), '\n'))
		}
	}
	result, err := k.RunCommandWithOpts(r.Context(), sb.RunCommandRequest{Command: "exec " + command + " </dev/null", Cwd: dir}, &sb.ExecutionHandlers{OnStdout: output(1), OnStderr: output(2), SkipAccumulation: true})
	code := 0
	if err != nil {
		code = 1
		_ = conn.WriteMessage(websocket.BinaryMessage, append([]byte{2}, err.Error()...))
	} else if result.Error != nil {
		code = 1
		if result.Error.ExitCode != nil {
			code = *result.Error.ExitCode
		} else if n, parseErr := strconv.Atoi(result.Error.Value); result.Error.Name == "CommandExecError" && parseErr == nil && n > 0 && n <= 255 {
			code = n
		}
	}
	_ = conn.WriteMessage(websocket.BinaryMessage, []byte{3, byte(code)})
}
