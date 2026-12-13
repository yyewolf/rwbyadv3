package discordproxy

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/env"
)

// The headers Discord's proxy adds to every proxied request.
const (
	sigHeader       = "X-Signature-Ed25519"
	timestampHeader = "X-Signature-Timestamp"
	payloadHeader   = "X-Discord-Proxy-Payload"
)

var (
	// ErrProxyMissing means one of the proxy headers is absent.
	ErrProxyMissing = errors.New("discordproxy: missing proxy headers")
	// ErrProxyTimestamp means the payload's created_at does not equal the
	// X-Signature-Timestamp header.
	ErrProxyTimestamp = errors.New("discordproxy: timestamp mismatch")
	// ErrProxyExpired means the payload's expires_at is in the past.
	ErrProxyExpired = errors.New("discordproxy: payload expired")
	// ErrProxySignature means the payload is unreadable or its signature
	// does not verify against the application's public key.
	ErrProxySignature = errors.New("discordproxy: bad proxy signature")
)

// ProxyPayload is the JSON Discord signs into the proxy payload header.
type ProxyPayload struct {
	CreatedAt int64 `json:"created_at"`
	ExpiresAt int64 `json:"expires_at"`
	// Raw keeps the whole payload, including the request's user context.
	Raw map[string]any `json:"-"`
}

// VerifyProxy checks the three Discord proxy headers of a request against the
// application's public key: the payload is base64-encoded JSON, signed with
// ed25519 over its decoded bytes. Discord's docs disagree on the signature's
// encoding (base64 in the JS sample, hex in the Python one): a 128-character
// signature is read as hex, anything else as base64.
//
// The returned error wraps one of ErrProxyMissing, ErrProxyTimestamp,
// ErrProxyExpired or ErrProxySignature.
func VerifyProxy(pub ed25519.PublicKey, h http.Header, now time.Time) (*ProxyPayload, error) {
	sig := h.Get(sigHeader)
	timestamp := h.Get(timestampHeader)
	encodedPayload := h.Get(payloadHeader)
	if sig == "" || timestamp == "" || encodedPayload == "" {
		return nil, fmt.Errorf("%w: one of %s, %s or %s is absent", ErrProxyMissing, sigHeader, timestampHeader, payloadHeader)
	}

	payload, err := base64.StdEncoding.DecodeString(encodedPayload)
	if err != nil {
		return nil, fmt.Errorf("%w: can't decode the payload: %w", ErrProxySignature, err)
	}

	decoded := ProxyPayload{}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return nil, fmt.Errorf("%w: can't parse the payload: %w", ErrProxySignature, err)
	}
	if err := json.Unmarshal(payload, &decoded.Raw); err != nil {
		return nil, fmt.Errorf("%w: can't parse the payload: %w", ErrProxySignature, err)
	}

	if strconv.FormatInt(decoded.CreatedAt, 10) != timestamp {
		return nil, fmt.Errorf("%w: created_at %d, header %s", ErrProxyTimestamp, decoded.CreatedAt, timestamp)
	}

	if decoded.ExpiresAt < now.Unix() {
		return nil, fmt.Errorf("%w: expires_at %d, now %d", ErrProxyExpired, decoded.ExpiresAt, now.Unix())
	}

	var signature []byte
	if len(sig) == 2*ed25519.SignatureSize {
		signature, err = hex.DecodeString(sig)
	} else {
		signature, err = base64.StdEncoding.DecodeString(sig)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: can't decode the signature: %w", ErrProxySignature, err)
	}

	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, payload, signature) {
		return nil, fmt.Errorf("%w: ed25519 verification failed", ErrProxySignature)
	}

	return &decoded, nil
}

// RequireProxy guards a handler with the Discord proxy signature check, for
// requests of the Activity.
//
// Discord calls proxy authentication optional and does not sign every
// request: preprod's proxy sends none of the headers. A request without them
// goes through, and the session checks behind it still apply; one that
// carries them must verify, so a forged or expired payload is refused.
//
// The public key is parsed once, at startup. A key that is not valid hex is
// logged once, and then every signed request is refused.
func RequireProxy(cfg *env.Config) func(http.Handler) http.Handler {
	pub, err := hex.DecodeString(cfg.Discord.App.PublicKey)
	if len(cfg.Discord.App.PublicKey) > 0 && (err != nil || len(pub) != ed25519.PublicKeySize) {
		slog.Error("DISCORD_APP_PUBLIC_KEY is not a 32-byte hex key: the Activity API will refuse every signed request.", "err", err)
		pub = nil
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if _, err := VerifyProxy(pub, r.Header, time.Now()); err != nil && !errors.Is(err, ErrProxyMissing) {
				slog.Warn("Refused a request with a bad Discord proxy signature.", "err", err)
				unauthorized(rw)
				return
			}

			next.ServeHTTP(rw, r)
		})
	}
}

func unauthorized(rw http.ResponseWriter) {
	http.Error(rw, "unauthorized", http.StatusUnauthorized)
}
