package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
	"eucli-link/internal/protocol"
)

func TestClientPingAndAuthHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(protocol.ErrorEnvelope{Code: "UNAUTHORIZED", Message: "bad key"})
			return
		}
		if r.URL.Path == "/api/v1/accounts/me" && r.Header.Get(identity.SessionTokenHeader) != "ses-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/v1/ping" {
			_ = json.NewEncoder(w).Encode(protocol.PingResponse{OK: true, Version: "0.1.0", Service: identity.ServerBinName})
			return
		}
		_ = json.NewEncoder(w).Encode(protocol.Account{ID: "acc_1", Username: "alice", Role: "user", Status: "active"})
	}))
	defer srv.Close()

	c := New(srv.URL, "test-key")
	defer c.Close()

	resp, err := c.Ping(context.Background())
	if err != nil || !resp.OK {
		t.Fatalf("Ping failed: resp=%+v err=%v", resp, err)
	}
	acc, err := c.WithSession("ses-123").GetMe(context.Background())
	if err != nil || acc.Username != "alice" {
		t.Fatalf("GetMe with session failed: acc=%+v err=%v", acc, err)
	}

	bad := New(srv.URL, "wrong")
	defer bad.Close()
	if _, err := bad.Ping(context.Background()); exitcode.FromError(err).ExitCode != exitcode.AuthFailed {
		t.Fatalf("expected AuthFailed on wrong key, got %v", err)
	}
}
