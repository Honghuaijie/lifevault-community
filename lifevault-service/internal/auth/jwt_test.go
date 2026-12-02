package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestGenerateAndParseJWTUsesAccountIDClaim(t *testing.T) {
	claims := JWTClaims{AccountID: 7}
	token, err := GenerateJWT(strings.Repeat("s", 32), claims, time.Hour)
	if err != nil {
		t.Fatalf("GenerateJWT() error = %v", err)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token parts = %d, want 3", len(parts))
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}

	var rawClaims map[string]any
	if err := json.Unmarshal(payload, &rawClaims); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if _, ok := rawClaims["user_id"]; ok {
		t.Fatal("payload unexpectedly contains user_id")
	}
	if got := int32(rawClaims["account_id"].(float64)); got != claims.AccountID {
		t.Fatalf("payload account_id = %d, want %d", got, claims.AccountID)
	}

	parsed, err := ParseJWT(strings.Repeat("s", 32), token)
	if err != nil {
		t.Fatalf("ParseJWT() error = %v", err)
	}
	if parsed.AccountID != claims.AccountID {
		t.Fatalf("AccountID = %d, want %d", parsed.AccountID, claims.AccountID)
	}
	if parsed.ExpiresAt <= time.Now().Unix() {
		t.Fatalf("ExpiresAt = %d, want future timestamp", parsed.ExpiresAt)
	}
}

func TestParseJWTRejectsMissingOrInvalidAccountID(t *testing.T) {
	secret := strings.Repeat("s", 32)
	cases := []struct {
		name   string
		claims map[string]any
	}{
		{
			name: "missing account_id",
			claims: map[string]any{
				"exp": time.Now().Add(time.Hour).Unix(),
			},
		},
		{
			name: "zero account_id",
			claims: map[string]any{
				"account_id": 0,
				"exp":        time.Now().Add(time.Hour).Unix(),
			},
		},
		{
			name: "negative account_id",
			claims: map[string]any{
				"account_id": -1,
				"exp":        time.Now().Add(time.Hour).Unix(),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token := mustUnsignedJWT(t, secret, tc.claims)
			_, err := ParseJWT(secret, token)
			if !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("ParseJWT() error = %v, want %v", err, ErrInvalidToken)
			}
		})
	}
}

func mustUnsignedJWT(t *testing.T, secret string, claims map[string]any) string {
	t.Helper()

	headerBytes, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	claimsBytes, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}

	headerPart := base64.RawURLEncoding.EncodeToString(headerBytes)
	claimsPart := base64.RawURLEncoding.EncodeToString(claimsBytes)
	signingInput := headerPart + "." + claimsPart
	return signingInput + "." + signHS256(secret, signingInput)
}
