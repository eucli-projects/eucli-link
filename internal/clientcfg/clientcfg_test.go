package clientcfg

import (
	"path/filepath"
	"strings"
	"testing"

	"eucli-link/internal/datadir"
	"eucli-link/internal/exitcode"
	"eucli-link/internal/identity"
)

func TestSingleServerAndMultiAccountRoster(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cli")
	res, err := datadir.Resolve(datadir.UserCLISpec(), true, dir)
	if err != nil {
		t.Fatal(err)
	}
	st := NewStore(res)

	// Unconfigured single server fails with ConfigInvalid.
	emptyCfg, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := emptyCfg.ResolveTarget(identity.UserCLIBinName, TargetInput{}); exitcode.FromError(err).ExitCode != exitcode.ConfigInvalid {
		t.Fatalf("expected ConfigInvalid when unconfigured, got %v", err)
	}

	// Set single server + dry-run + optimistic lock.
	if _, err := st.SetSingle("http://127.0.0.1:18490", "server-key-123456", nil, true); err != nil {
		t.Fatalf("dry-run SetSingle failed: %v", err)
	}
	cfg, err := st.SetSingle("http://127.0.0.1:18490", "server-key-123456", nil, false)
	if err != nil || cfg.Version != 1 {
		t.Fatalf("SetSingle failed: cfg=%+v err=%v", cfg, err)
	}
	stale := int64(0)
	if _, err := st.SetSingle("http://127.0.0.1:18490", "server-key-999999", &stale, false); exitcode.FromError(err).ExitCode != exitcode.Conflict {
		t.Fatalf("expected Conflict on stale version, got %v", err)
	}

	// Upsert multiple accounts & enforce explicit selection (no default account).
	if _, err := st.UpsertAccount("alice", "acc_1", "tok-alice-9999", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertAccount("bob", "acc_2", "tok-bob-8888", "user"); err != nil {
		t.Fatal(err)
	}
	cfg, err = st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.ResolveAccount(identity.UserCLIBinName, false, ""); exitcode.FromError(err).Code != "ACCOUNT_REQUIRED" {
		t.Fatalf("omitting account must return ACCOUNT_REQUIRED, got %v", err)
	}
	acc, err := cfg.ResolveAccount(identity.UserCLIBinName, true, "ALICE")
	if err != nil || acc.AccountID != "acc_1" {
		t.Fatalf("case-insensitive account lookup failed: acc=%+v err=%v", acc, err)
	}
	for _, m := range cfg.MaskedAccounts() {
		if strings.Contains(m.TokenMasked, "tok-alice") || strings.Contains(m.TokenMasked, "tok-bob") {
			t.Fatalf("token not masked: %+v", m)
		}
	}
}
