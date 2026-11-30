// Package kittens serves sandbox lifecycle and session requests for a trusted operator.
package kittens

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	sb "github.com/alibaba/OpenSandbox/sdks/sandbox/go"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	sprites "github.com/superfly/sprites-go"
)

type server struct {
	db      *pgxpool.Pool
	config  sb.ConnectionConfig
	manager *sb.SandboxManager
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

func Register(r chi.Router, db *pgxpool.Pool, token string) {
	if token == "" {
		return
	}
	config := sb.ConnectionConfig{}
	s := &server{db: db, config: config, manager: sb.NewSandboxManager(config)}
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
					http.Error(w, "invalid kitten token", http.StatusUnauthorized)
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		for _, prefix := range []string{"/v1/kittens", "/v1/sprites"} {
			r.Post(prefix, s.create)
			r.Get(prefix, s.list)
			r.Get(prefix+"/{name}", s.get)
			r.Delete(prefix+"/{name}", s.remove)
			r.Get(prefix+"/{name}/fs/read", s.file)
			r.Put(prefix+"/{name}/fs/write", s.file)
			r.Get(prefix+"/{name}/exec", s.exec)
			r.Head(prefix+"/{name}/exec", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			r.Get(prefix+"/{name}/exec/{session}", s.exec)
			r.Post(prefix+"/{name}/checkpoint", s.checkpoint)
			r.Get(prefix+"/{name}/checkpoints", s.checkpoints)
			r.Get(prefix+"/{name}/checkpoints/{checkpoint}", s.getCheckpoint)
			r.Post(prefix+"/{name}/checkpoints/{checkpoint}/restore", s.restore)
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	slog.Error("kitten operation failed", "error", err)
	http.Error(w, http.StatusText(status), status)
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string
		Image       string
		Environment map[string]string
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || !namePattern.MatchString(req.Name) {
		http.Error(w, "invalid create request", http.StatusBadRequest)
		return
	}
	if req.Image == "" {
		req.Image = "python:3.12-slim"
	}

	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	tag, err := tx.Exec(ctx, "INSERT INTO kittens(name) VALUES($1) ON CONFLICT DO NOTHING", req.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if tag.RowsAffected() == 0 {
		http.Error(w, "name already exists", http.StatusConflict)
		return
	}

	k, err := sb.CreateSandbox(ctx, s.config, sb.SandboxCreateOptions{
		Image:         req.Image,
		Env:           req.Environment,
		ManualCleanup: true,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	_, err = tx.Exec(ctx, "UPDATE kittens SET sandbox_id=$1 WHERE name=$2", k.ID(), req.Name)
	if err != nil {
		_ = k.Kill(context.Background())
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusCreated, sprites.CreateSpriteResponse{Name: req.Name})
}

func (s *server) get(w http.ResponseWriter, r *http.Request) {
	var v sprites.SpriteInfo
	err := s.db.QueryRow(r.Context(), "SELECT name,created_at FROM kittens WHERE name=$1", chi.URLParam(r, "name")).Scan(&v.Name, &v.CreatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	v.ID = v.Name
	writeJSON(w, http.StatusOK, v)
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), "SELECT name,created_at FROM kittens WHERE starts_with(name,$1) ORDER BY name", r.URL.Query().Get("prefix"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer rows.Close()
	out := sprites.SpriteList{Sprites: []sprites.SpriteInfo{}}
	for rows.Next() {
		var v sprites.SpriteInfo
		if err = rows.Scan(&v.Name, &v.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		v.ID = v.Name
		out.Sprites = append(out.Sprites, v)
	}
	if err = rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusOK, out)
}

func (s *server) sandboxID(ctx context.Context, name string) (string, error) {
	var id string
	err := s.db.QueryRow(ctx, "SELECT sandbox_id FROM kittens WHERE name=$1", name).Scan(&id)
	return id, err
}

func (s *server) remove(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var id string
	err = tx.QueryRow(ctx, "SELECT sandbox_id FROM kittens WHERE name=$1 FOR UPDATE", name).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	rows, err := tx.Query(ctx, "SELECT id FROM kitten_checkpoints WHERE kitten=$1", name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	snapshots, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	if err = s.manager.KillSandbox(ctx, id); !deletionSucceeded(err) {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	for _, snapshot := range snapshots {
		if err = s.manager.DeleteSnapshot(ctx, snapshot); !deletionSucceeded(err) {
			writeError(w, http.StatusBadGateway, err)
			return
		}
	}

	_, err = tx.Exec(ctx, "DELETE FROM kittens WHERE name=$1", name)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func deletionSucceeded(err error) bool {
	var apiErr *sb.APIError
	return err == nil || errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

func (s *server) checkpoint(w http.ResponseWriter, r *http.Request) {
	var req struct{ Comment string }
	if r.ContentLength != 0 && json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, "invalid checkpoint request", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	name := chi.URLParam(r, "name")
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var id string
	err = tx.QueryRow(ctx, "SELECT sandbox_id FROM kittens WHERE name=$1 FOR UPDATE", name).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	snap, err := s.manager.CreateSnapshot(ctx, id, sb.CreateSnapshotRequest{})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	snapshotID := snap.ID
	recorded := false
	defer func() {
		if !recorded {
			cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if err := s.manager.DeleteSnapshot(cleanup, snapshotID); !deletionSucceeded(err) {
				slog.Error("clean up incomplete checkpoint", "id", snapshotID, "error", err)
			}
		}
	}()

	for !strings.EqualFold(string(snap.Status.State), "Ready") {
		if strings.EqualFold(string(snap.Status.State), "Failed") {
			writeError(w, http.StatusBadGateway, fmt.Errorf("checkpoint failed: %s", snap.Status.Message))
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		snap, err = s.manager.GetSnapshot(ctx, snap.ID)
		if err != nil {
			writeError(w, http.StatusBadGateway, err)
			return
		}
	}

	_, err = tx.Exec(ctx, "INSERT INTO kitten_checkpoints(kitten,id,comment) VALUES($1,$2,$3)", name, snap.ID, req.Comment)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	recorded = true
	if err = tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusOK, sprites.StreamMessage{Type: "info", Data: snap.ID})
}

func (s *server) checkpoints(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), "SELECT id,created_at,comment FROM kitten_checkpoints WHERE kitten=$1 ORDER BY created_at DESC", chi.URLParam(r, "name"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer rows.Close()
	out := []sprites.Checkpoint{}
	for rows.Next() {
		var c sprites.Checkpoint
		if err = rows.Scan(&c.ID, &c.CreateTime, &c.Comment); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		out = append(out, c)
	}
	if err = rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusOK, out)
}

func (s *server) getCheckpoint(w http.ResponseWriter, r *http.Request) {
	var c sprites.Checkpoint
	err := s.db.QueryRow(r.Context(), "SELECT id,created_at,comment FROM kitten_checkpoints WHERE kitten=$1 AND id=$2", chi.URLParam(r, "name"), chi.URLParam(r, "checkpoint")).Scan(&c.ID, &c.CreateTime, &c.Comment)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *server) restore(w http.ResponseWriter, r *http.Request) {

	ctx := r.Context()
	name := chi.URLParam(r, "name")
	snap := chi.URLParam(r, "checkpoint")
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var old string
	err = tx.QueryRow(ctx, `
        SELECT k.sandbox_id
        FROM kittens k
        JOIN kitten_checkpoints c ON c.kitten = k.name
        WHERE k.name = $1 AND c.id = $2
        FOR UPDATE OF k`, name, snap).Scan(&old)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	k, err := sb.CreateSandbox(ctx, s.config, sb.SandboxCreateOptions{SnapshotID: snap, ManualCleanup: true})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	_, err = tx.Exec(ctx, "UPDATE kittens SET sandbox_id=$2 WHERE name=$1", name, k.ID())
	if err == nil {
		_, err = tx.Exec(ctx, "DELETE FROM kitten_sessions WHERE kitten=$1", name)
	}
	if err != nil {
		_ = k.Kill(context.Background())
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	if err = s.manager.KillSandbox(ctx, old); err != nil {
		slog.Error("remove replaced kitten", "id", old, "error", err)
	}

	writeJSON(w, http.StatusOK, sprites.StreamMessage{Type: "info", Data: "restored"})
}
