package siwc

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVerifyIDTokenValidatesSignatureAndOIDCClaims(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{rsaJWK(privateKey, "test-key")}})
	}))
	defer jwks.Close()

	token := signTestIDToken(t, privateKey, map[string]any{
		"iss": "https://auth.openai.com", "sub": "subject-1", "aud": "client-1",
		"exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": "nonce-1",
		"email": "user@example.com", "name": "Test User",
	})
	identity, err := VerifyIDToken(context.Background(), jwks.URL, jwks.Client(), token, "client-1", "nonce-1", now)
	if err != nil {
		t.Fatal(err)
	}
	if identity.Subject != "subject-1" || identity.Email != "user@example.com" || identity.Name != "Test User" {
		t.Fatalf("identity = %#v", identity)
	}
}

func TestVerifyIDTokenRejectsInvalidClaims(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{rsaJWK(privateKey, "test-key")}})
	}))
	defer jwks.Close()

	cases := []struct {
		name     string
		claims   map[string]any
		audience string
		nonce    string
	}{
		{"wrong issuer", map[string]any{"iss": "https://evil.example", "sub": "s", "aud": "client", "exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": "n"}, "client", "n"},
		{"wrong audience", map[string]any{"iss": "https://auth.openai.com", "sub": "s", "aud": "other", "exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": "n"}, "client", "n"},
		{"expired", map[string]any{"iss": "https://auth.openai.com", "sub": "s", "aud": "client", "exp": now.Add(-time.Minute).Unix(), "iat": now.Unix(), "nonce": "n"}, "client", "n"},
		{"wrong nonce", map[string]any{"iss": "https://auth.openai.com", "sub": "s", "aud": "client", "exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": "other"}, "client", "n"},
		{"missing subject", map[string]any{"iss": "https://auth.openai.com", "aud": "client", "exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": "n"}, "client", "n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token := signTestIDToken(t, privateKey, tc.claims)
			if _, err := VerifyIDToken(context.Background(), jwks.URL, jwks.Client(), token, tc.audience, tc.nonce, now); err == nil {
				t.Fatal("VerifyIDToken accepted invalid claims")
			}
		})
	}
}

func signTestIDToken(t *testing.T, privateKey *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "test-key", "typ": "JWT"})
	payload, _ := json.Marshal(claims)
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func rsaJWK(privateKey *rsa.PrivateKey, kid string) map[string]string {
	return map[string]string{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": kid,
		"n": base64.RawURLEncoding.EncodeToString(privateKey.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString([]byte{byte(privateKey.E >> 16), byte(privateKey.E >> 8), byte(privateKey.E)}),
	}
}
