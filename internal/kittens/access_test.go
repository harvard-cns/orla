package kittens_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/harvard-cns/orla/internal/kittens"
)

func TestKittenAccess(t *testing.T) {
	for _, tc := range []struct {
		name, token, auth, method, path, body string
		status                                int
	}{
		{"disabled", "", "Bearer key", "GET", "/v1/sprites", "", http.StatusNotFound},
		{"alias disabled", "", "", "GET", "/v1/kittens", "", http.StatusNotFound},
		{"alias requires token", "key", "", "HEAD", "/v1/kittens/olive/exec", "", http.StatusUnauthorized},
		{"alias exec probe", "key", "Bearer key", "HEAD", "/v1/kittens/olive/exec", "", http.StatusOK},
		{"missing token", "key", "", "GET", "/v1/sprites", "", http.StatusUnauthorized},
		{"invalid token on delete", "key", "Bearer other", "DELETE", "/v1/sprites/research", "", http.StatusUnauthorized},
		{"invalid name", "key", "Bearer key", "POST", "/v1/sprites", `{"name":"../outside"}`, http.StatusBadRequest},
		{"malformed JSON", "key", "Bearer key", "POST", "/v1/sprites", "{", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := chi.NewRouter()
			kittens.Register(router, nil, tc.token)
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", tc.auth)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != tc.status {
				t.Fatalf("got status %d, want %d", res.Code, tc.status)
			}
		})
	}
}

func TestUnavailableDatabase(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://localhost/test")
	require.NoError(t, err)
	pool.Close()

	router := chi.NewRouter()
	kittens.Register(router, pool, "key")
	for _, route := range []struct{ method, path, body string }{
		{"GET", "/v1/sprites", ""},
		{"GET", "/v1/sprites/research", ""},
		{"GET", "/v1/sprites/research/exec", ""},
		{"GET", "/v1/sprites/research/checkpoints", ""},
		{"POST", "/v1/sprites", `{"name":"research"}`},
		{"POST", "/v1/sprites/research/checkpoint", ""},
		{"POST", "/v1/sprites/research/checkpoints/saved/restore", ""},
		{"DELETE", "/v1/sprites/research", ""},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			req := httptest.NewRequest(route.method, route.path, strings.NewReader(route.body))
			req.Header.Set("Authorization", "Bearer key")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			require.Equal(t, http.StatusInternalServerError, res.Code)
			require.Equal(t, "Internal Server Error\n", res.Body.String())
		})
	}
}
