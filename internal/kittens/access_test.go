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
	req := httptest.NewRequest(http.MethodGet, "/v1/sprites", nil)
	req.Header.Set("Authorization", "Bearer key")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	require.Equal(t, http.StatusInternalServerError, res.Code)
	require.Equal(t, "Internal Server Error\n", res.Body.String())
}
