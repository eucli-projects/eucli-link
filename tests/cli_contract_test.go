package tests

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
)

func buildBin(t *testing.T, pkg, name string) string {
	t.Helper()
	outDir := t.TempDir()
	binName := name
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(outDir, binName)
	cmd := exec.Command("go", "build", "-o", binPath, pkg)
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s failed: %v\n%s", pkg, err, string(out))
	}
	return binPath
}

func runCLI(t *testing.T, bin, cwd, stdin string, env map[string]string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	baseEnv := os.Environ()
	for k, v := range env {
		baseEnv = append(baseEnv, k+"="+v)
	}
	cmd.Env = baseEnv
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec failed: %v", err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func TestContractThinCLIsZeroTransitiveServerDependency(t *testing.T) {
	for _, pkg := range []string{"./cmd/elink", "./cmd/elink-adm"} {
		cmd := exec.Command("go", "list", "-f", "{{range .Deps}}{{println .}}{{end}}", pkg)
		cmd.Dir = ".."
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go list deps %s failed: %v\n%s", pkg, err, string(out))
		}
		for _, dep := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if strings.Contains(dep, "internal/server") {
				t.Fatalf("thin CLI %s MUST NOT transitively import internal/server, found dep: %s", pkg, dep)
			}
		}
	}
}

func TestContractUserCLIPrinciplesAndNoHiddenServe(t *testing.T) {
	cliBin := buildBin(t, "./cmd/elink", identity.UserCLIBinName)
	emptyCWD := t.TempDir()
	freshDataDir := filepath.Join(t.TempDir(), "elink-data")

	// 1. --version and --version --json report single source of truth version.
	out, _, code := runCLI(t, cliBin, emptyCWD, "", nil, "--version")
	if code != 0 || !strings.Contains(out, exitcode.AppVersion()) {
		t.Fatalf("bad --version: code=%d out=%q", code, out)
	}
	out, _, code = runCLI(t, cliBin, emptyCWD, "", nil, "--version", "--json")
	if code != 0 || !strings.Contains(out, `"version": "`+exitcode.AppVersion()+`"`) {
		t.Fatalf("bad --version --json: code=%d out=%q", code, out)
	}

	// 2. --help concise usage + offline guide topics + unknown guide flags rejected.
	out, _, code = runCLI(t, cliBin, emptyCWD, "", nil, "--help")
	if code != 0 || !strings.Contains(out, "guide") || !strings.Contains(out, "group") || !strings.Contains(out, "forum") || !strings.Contains(out, "inbox") {
		t.Fatalf("bad --help: code=%d out=%q", code, out)
	}
	out, _, code = runCLI(t, cliBin, emptyCWD, "", nil, "guide", "overview")
	if code != 0 || !strings.Contains(out, identity.ServerBinName) {
		t.Fatalf("bad guide overview: code=%d out=%q", code, out)
	}
	_, _, code = runCLI(t, cliBin, emptyCWD, "", nil, "guide", "nonexistent")
	if code != exitcode.NotFound {
		t.Fatalf("expected NotFound (5) for unknown guide topic, got %d", code)
	}
	_, _, code = runCLI(t, cliBin, emptyCWD, "", nil, "guide", "--bad")
	if code != exitcode.InvalidArgument {
		t.Fatalf("expected InvalidArgument (2) for unknown guide flag, got %d", code)
	}

	// 3. Strictly FORBIDS hidden `serve` subcommand inside thin user CLI.
	_, errOut, code := runCLI(t, cliBin, emptyCWD, "", nil, "serve")
	if code != exitcode.InvalidArgument || !strings.Contains(errOut, identity.ServerBinName) {
		t.Fatalf("elink must reject hidden serve: code=%d stderr=%q", code, errOut)
	}

	// 4. Dry-run config set on non-existent dataDir must leave zero directory on disk.
	secretKey := `k&|<>^$"secret-9999`
	out, errOut, code = runCLI(t, cliBin, emptyCWD, secretKey, nil,
		"--data-dir", freshDataDir, "--json",
		"config", "set", "--url", "http://127.0.0.1:18490", "--key-file", "-", "--dry-run")
	if code != 0 {
		t.Fatalf("dry-run config set failed: code=%d out=%s err=%s", code, out, errOut)
	}
	if _, statErr := os.Stat(freshDataDir); !os.IsNotExist(statErr) {
		t.Fatalf("dry-run must NOT create dataDir on disk, statErr=%v", statErr)
	}

	// 5. Real single-server config set via stdin masks plaintext key in output.
	out, errOut, code = runCLI(t, cliBin, emptyCWD, secretKey, nil,
		"--data-dir", freshDataDir, "--json",
		"config", "set", "--url", "http://127.0.0.1:18490", "--key-file", "-")
	if code != 0 {
		t.Fatalf("config set via stdin failed: code=%d out=%s err=%s", code, out, errOut)
	}
	if strings.Contains(out, secretKey) {
		t.Fatalf("config set JSON output must mask plaintext key: %s", out)
	}

	// 6. Value-stealing flag and missing --account (strict no-default-account rule) rejected.
	_, _, code = runCLI(t, cliBin, emptyCWD, "", nil, "--data-dir", "--json", "config", "show")
	if code != exitcode.InvalidArgument {
		t.Fatalf("--data-dir --json must fail fast, got %d", code)
	}
	out, errOut, code = runCLI(t, cliBin, emptyCWD, "", nil, "--data-dir", freshDataDir, "--json", "group", "list")
	if code != exitcode.InvalidArgument {
		t.Fatalf("omitting --account must fail with exit 2 (no implicit default account): code=%d out=%s err=%s", code, out, errOut)
	}
	var errEnv struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &errEnv); err != nil || errEnv.OK || errEnv.Error.Code != "ACCOUNT_REQUIRED" {
		t.Fatalf("expected ACCOUNT_REQUIRED JSON error envelope, got: %s", out)
	}

	// 7. Zero CWD pollution invariant.
	entries, err := os.ReadDir(emptyCWD)
	if err != nil || len(entries) != 0 {
		t.Fatalf("elink polluted CWD: entries=%v err=%v", entries, err)
	}
}

func TestContractAdminCLIPrinciplesAndNoHiddenServe(t *testing.T) {
	admBin := buildBin(t, "./cmd/elink-adm", identity.AdminCLIBinName)
	emptyCWD := t.TempDir()
	freshDataDir := filepath.Join(t.TempDir(), "elink-adm-data")

	// 1. Version, help, guide, and forbidden serve.
	out, _, code := runCLI(t, admBin, emptyCWD, "", nil, "--version")
	if code != 0 || !strings.Contains(out, exitcode.AppVersion()) {
		t.Fatalf("bad admin --version: code=%d out=%q", code, out)
	}
	out, _, code = runCLI(t, admBin, emptyCWD, "", nil, "--help")
	if code != 0 || !strings.Contains(out, "login") || !strings.Contains(out, "sessions") || !strings.Contains(out, "settings") {
		t.Fatalf("bad admin --help: code=%d out=%q", code, out)
	}
	out, _, code = runCLI(t, admBin, emptyCWD, "", nil, "guide", "admin")
	if code != 0 || !strings.Contains(out, identity.AdminCLIBinName) {
		t.Fatalf("bad guide admin: code=%d out=%q", code, out)
	}
	_, errOut, code := runCLI(t, admBin, emptyCWD, "", nil, "serve")
	if code != exitcode.InvalidArgument || !strings.Contains(errOut, identity.ServerBinName) {
		t.Fatalf("elink-adm must reject hidden serve: code=%d stderr=%q", code, errOut)
	}

	// 2. Single-server config set via stdin masks key & omitting --account rejected.
	secretKey := "adm-secret-key-8888"
	out, errOut, code = runCLI(t, admBin, emptyCWD, secretKey, nil,
		"--data-dir", freshDataDir, "--json",
		"config", "set", "--url", "http://127.0.0.1:18490", "--key-file", "-")
	if code != 0 || strings.Contains(out, secretKey) {
		t.Fatalf("admin config set failed or leaked key: code=%d out=%s err=%s", code, out, errOut)
	}
	out, _, code = runCLI(t, admBin, emptyCWD, "", nil, "--data-dir", freshDataDir, "--json", "status")
	if code != exitcode.InvalidArgument || !strings.Contains(out, "ACCOUNT_REQUIRED") {
		t.Fatalf("elink-adm status without --account must return ACCOUNT_REQUIRED (exit 2): code=%d out=%s", code, out)
	}

	// 3. Zero CWD pollution invariant.
	entries, err := os.ReadDir(emptyCWD)
	if err != nil || len(entries) != 0 {
		t.Fatalf("elink-adm polluted CWD: entries=%v err=%v", entries, err)
	}
}
