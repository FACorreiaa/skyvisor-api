package billing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestVerifyStripeSignature(t *testing.T) {
	t.Parallel()
	payload := []byte(`{"type":"checkout.session.completed"}`)
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	ts := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(payload)
	sig := hex.EncodeToString(mac.Sum(nil))
	header := "t=" + ts + ",v1=" + sig
	if err := verifyStripeSignature(payload, header, secret, now); err != nil {
		t.Fatalf("verifyStripeSignature() error = %v", err)
	}
	if err := verifyStripeSignature(payload, "t="+ts+",v1=deadbeef", secret, now); err == nil {
		t.Fatal("expected invalid signature error")
	}
}
