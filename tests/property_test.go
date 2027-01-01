package tests

import (
	"math/rand"
	"path/filepath"
	"strings"
	"testing"

	"eucli-link/internal/clientcfg"
	"eucli-link/internal/datadir"
	"eucli-link/internal/server"
)

func TestPropertyMaskKeyNeverLeaksFullSecret(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_!@#$"
	for i := 0; i < 120; i++ {
		n := 8 + rng.Intn(40)
		var sb strings.Builder
		for j := 0; j < n; j++ {
			sb.WriteByte(alphabet[rng.Intn(len(alphabet))])
		}
		secret := sb.String()
		masked := clientcfg.MaskKey(secret)
		if strings.Contains(masked, secret) {
			t.Fatalf("MaskKey leaked full secret: secret=%q masked=%q", secret, masked)
		}
		if !strings.HasPrefix(masked, "****") {
			t.Fatalf("MaskKey missing mask prefix: %q", masked)
		}
	}
}

func TestPropertyAccountRosterAndExplicitSelection(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	res, err := datadir.Resolve(datadir.UserCLISpec(), true, dir)
	if err != nil {
		t.Fatal(err)
	}
	st := clientcfg.NewStore(res)
	if _, err := st.SetSingle("http://127.0.0.1:18490", "secret-server-key", nil, false); err != nil {
		t.Fatal(err)
	}

	names := []string{"alpha", "beta", "gamma", "delta"}
	for idx, u := range names {
		tok := "tok-" + u + "-0123456789abcdef"
		if _, err := st.UpsertAccount(u, "acc_"+u, tok, "user"); err != nil {
			t.Fatalf("UpsertAccount %s failed: %v", u, err)
		}
		cfg, err := st.Load()
		if err != nil {
			t.Fatal(err)
		}
		if len(cfg.MaskedAccounts()) != idx+1 {
			t.Fatalf("expected %d accounts, got %d", idx+1, len(cfg.MaskedAccounts()))
		}
		for _, ma := range cfg.MaskedAccounts() {
			if strings.Contains(ma.TokenMasked, tok) {
				t.Fatalf("masked account leaked raw token: %+v", ma)
			}
		}
	}
}

func TestPropertyMentionExtractionDeterministicAndSafe(t *testing.T) {
	samples := []string{
		"hello @alice and @bob!",
		"duplicate @alice @ALICE @alice",
		"email foo@bar.com must not match @bar.com but @charlie_1 should",
		"@lead-agent please check @sub.agent",
		"no mentions here @ @@ @-bad",
	}
	for _, s := range samples {
		a := server.ExtractMentions(s)
		b := server.ExtractMentions(s)
		if strings.Join(a, ",") != strings.Join(b, ",") {
			t.Fatalf("non-deterministic mention extraction for %q: %v vs %v", s, a, b)
		}
		seen := map[string]bool{}
		for _, m := range a {
			if seen[m] {
				t.Fatalf("duplicate mention %q in %q", m, s)
			}
			seen[m] = true
		}
	}
}
