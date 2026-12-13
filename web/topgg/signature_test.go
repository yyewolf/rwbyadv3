package topgg

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"
)

const testSecret = "whs_test"

func sign(t *testing.T, secret, ts string, body []byte) string {
	t.Helper()
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return fmt.Sprintf("t=%s,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestVerifySignature(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	ts := fmt.Sprint(now.Unix())
	body := []byte(`{"type":"vote.create"}`)

	cases := []struct {
		name   string
		secret string
		header string
		body   []byte
		ok     bool
	}{
		{"valid", testSecret, sign(t, testSecret, ts, body), body, true},
		{"wrong secret", testSecret, sign(t, "whs_other", ts, body), body, false},
		{"tampered body", testSecret, sign(t, testSecret, ts, body), []byte(`{"type":"vote.create "}`), false},
		{"empty secret", "", sign(t, "", ts, body), body, false},
		{"missing header", testSecret, "", body, false},
		{"no v1", testSecret, "t=" + ts, body, false},
		{"not hex", testSecret, "t=" + ts + ",v1=zz", body, false},
		{"too old", testSecret, sign(t, testSecret, fmt.Sprint(now.Add(-6*time.Minute).Unix()), body), body, false},
		{"too far ahead", testSecret, sign(t, testSecret, fmt.Sprint(now.Add(6*time.Minute).Unix()), body), body, false},
		{"bad timestamp", testSecret, sign(t, testSecret, "abc", body), body, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := verifySignature(c.secret, c.header, c.body, now)
			if c.ok && err != nil {
				t.Fatalf("want valid, got %v", err)
			}
			if !c.ok && err == nil {
				t.Fatal("want an error, got nil")
			}
		})
	}
}
