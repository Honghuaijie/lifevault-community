package auth

import "testing"

func TestRefreshTokenStoresOnlyHash(t *testing.T) {
	raw, hash, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if raw == hash || len(hash) != 64 {
		t.Fatalf("unsafe token values raw=%q hash=%q", raw, hash)
	}
	if HashRefreshToken(raw) != hash {
		t.Fatal("hash mismatch")
	}
}
