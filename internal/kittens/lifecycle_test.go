package kittens_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/harvard-cns/orla/internal/kittens"
	"github.com/harvard-cns/orla/internal/storage"
)

func testRouter(t *testing.T) http.Handler {
	t.Helper()
	if testing.Short() {
		t.Skip("requires PostgreSQL")
	}
	ctx := t.Context()
	database, err := postgres.Run(ctx, "postgres:17", postgres.BasicWaitStrategies())
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Terminate(context.Background()) })
	dsn, err := database.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	store, err := storage.Open(ctx, storage.OpenConfig{DatabaseURL: dsn})
	require.NoError(t, err)
	t.Cleanup(store.Close)
	router := chi.NewRouter()
	kittens.Register(router, store.Pool(), "key")
	return router
}

func TestFailedCreateReleasesName(t *testing.T) {
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "unavailable", http.StatusBadRequest) }))
	defer worker.Close()
	t.Setenv("OPEN_SANDBOX_DOMAIN", strings.TrimPrefix(worker.URL, "http://"))
	t.Setenv("OPEN_SANDBOX_PROTOCOL", "http")
	router := testRouter(t)
	call := func(method, path, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer key")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res.Code
	}
	require.Equal(t, http.StatusBadGateway, call("POST", "/v1/sprites", `{"name":"research"}`))
	for _, op := range []struct{ method, path string }{
		{"GET", "/v1/sprites/research"},
		{"GET", "/v1/sprites/research/exec"},
		{"POST", "/v1/sprites/research/checkpoint"},
		{"POST", "/v1/sprites/research/checkpoints/saved/restore"},
		{"DELETE", "/v1/sprites/research"},
	} {
		require.Equal(t, http.StatusNotFound, call(op.method, op.path, ""), "%s %s", op.method, op.path)
	}
	require.Equal(t, http.StatusBadGateway, call("POST", "/v1/sprites", `{"name":"research"}`))
}
