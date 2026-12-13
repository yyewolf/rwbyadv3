package discordproxy

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

const proxyNowUnix int64 = 1700000000

// proxyPayload is a signed Discord proxy payload: the created_at matches the
// X-Signature-Timestamp header signedHeaders sets.
func proxyPayload(t *testing.T) []byte {
	t.Helper()
	return []byte(`{"created_at":1700000000,"expires_at":1700003600,"user":{"id":"42"}}`)
}

func signedHeaders(t *testing.T, priv ed25519.PrivateKey, payload []byte, hexSig bool) http.Header {
	t.Helper()

	sig := ed25519.Sign(priv, payload)
	encoded := base64.StdEncoding.EncodeToString(sig)
	if hexSig {
		encoded = hex.EncodeToString(sig)
	}

	h := http.Header{}
	h.Set("X-Signature-Ed25519", encoded)
	h.Set("X-Signature-Timestamp", strconv.FormatInt(proxyNowUnix, 10))
	h.Set("X-Discord-Proxy-Payload", base64.StdEncoding.EncodeToString(payload))
	return h
}

func generateKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func TestVerifyProxyAcceptsHexAndBase64(t *testing.T) {
	pub, priv := generateKey(t)
	payload := proxyPayload(t)
	now := time.Unix(proxyNowUnix, 0)

	for _, hexSig := range []bool{true, false} {
		payload, err := VerifyProxy(pub, signedHeaders(t, priv, payload, hexSig), now)
		if err != nil {
			t.Fatalf("hex signature: %v: err = %v", hexSig, err)
		}
		if payload.CreatedAt != 1700000000 {
			t.Fatalf("hex signature: %v: CreatedAt = %d, want 1700000000", hexSig, payload.CreatedAt)
		}
		if payload.ExpiresAt != 1700003600 {
			t.Fatalf("hex signature: %v: ExpiresAt = %d, want 1700003600", hexSig, payload.ExpiresAt)
		}
		if payload.Raw["user"].(map[string]any)["id"] != "42" {
			t.Fatalf("hex signature: %v: Raw user id = %v, want 42", hexSig, payload.Raw["user"])
		}
	}
}

func TestVerifyProxyTimestampMismatch(t *testing.T) {
	pub, priv := generateKey(t)
	payload := proxyPayload(t)
	now := time.Unix(proxyNowUnix, 0)

	h := signedHeaders(t, priv, payload, true)
	h.Set("X-Signature-Timestamp", "1700000001")

	_, err := VerifyProxy(pub, h, now)
	if !errors.Is(err, ErrProxyTimestamp) {
		t.Fatalf("err = %v, want ErrProxyTimestamp", err)
	}
}

func TestVerifyProxyExpired(t *testing.T) {
	pub, priv := generateKey(t)
	now := time.Unix(proxyNowUnix, 0)
	payload := []byte(`{"created_at":1700000000,"expires_at":1699999999}`)

	_, err := VerifyProxy(pub, signedHeaders(t, priv, payload, true), now)
	if !errors.Is(err, ErrProxyExpired) {
		t.Fatalf("err = %v, want ErrProxyExpired", err)
	}
}

func TestVerifyProxyBadSignature(t *testing.T) {
	pub, priv := generateKey(t)
	payload := proxyPayload(t)
	now := time.Unix(proxyNowUnix, 0)

	// The signature is over the original payload, the request carries a
	// payload with one byte flipped (a "2" became a "3"): still valid JSON,
	// so the failure is the signature's.
	flipped := proxyPayload(t)
	flipped[len(flipped)-2] ^= 1

	h := signedHeaders(t, priv, payload, true)
	h.Set("X-Discord-Proxy-Payload", base64.StdEncoding.EncodeToString(flipped))

	_, err := VerifyProxy(pub, h, now)
	if !errors.Is(err, ErrProxySignature) {
		t.Fatalf("err = %v, want ErrProxySignature", err)
	}
}

func TestVerifyProxyMissingHeaders(t *testing.T) {
	pub, priv := generateKey(t)
	payload := proxyPayload(t)
	now := time.Unix(proxyNowUnix, 0)

	for _, header := range []string{
		"X-Signature-Ed25519",
		"X-Signature-Timestamp",
		"X-Discord-Proxy-Payload",
	} {
		h := signedHeaders(t, priv, payload, true)
		h.Del(header)

		_, err := VerifyProxy(pub, h, now)
		if !errors.Is(err, ErrProxyMissing) {
			t.Fatalf("without %s: err = %v, want ErrProxyMissing", header, err)
		}
	}
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	})
}

func TestRequireProxyDevWithoutKey(t *testing.T) {
	cfg := &env.Config{Mode: values.Dev}

	h := RequireProxy(cfg)(okHandler())

	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, httptest.NewRequest(http.MethodGet, "/", nil))
	if rw.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rw.Code)
	}
}

func TestRequireProxyProdWithoutHeaders(t *testing.T) {
	pub, _ := generateKey(t)
	cfg := &env.Config{Mode: values.Preprod}
	cfg.Discord.App.PublicKey = hex.EncodeToString(pub)

	h := RequireProxy(cfg)(okHandler())

	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, httptest.NewRequest(http.MethodGet, "/", nil))
	if rw.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rw.Code)
	}
}

func TestRequireProxyDevLocalBrowser(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(nil)
	cfg := &env.Config{Mode: values.Dev}
	cfg.Discord.App.PublicKey = hex.EncodeToString(pub)
	h := RequireProxy(cfg)(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusTeapot) }))

	for host, want := range map[string]int{
		"localhost:8080":             http.StatusTeapot,
		"127.0.0.1:8080":             http.StatusTeapot,
		"home2.goby-beaufort.ts.net": http.StatusUnauthorized,
	} {
		r := httptest.NewRequest(http.MethodGet, "/apis/activity/config", nil)
		r.Host = host
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, r)
		if rw.Code != want {
			t.Errorf("host %s: got %d, want %d", host, rw.Code, want)
		}
	}
}
