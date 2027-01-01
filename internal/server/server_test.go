package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"eucli-link/internal/datadir"
	"eucli-link/internal/exitcode"
	"eucli-link/internal/protocol"
)

func TestPasswordHashingAndVerification(t *testing.T) {
	if _, err := HashPassword("12345"); exitcode.FromError(err).ExitCode != exitcode.InvalidArgument {
		t.Fatalf("short password should fail with InvalidArgument, got %v", err)
	}
	hash, err := HashPassword("AdminPass#2027")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if strings.Contains(hash, "AdminPass#2027") {
		t.Fatalf("password hash must not contain plaintext")
	}
	if !VerifyPassword(hash, "AdminPass#2027") {
		t.Fatalf("VerifyPassword rejected valid password")
	}
	if VerifyPassword(hash, "WrongPass#2027") {
		t.Fatalf("VerifyPassword accepted wrong password")
	}
}

func TestConfigValidationAndChannelIsolation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "srv")
	res, err := datadir.Resolve(datadir.ServerSpec(), true, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InitConfig(res, "127.0.0.1:0", ""); exitcode.FromError(err).ExitCode != exitcode.ConfigInvalid {
		t.Fatalf("port 0 must be forbidden, got %v", err)
	}
	if _, err := InitConfig(res, "127.0.0.1:18490", "0.0.0.0:18491"); exitcode.FromError(err).ExitCode != exitcode.ConfigInvalid {
		t.Fatalf("non-loopback adminListen must be forbidden, got %v", err)
	}

	cfg, err := InitConfig(res, "127.0.0.1:18490", "127.0.0.1:18491")
	if err != nil {
		t.Fatalf("InitConfig failed: %v", err)
	}
	holder := NewConfigHolder(res, cfg)
	st := NewMemoryStore()
	hs, err := NewHandlerSet(holder, st)
	if err != nil {
		t.Fatalf("NewHandlerSet failed: %v", err)
	}

	// External /health succeeds without key and leaks nothing.
	rec := httptest.NewRecorder()
	hs.ExternalHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), cfg.AuthKey) {
		t.Fatalf("unexpected /health: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// External /api/v1/ping fails without Bearer key, passes with key.
	rec = httptest.NewRecorder()
	hs.ExternalHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Bearer key, got %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	req.Header.Set("Authorization", "Bearer "+cfg.AuthKey)
	rec = httptest.NewRecorder()
	hs.ExternalHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with Bearer key, got %d", rec.Code)
	}
}

func TestStoreDomainCoreInvariants(t *testing.T) {
	st := NewMemoryStore()
	boss, err := st.CreateAdminAccount(protocol.CreateAdminAccountRequest{
		Username: "boss",
		Password: "BossPassword1",
	})
	if err != nil || boss.Role != protocol.RoleAdmin {
		t.Fatalf("CreateAdminAccount failed: acc=%+v err=%v", boss, err)
	}
	// Cannot disable or delete the sole admin.
	if _, err := st.SetAccountStatus("boss", protocol.AccountStatusDisabled); exitcode.FromError(err).ExitCode != exitcode.Conflict {
		t.Fatalf("disabling last admin must return Conflict, got %v", err)
	}
	if err := st.DeleteAccount("boss"); exitcode.FromError(err).ExitCode != exitcode.Conflict {
		t.Fatalf("deleting last admin must return Conflict, got %v", err)
	}

	// Self-registered user cannot login via AdminLogin.
	aliceAuth, err := st.RegisterUserAccount(protocol.RegisterRequest{Username: "alice"})
	if err != nil {
		t.Fatalf("RegisterUserAccount failed: %v", err)
	}
	if _, err := st.AdminLogin("alice", "anything"); exitcode.FromError(err).ExitCode != exitcode.AuthFailed {
		t.Fatalf("normal user AdminLogin must fail, got %v", err)
	}

	// Forum 2-level enforcement.
	board, err := st.CreateBoard(aliceAuth.Account, protocol.CreateBoardRequest{Name: "General"})
	if err != nil {
		t.Fatal(err)
	}
	post, err := st.CreatePost(aliceAuth.Account, protocol.CreatePostRequest{BoardID: board.ID, Title: "Hi", Content: "Body"})
	if err != nil {
		t.Fatal(err)
	}
	cmt, err := st.CreateComment(boss, post.ID, "Top comment")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := st.CreateReply(aliceAuth.Account, cmt.ID, "Second-level reply")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateReply(boss, rep.ID, "Third-level forbidden"); exitcode.FromError(err).ExitCode != exitcode.InvalidArgument {
		t.Fatalf("third-level reply must be rejected with InvalidArgument, got %v", err)
	}
}
