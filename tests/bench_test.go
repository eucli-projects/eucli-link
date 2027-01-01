package tests

import (
	"strings"
	"testing"

	"eucli-link/internal/server"
)

func BenchmarkVerifyBearerHeader(b *testing.B) {
	key := strings.Repeat("0123456789abcdef", 4)
	hdr := "Bearer " + key
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !server.VerifyBearerHeader(key, hdr) {
			b.Fatal("expected valid bearer")
		}
	}
}

func BenchmarkExtractMentions(b *testing.B) {
	sample := "Hey @alice and @bob, please review @charlie's RFC with @delta-1!"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = server.ExtractMentions(sample)
	}
}
