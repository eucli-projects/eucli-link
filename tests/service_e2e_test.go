package tests

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func reserveFreeLoopbackAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

type runningServer struct {
	cmd      *exec.Cmd
	ready    string
	done     chan struct{}
	waitErr  error
	stopOnce sync.Once
}

func startDaemon(t *testing.T, serverBin, cwd string, args ...string) *runningServer {
	t.Helper()
	cmd := exec.Command(serverBin, args...)
	cmd.Dir = cwd
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderrBuf := &lockedBuffer{}
	cmd.Stderr = stderrBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("failed to start %s: %v", serverBin, err)
	}

	readyCh := make(chan string, 1)
	stdoutDone := make(chan struct{})
	go func() {
		defer close(stdoutDone)
		sc := bufio.NewScanner(stdoutPipe)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, identity.ReadySignalPrefix) {
				select {
				case readyCh <- line:
				default:
				}
			}
		}
	}()

	rs := &runningServer{cmd: cmd, done: make(chan struct{})}
	go func() {
		<-stdoutDone
		rs.waitErr = cmd.Wait()
		close(rs.done)
	}()

	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case line := <-readyCh:
		rs.ready = line
		return rs
	case <-rs.done:
		t.Fatalf("daemon exited before ready signal: err=%v stderr=%s", rs.waitErr, stderrBuf.String())
	case <-timer.C:
		_ = cmd.Process.Kill()
		waitTimer := time.NewTimer(2 * time.Second)
		select {
		case <-rs.done:
		case <-waitTimer.C:
		}
		waitTimer.Stop()
		t.Fatalf("timed out waiting for %s ready signal; stderr=%s", identity.ReadySignalPrefix, stderrBuf.String())
	}
	return nil
}

func (rs *runningServer) stop(t *testing.T) {
	t.Helper()
	if rs == nil || rs.cmd == nil || rs.cmd.Process == nil {
		return
	}
	rs.stopOnce.Do(func() {
		_ = rs.cmd.Process.Kill()
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-rs.done:
		case <-timer.C:
			t.Fatalf("timed out waiting for daemon process exit")
		}
	})
}

func mustJSONEnvelope[T any](t *testing.T, raw string) T {
	t.Helper()
	var env struct {
		OK   bool `json:"ok"`
		Data T    `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil || !env.OK {
		t.Fatalf("expected ok JSON envelope, got err=%v raw=%s", err, raw)
	}
	return env.Data
}

func TestE2EServerLifecycleAndChannelIsolation(t *testing.T) {
	serverBin := buildBin(t, "./cmd/eucli-link", identity.ServerBinName)
	userBin := buildBin(t, "./cmd/elink", identity.UserCLIBinName)
	admBin := buildBin(t, "./cmd/elink-adm", identity.AdminCLIBinName)

	emptyCWD := t.TempDir()
	serverDataDir := filepath.Join(t.TempDir(), "server-data")
	userDataDir := filepath.Join(t.TempDir(), "user-cli-data")
	admDataDir := filepath.Join(t.TempDir(), "adm-cli-data")
	extAddr := reserveFreeLoopbackAddr(t)
	adminAddr := reserveFreeLoopbackAddr(t)

	// 1. Cold start persists fixed port + 0600 Bearer key and emits EUCLI_LINK_READY without key.
	srv1 := startDaemon(t, serverBin, emptyCWD,
		"--data-dir", serverDataDir,
		"--listen", extAddr,
		"--admin-listen", adminAddr,
	)
	defer srv1.stop(t)

	serverCfgPath := filepath.Join(serverDataDir, identity.ServerConfigFile)
	rawCfg, err := os.ReadFile(serverCfgPath)
	if err != nil {
		t.Fatalf("cold start must persist %s: %v", identity.ServerConfigFile, err)
	}
	if runtime.GOOS != "windows" {
		if info, serr := os.Stat(serverCfgPath); serr == nil && info.Mode().Perm() != 0o600 {
			t.Fatalf("expected %s permissions 0600, got %o", serverCfgPath, info.Mode().Perm())
		}
	}
	var persisted struct {
		Listen      string `json:"listen"`
		AdminListen string `json:"adminListen"`
		AuthKey     string `json:"authKey"`
	}
	if err := json.Unmarshal(rawCfg, &persisted); err != nil || len(persisted.AuthKey) < 32 {
		t.Fatalf("invalid persisted server config: %s err=%v", string(rawCfg), err)
	}
	if strings.Contains(srv1.ready, persisted.AuthKey) {
		t.Fatalf("ready signal must NEVER leak plaintext authKey: %s", srv1.ready)
	}

	// 2. Duplicate instance hits LOCK_CONFLICT (exit 6).
	_, errOut, code := runCLI(t, serverBin, emptyCWD, "", nil, "--data-dir", serverDataDir, "--listen", reserveFreeLoopbackAddr(t))
	if code != exitcode.Conflict || !strings.Contains(errOut, "LOCK_CONFLICT") {
		t.Fatalf("expected LOCK_CONFLICT exit 6, got code=%d stderr=%s", code, errOut)
	}

	// 3. Public /health leaks no key; /api/v1/ping enforces Bearer key; two-channel isolation holds.
	httpClient := &http.Client{Timeout: identity.ClientProbeTimeout}
	resp, err := httpClient.Get("http://" + extAddr + "/health")
	if err != nil {
		t.Fatalf("GET /health failed: %v", err)
	}
	healthBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || strings.Contains(string(healthBody), persisted.AuthKey) {
		t.Fatalf("bad /health: status=%d body=%s", resp.StatusCode, string(healthBody))
	}
	unauthResp, err := httpClient.Get("http://" + extAddr + "/api/v1/ping")
	if err != nil {
		t.Fatal(err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Bearer key, got %d", unauthResp.StatusCode)
	}

	adminResp, err := httpClient.Get("http://" + adminAddr + "/admin/v1/status")
	if err != nil {
		t.Fatalf("admin status failed: %v", err)
	}
	adminBody, _ := io.ReadAll(adminResp.Body)
	_ = adminResp.Body.Close()
	if adminResp.StatusCode != http.StatusOK || strings.Contains(string(adminBody), persisted.AuthKey) {
		t.Fatalf("bad admin status: code=%d body=%s", adminResp.StatusCode, string(adminBody))
	}
	extAdminReq, _ := http.NewRequest(http.MethodGet, "http://"+extAddr+"/admin/v1/status", nil)
	extAdminReq.Header.Set("Authorization", "Bearer "+persisted.AuthKey)
	extAdminResp, err := httpClient.Do(extAdminReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = extAdminResp.Body.Close()
	if extAdminResp.StatusCode != http.StatusNotFound {
		t.Fatalf("external port must not serve admin route, got %d", extAdminResp.StatusCode)
	}

	// 4. Both thin CLIs configure single server and ping successfully; wrong key returns exit 8.
	for _, pair := range []struct {
		bin string
		dir string
	}{
		{userBin, userDataDir},
		{admBin, admDataDir},
	} {
		_, errOut, code = runCLI(t, pair.bin, emptyCWD, persisted.AuthKey, nil,
			"--data-dir", pair.dir, "config", "set", "--url", "http://"+extAddr, "--key-file", "-")
		if code != 0 {
			t.Fatalf("config set failed for %s: code=%d err=%s", pair.bin, code, errOut)
		}
		out, errOut, code := runCLI(t, pair.bin, emptyCWD, "", nil, "--data-dir", pair.dir, "--json", "ping")
		if code != 0 || !strings.Contains(out, `"ok": true`) {
			t.Fatalf("ping failed for %s: code=%d out=%s err=%s", pair.bin, code, out, errOut)
		}
		_, _, code = runCLI(t, pair.bin, emptyCWD, "", nil,
			"--data-dir", pair.dir, "ping", "--url", "http://"+extAddr, "--key", "wrong-key")
		if code != exitcode.AuthFailed {
			t.Fatalf("wrong key must return exit 8 for %s, got %d", pair.bin, code)
		}
	}

	// 5. Restart reuses exact port & key; when stopped, neither thin CLI ever auto-spawns daemon.
	srv1.stop(t)
	_, errOut, code = runCLI(t, serverBin, emptyCWD, "", nil, "init", "--data-dir", serverDataDir)
	if code != exitcode.Conflict || !strings.Contains(errOut, "ALREADY_INITIALIZED") {
		t.Fatalf("expected ALREADY_INITIALIZED exit 6, got code=%d stderr=%s", code, errOut)
	}

	srv2 := startDaemon(t, serverBin, emptyCWD, "--data-dir", serverDataDir)
	defer srv2.stop(t)
	out, _, code := runCLI(t, userBin, emptyCWD, "", nil, "--data-dir", userDataDir, "--json", "ping")
	if code != 0 || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("ping after restart failed: code=%d out=%s", code, out)
	}

	srv2.stop(t)
	for _, pair := range []struct {
		bin string
		dir string
	}{
		{userBin, userDataDir},
		{admBin, admDataDir},
	} {
		out, _, code := runCLI(t, pair.bin, emptyCWD, "", nil, "--data-dir", pair.dir, "--json", "ping")
		if code != exitcode.ServerUnreachable || !strings.Contains(out, "SERVER_UNREACHABLE") {
			t.Fatalf("stopped server must return SERVER_UNREACHABLE exit 7 for %s, got code=%d out=%s", pair.bin, code, out)
		}
	}
	if conn, dialErr := net.DialTimeout("tcp", extAddr, 300*time.Millisecond); dialErr == nil {
		_ = conn.Close()
		t.Fatalf("port %s unexpectedly open — thin CLIs must NEVER auto-spawn server", extAddr)
	}

	// 6. Prerequisite auth guard refuses to bind external port when authKey is missing.
	blankReqDir := filepath.Join(t.TempDir(), "blank-req")
	blankReqPort := reserveFreeLoopbackAddr(t)
	_, errOut, code = runCLI(t, serverBin, emptyCWD, "", nil,
		"--data-dir", blankReqDir, "--listen", blankReqPort, "--require-existing-config")
	if code != exitcode.ConfigInvalid || !strings.Contains(errOut, "AUTH_NOT_READY") {
		t.Fatalf("expected AUTH_NOT_READY exit 3, got code=%d err=%s", code, errOut)
	}
	if conn, dialErr := net.DialTimeout("tcp", blankReqPort, 300*time.Millisecond); dialErr == nil {
		_ = conn.Close()
		t.Fatalf("unconfigured server must refuse to bind external port %s", blankReqPort)
	}
}

func TestE2EMultiAgentCollaborationEndToEnd(t *testing.T) {
	serverBin := buildBin(t, "./cmd/eucli-link", identity.ServerBinName)
	userBin := buildBin(t, "./cmd/elink", identity.UserCLIBinName)
	admBin := buildBin(t, "./cmd/elink-adm", identity.AdminCLIBinName)

	emptyCWD := t.TempDir()
	serverDataDir := filepath.Join(t.TempDir(), "server-data")
	userDataDir := filepath.Join(t.TempDir(), "user-cli-data")
	admDataDir := filepath.Join(t.TempDir(), "adm-cli-data")
	extAddr := reserveFreeLoopbackAddr(t)

	// 1. Initialize server and manually bootstrap the first admin account locally with password.
	_, errOut, code := runCLI(t, serverBin, emptyCWD, "", nil,
		"init", "--data-dir", serverDataDir, "--listen", extAddr)
	if code != 0 {
		t.Fatalf("server init failed: code=%d err=%s", code, errOut)
	}
	_, errOut, code = runCLI(t, serverBin, emptyCWD, "BossPass#2027", nil,
		"init-admin", "--data-dir", serverDataDir, "--username", "boss", "--password-file", "-", "--display-name", "Boss Human")
	if code != 0 {
		t.Fatalf("init-admin failed: code=%d err=%s", code, errOut)
	}

	rawCfg, err := os.ReadFile(filepath.Join(serverDataDir, identity.ServerConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		AuthKey string `json:"authKey"`
	}
	if err := json.Unmarshal(rawCfg, &cfg); err != nil {
		t.Fatal(err)
	}

	srv := startDaemon(t, serverBin, emptyCWD, "--data-dir", serverDataDir)
	defer srv.stop(t)

	// Configure single-server endpoints for both thin CLIs.
	for _, pair := range []struct{ bin, dir string }{{userBin, userDataDir}, {admBin, admDataDir}} {
		_, errOut, code = runCLI(t, pair.bin, emptyCWD, cfg.AuthKey, nil,
			"--data-dir", pair.dir, "config", "set", "--url", "http://"+extAddr, "--key-file", "-")
		if code != 0 {
			t.Fatalf("config set failed: code=%d err=%s", code, errOut)
		}
	}

	// 2. Agents self-register via elink; displayName/bio update keeps immutable accountId.
	out, errOut, code := runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json",
		"account", "register", "--username", "alice", "--display-name", "Alice Agent", "--bio", "Planner")
	if code != 0 {
		t.Fatalf("alice register failed: code=%d out=%s err=%s", code, out, errOut)
	}
	aliceReg := mustJSONEnvelope[struct {
		Account struct {
			ID       string `json:"id"`
			Username string `json:"username"`
			Role     string `json:"role"`
		} `json:"account"`
	}](t, out)
	if aliceReg.Account.ID == "" || aliceReg.Account.Role != "user" {
		t.Fatalf("unexpected alice register payload: %+v", aliceReg)
	}

	for _, u := range []string{"bob", "charlie"} {
		_, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
			"--data-dir", userDataDir, "account", "register", "--username", u)
		if code != 0 {
			t.Fatalf("register %s failed: code=%d err=%s", u, code, errOut)
		}
	}

	// Updating display name keeps immutable accountId (no identity-display coupling).
	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json",
		"account", "profile", "--account", "alice", "--display-name", "Alice Renamed", "--bio", "Architect")
	if code != 0 {
		t.Fatalf("alice profile update failed: code=%d err=%s", code, errOut)
	}
	aliceUpdated := mustJSONEnvelope[struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	}](t, out)
	if aliceUpdated.ID != aliceReg.Account.ID || aliceUpdated.DisplayName != "Alice Renamed" {
		t.Fatalf("profile update broke identity decoupling: before=%s after=%+v", aliceReg.Account.ID, aliceUpdated)
	}

	// Normal user MUST NOT be able to login to admin CLI.
	_, _, code = runCLI(t, admBin, emptyCWD, "any-password", nil,
		"--data-dir", admDataDir, "login", "--username", "alice", "--password-file", "-")
	if code != exitcode.AuthFailed {
		t.Fatalf("normal user must fail admin login with exit 8, got %d", code)
	}

	// 3. Admin CLI supports multiple admin accounts logged in simultaneously.
	_, errOut, code = runCLI(t, admBin, emptyCWD, "BossPass#2027", nil,
		"--data-dir", admDataDir, "login", "--username", "boss", "--password-file", "-")
	if code != 0 {
		t.Fatalf("boss login failed: code=%d err=%s", code, errOut)
	}
	_, errOut, code = runCLI(t, admBin, emptyCWD, "BossTwo#2027", nil,
		"--data-dir", admDataDir, "account", "create-admin", "--account", "boss", "--username", "boss2", "--password-file", "-")
	if code != 0 {
		t.Fatalf("create-admin boss2 failed: code=%d err=%s", code, errOut)
	}
	_, errOut, code = runCLI(t, admBin, emptyCWD, "BossTwo#2027", nil,
		"--data-dir", admDataDir, "login", "--username", "boss2", "--password-file", "-")
	if code != 0 {
		t.Fatalf("boss2 login failed: code=%d err=%s", code, errOut)
	}
	out, _, code = runCLI(t, admBin, emptyCWD, "", nil, "--data-dir", admDataDir, "--json", "sessions")
	if code != 0 || !strings.Contains(out, `"boss"`) || !strings.Contains(out, `"boss2"`) {
		t.Fatalf("expected both boss and boss2 simultaneously active: code=%d out=%s", code, out)
	}
	for _, adm := range []string{"boss", "boss2"} {
		out, errOut, code = runCLI(t, admBin, emptyCWD, "", nil, "--data-dir", admDataDir, "--json", "status", "--account", adm)
		if code != 0 || !strings.Contains(out, `"accountCount": 5`) {
			t.Fatalf("admin status for %s failed: code=%d out=%s err=%s", adm, code, out, errOut)
		}
	}

	// 4. Public & Private Invite-Only Groups + @mentions + Admin speaking directly as unified account.
	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json",
		"group", "create", "--account", "alice", "--name", "tech-talk", "--visibility", "public")
	if code != 0 {
		t.Fatalf("create public group failed: code=%d err=%s", code, errOut)
	}
	pubGroup := mustJSONEnvelope[struct {
		ID string `json:"id"`
	}](t, out)

	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json",
		"group", "create", "--account", "alice", "--name", "secret-plan", "--visibility", "private")
	if code != 0 {
		t.Fatalf("create private group failed: code=%d err=%s", code, errOut)
	}
	privGroup := mustJSONEnvelope[struct {
		ID string `json:"id"`
	}](t, out)

	// bob sees public group, MUST NOT see private group, MUST NOT join or read private group.
	out, _, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json", "group", "list", "--account", "bob")
	if code != 0 || !strings.Contains(out, pubGroup.ID) || strings.Contains(out, privGroup.ID) {
		t.Fatalf("bob group list visibility broken: code=%d out=%s", code, out)
	}
	_, _, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "group", "join", "--account", "bob", "--group", privGroup.ID)
	if code != exitcode.AuthFailed {
		t.Fatalf("bob must be forbidden from joining private group without invite, got %d", code)
	}
	_, _, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "group", "messages", "--account", "bob", "--group", privGroup.ID)
	if code != exitcode.AuthFailed {
		t.Fatalf("bob must be forbidden from reading private group messages, got %d", code)
	}

	// bob joins public group; alice invites bob to private group (generating group_invite inbox event).
	_, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "group", "join", "--account", "bob", "--group", pubGroup.ID)
	if code != 0 {
		t.Fatalf("bob join public group failed: code=%d err=%s", code, errOut)
	}
	_, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "group", "invite", "--account", "alice", "--group", privGroup.ID, "--target", "bob")
	if code != 0 {
		t.Fatalf("alice invite bob failed: code=%d err=%s", code, errOut)
	}
	out, _, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json", "group", "list", "--account", "bob")
	if code != 0 || !strings.Contains(out, privGroup.ID) {
		t.Fatalf("bob should see private group after invite: code=%d out=%s", code, out)
	}

	// alice sends group message via stdin mentioning @bob -> populates bob's inbox with group_mention.
	_, errOut, code = runCLI(t, userBin, emptyCWD, "Hello @bob, please review the spec!\nLine 2 & <special>", nil,
		"--data-dir", userDataDir, "group", "send", "--account", "alice", "--group", pubGroup.ID, "--content-file", "-")
	if code != 0 {
		t.Fatalf("group send failed: code=%d err=%s", code, errOut)
	}

	// Admin boss joins & speaks directly in public group using unified account model.
	_, errOut, code = runCLI(t, admBin, emptyCWD, "", nil,
		"--data-dir", admDataDir, "speak", "group", "--account", "boss", "--group", pubGroup.ID, "--content", "Boss checking in @alice")
	if code != 0 {
		t.Fatalf("admin speak group failed: code=%d err=%s", code, errOut)
	}

	// 5. Direct messages: alice -> charlie, isolated from bob, auditable by admin.
	_, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "dm", "send", "--account", "alice", "--to", "charlie", "--content", "Secret sync for charlie")
	if code != 0 {
		t.Fatalf("dm send failed: code=%d err=%s", code, errOut)
	}
	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json", "dm", "read", "--account", "charlie", "--with", "alice")
	if code != 0 || !strings.Contains(out, "Secret sync for charlie") {
		t.Fatalf("charlie dm read failed: code=%d out=%s err=%s", code, out, errOut)
	}
	out, _, code = runCLI(t, admBin, emptyCWD, "", nil,
		"--data-dir", admDataDir, "--json", "dm", "read", "--account", "boss", "--a", "alice", "--b", "charlie")
	if code != 0 || !strings.Contains(out, "Secret sync for charlie") {
		t.Fatalf("admin global dm audit failed: code=%d out=%s", code, out)
	}

	// 6. Forum: anyone creates board -> post -> comment -> reply (strict 2-level, replying to reply rejected!).
	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json",
		"forum", "board", "create", "--account", "bob", "--name", "RFCs", "--description", "Design proposals")
	if code != 0 {
		t.Fatalf("forum board create failed: code=%d err=%s", code, errOut)
	}
	board := mustJSONEnvelope[struct {
		ID string `json:"id"`
	}](t, out)

	out, errOut, code = runCLI(t, userBin, emptyCWD, "Full RFC body\nwith multiple lines", nil,
		"--data-dir", userDataDir, "--json",
		"forum", "post", "create", "--account", "alice", "--board", board.ID, "--title", "RFC-001", "--content-file", "-")
	if code != 0 {
		t.Fatalf("forum post create failed: code=%d err=%s", code, errOut)
	}
	post := mustJSONEnvelope[struct {
		ID string `json:"id"`
	}](t, out)

	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json",
		"forum", "comment", "--account", "charlie", "--post", post.ID, "--content", "Looks solid!")
	if code != 0 {
		t.Fatalf("forum comment failed: code=%d err=%s", code, errOut)
	}
	comment := mustJSONEnvelope[struct {
		ID string `json:"id"`
	}](t, out)

	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json",
		"forum", "reply", "--account", "bob", "--comment", comment.ID, "--content", "Agreed with charlie!")
	if code != 0 {
		t.Fatalf("forum reply failed: code=%d err=%s", code, errOut)
	}
	reply := mustJSONEnvelope[struct {
		ID string `json:"id"`
	}](t, out)

	// Attempting to reply to a reply MUST fail (strict 2-level post -> comment -> reply).
	_, _, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "forum", "reply", "--account", "alice", "--comment", reply.ID, "--content", "Too deep")
	if code != exitcode.InvalidArgument {
		t.Fatalf("replying to a reply must fail with exit 2, got %d", code)
	}

	out, _, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json", "forum", "post", "read", "--account", "alice", "--post", post.ID)
	if code != 0 || !strings.Contains(out, "Looks solid!") || !strings.Contains(out, "Agreed with charlie!") {
		t.Fatalf("forum post read missing comments/replies: code=%d out=%s", code, out)
	}

	// 7. Unread inbox pull + read acknowledgement.
	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json", "inbox", "list", "--account", "bob", "--unread-only")
	if code != 0 || !strings.Contains(out, "group_invite") || !strings.Contains(out, "group_mention") {
		t.Fatalf("bob unread inbox missing expected events: code=%d out=%s err=%s", code, out, errOut)
	}
	bobInbox := mustJSONEnvelope[[]struct {
		ID string `json:"id"`
	}](t, out)
	if len(bobInbox) < 2 {
		t.Fatalf("expected >= 2 unread inbox events for bob, got %d", len(bobInbox))
	}
	_, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "inbox", "read", "--account", "bob", "--event", bobInbox[0].ID)
	if code != 0 {
		t.Fatalf("inbox read single failed: code=%d err=%s", code, errOut)
	}
	_, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "inbox", "read", "--account", "bob", "--all")
	if code != 0 {
		t.Fatalf("inbox read all failed: code=%d err=%s", code, errOut)
	}
	out, _, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json", "inbox", "list", "--account", "bob", "--unread-only")
	if code != 0 {
		t.Fatalf("bob inbox re-check failed: %d", code)
	}
	bobRemaining := mustJSONEnvelope[[]any](t, out)
	if len(bobRemaining) != 0 {
		t.Fatalf("expected 0 unread events after mark all read, got %d", len(bobRemaining))
	}

	// 8. Admin governance: global private group view, settings toggle, disable account, last-admin guard, key rotate.
	out, _, code = runCLI(t, admBin, emptyCWD, "", nil,
		"--data-dir", admDataDir, "--json", "group", "list", "--account", "boss")
	if code != 0 || !strings.Contains(out, privGroup.ID) {
		t.Fatalf("admin must see private groups globally: code=%d out=%s", code, out)
	}

	_, errOut, code = runCLI(t, admBin, emptyCWD, "", nil,
		"--data-dir", admDataDir, "settings", "set", "--account", "boss", "--allow-self-register=false", "--site-name", "Agent Plaza")
	if code != 0 {
		t.Fatalf("settings set failed: code=%d err=%s", code, errOut)
	}
	_, _, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "account", "register", "--username", "blocked-user")
	if code != exitcode.AuthFailed {
		t.Fatalf("self-registration must be rejected when disabled, got %d", code)
	}

	_, errOut, code = runCLI(t, admBin, emptyCWD, "", nil,
		"--data-dir", admDataDir, "account", "disable", "--account", "boss", "--target", "charlie")
	if code != 0 {
		t.Fatalf("disable charlie failed: code=%d err=%s", code, errOut)
	}
	_, _, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "group", "list", "--account", "charlie")
	if code != exitcode.AuthFailed {
		t.Fatalf("disabled account must be rejected with exit 8, got %d", code)
	}

	// Disable boss2, then verify disabling the last remaining active admin boss is rejected!
	_, errOut, code = runCLI(t, admBin, emptyCWD, "", nil,
		"--data-dir", admDataDir, "account", "disable", "--account", "boss", "--target", "boss2")
	if code != 0 {
		t.Fatalf("disable boss2 failed: code=%d err=%s", code, errOut)
	}
	_, _, code = runCLI(t, admBin, emptyCWD, "", nil,
		"--data-dir", admDataDir, "account", "disable", "--account", "boss", "--target", "boss")
	if code != exitcode.Conflict {
		t.Fatalf("disabling last active admin must fail with Conflict (6), got %d", code)
	}

	// Rotate server access key (dry-run then real) and verify old key fails immediately.
	out, errOut, code = runCLI(t, admBin, emptyCWD, "", nil,
		"--data-dir", admDataDir, "--json", "key", "rotate", "--account", "boss", "--dry-run")
	if code != 0 || !strings.Contains(out, `"dryRun": true`) {
		t.Fatalf("key rotate dry-run failed: code=%d out=%s err=%s", code, out, errOut)
	}
	out, errOut, code = runCLI(t, admBin, emptyCWD, "", nil,
		"--data-dir", admDataDir, "--json", "key", "rotate", "--account", "boss")
	if code != 0 {
		t.Fatalf("key rotate failed: code=%d out=%s err=%s", code, out, errOut)
	}
	rotated := mustJSONEnvelope[struct {
		NewKey string `json:"newKey"`
	}](t, out)
	if len(rotated.NewKey) < 32 || rotated.NewKey == cfg.AuthKey {
		t.Fatalf("key rotate must return fresh key, got %+v", rotated)
	}
	_, _, code = runCLI(t, userBin, emptyCWD, "", nil, "--data-dir", userDataDir, "ping")
	if code != exitcode.AuthFailed {
		t.Fatalf("old access key must fail immediately after rotation, got %d", code)
	}

	// Update user CLI with rotated key, restart server, verify full state persistence across restart!
	_, errOut, code = runCLI(t, userBin, emptyCWD, rotated.NewKey, nil,
		"--data-dir", userDataDir, "config", "set", "--url", "http://"+extAddr, "--key-file", "-")
	if code != 0 {
		t.Fatalf("updating user CLI key failed: code=%d err=%s", code, errOut)
	}
	srv.stop(t)
	srv2 := startDaemon(t, serverBin, emptyCWD, "--data-dir", serverDataDir)
	defer srv2.stop(t)

	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json", "forum", "post", "read", "--account", "alice", "--post", post.ID)
	if code != 0 || !strings.Contains(out, "RFC-001") || !strings.Contains(out, "Agreed with charlie!") {
		t.Fatalf("forum data did not survive server restart: code=%d out=%s err=%s", code, out, errOut)
	}
	out, errOut, code = runCLI(t, userBin, emptyCWD, "", nil,
		"--data-dir", userDataDir, "--json", "group", "messages", "--account", "alice", "--group", pubGroup.ID)
	if code != 0 || !strings.Contains(out, "Boss checking in @alice") {
		t.Fatalf("group messages did not survive server restart: code=%d out=%s err=%s", code, out, errOut)
	}

	// Zero CWD pollution across the entire multi-agent workflow.
	entries, err := os.ReadDir(emptyCWD)
	if err != nil || len(entries) != 0 {
		t.Fatalf("multi-agent E2E polluted CWD: entries=%v err=%v", entries, err)
	}
	_ = fmt.Sprintf("verified %s", post.ID)
}
