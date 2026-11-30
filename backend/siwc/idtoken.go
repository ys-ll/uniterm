package siwc

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"time"
)

const openAIIssuer = "https://auth.openai.com"

type Identity struct {
	Subject string
	Email   string
	Name    string
}

type jwksDocument struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	KeyType  string `json:"kty"`
	Use      string `json:"use"`
	Alg      string `json:"alg"`
	KeyID    string `json:"kid"`
	Modulus  string `json:"n"`
	Exponent string `json:"e"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type idTokenClaims struct {
	Issuer          string          `json:"iss"`
	Subject         string          `json:"sub"`
	Audience        json.RawMessage `json:"aud"`
	AuthorizedParty string          `json:"azp"`
	ExpiresAt       int64           `json:"exp"`
	NotBefore       int64           `json:"nbf"`
	IssuedAt        int64           `json:"iat"`
	Nonce           string          `json:"nonce"`
	Email           string          `json:"email"`
	Name            string          `json:"name"`
}

// VerifyIDToken validates the OpenAI ID-token signature and the OIDC claims
// required by the local public-client flow. Pass a nonce for an authorization
// code response; refresh responses have no new nonce and pass an empty value.
// Errors are intentionally generic; token contents and provider response bodies
// must never reach logs or UI.
func VerifyIDToken(ctx context.Context, jwksURL string, client *http.Client, rawToken, audience, nonce string, now time.Time) (Identity, error) {
	if rawToken == "" || audience == "" || client == nil {
		return Identity{}, errors.New("invalid ChatGPT ID token validation input")
	}
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 {
		return Identity{}, errors.New("invalid ChatGPT ID token")
	}
	decode := base64.RawURLEncoding.DecodeString
	headerJSON, err := decode(parts[0])
	if err != nil {
		return Identity{}, errors.New("invalid ChatGPT ID token")
	}
	var header jwtHeader
	if json.Unmarshal(headerJSON, &header) != nil || header.Alg != "RS256" || header.Kid == "" {
		return Identity{}, errors.New("unsupported ChatGPT ID token signing method")
	}
	claimsJSON, err := decode(parts[1])
	if err != nil {
		return Identity{}, errors.New("invalid ChatGPT ID token")
	}
	var claims idTokenClaims
	if json.Unmarshal(claimsJSON, &claims) != nil {
		return Identity{}, errors.New("invalid ChatGPT ID token claims")
	}
	signature, err := decode(parts[2])
	if err != nil {
		return Identity{}, errors.New("invalid ChatGPT ID token signature")
	}

	key, err := getSigningKey(ctx, client, jwksURL, header.Kid)
	if err != nil {
		return Identity{}, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature); err != nil {
		return Identity{}, errors.New("ChatGPT ID token signature verification failed")
	}
	if claims.Issuer != openAIIssuer || claims.Subject == "" || (nonce != "" && claims.Nonce != nonce) {
		return Identity{}, errors.New("ChatGPT ID token identity validation failed")
	}
	if !audienceContains(claims.Audience, audience) || (claims.AuthorizedParty != "" && claims.AuthorizedParty != audience) {
		return Identity{}, errors.New("ChatGPT ID token audience validation failed")
	}
	if claims.ExpiresAt == 0 {
		return Identity{}, errors.New("ChatGPT ID token has no expiration")
	}
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.Unix()
	const clockSkew = int64(30)
	if claims.ExpiresAt <= nowUnix-clockSkew || (claims.NotBefore != 0 && claims.NotBefore > nowUnix+clockSkew) || (claims.IssuedAt != 0 && claims.IssuedAt > nowUnix+clockSkew) {
		return Identity{}, errors.New("ChatGPT ID token is outside its validity period")
	}
	return Identity{Subject: claims.Subject, Email: claims.Email, Name: claims.Name}, nil
}

func getSigningKey(ctx context.Context, client *http.Client, endpoint, kid string) (*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("unable to retrieve ChatGPT signing keys")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("unable to retrieve ChatGPT signing keys")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("unable to retrieve ChatGPT signing keys")
	}
	var doc jwksDocument
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1024*1024)).Decode(&doc); err != nil {
		return nil, errors.New("invalid ChatGPT signing keys")
	}
	for _, candidate := range doc.Keys {
		if candidate.KeyID != kid || candidate.KeyType != "RSA" || (candidate.Use != "" && candidate.Use != "sig") || (candidate.Alg != "" && candidate.Alg != "RS256") {
			continue
		}
		modulusBytes, errN := base64.RawURLEncoding.DecodeString(candidate.Modulus)
		exponentBytes, errE := base64.RawURLEncoding.DecodeString(candidate.Exponent)
		if errN != nil || errE != nil || len(exponentBytes) == 0 || len(exponentBytes) > 4 {
			return nil, errors.New("invalid ChatGPT signing key")
		}
		exponent := new(big.Int).SetBytes(exponentBytes)
		if !exponent.IsInt64() || exponent.Int64() < 3 {
			return nil, errors.New("invalid ChatGPT signing key")
		}
		key := &rsa.PublicKey{N: new(big.Int).SetBytes(modulusBytes), E: int(exponent.Int64())}
		if key.N.BitLen() < 2048 {
			return nil, errors.New("invalid ChatGPT signing key")
		}
		return key, nil
	}
	return nil, errors.New("ChatGPT signing key not found")
}

func audienceContains(raw json.RawMessage, expected string) bool {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return single == expected
	}
	var multiple []string
	if json.Unmarshal(raw, &multiple) != nil {
		return false
	}
	for _, candidate := range multiple {
		if candidate == expected {
			return true
		}
	}
	return false
}
