package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected hash format %q", h)
	}
	if ok, err := VerifyPassword("correct horse battery staple", h); !ok || err != nil {
		t.Fatalf("correct password rejected: %v", err)
	}
	if ok, _ := VerifyPassword("correct horse battery stapler", h); ok {
		t.Fatal("wrong password accepted")
	}
	h2, _ := HashPassword("correct horse battery staple")
	if h == h2 {
		t.Fatal("hashes are not salted")
	}
}

func TestPasswordPolicy(t *testing.T) {
	bad := []string{"short", "aaaaaaaaaaaaaaaa", "owner@example.com", "Password1234", "abababababab"}
	for _, p := range bad {
		if CheckPasswordPolicy(p, "owner@example.com") == nil {
			t.Errorf("%q accepted", p)
		}
	}
	if err := CheckPasswordPolicy("tidy-lamp-orbit-91", "owner@example.com"); err != nil {
		t.Errorf("good password rejected: %v", err)
	}
}

// RFC 6238 Appendix B test vectors (SHA-1, secret "12345678901234567890").
func TestTOTPVectors(t *testing.T) {
	secret := b32.EncodeToString([]byte("12345678901234567890"))
	vectors := map[int64]string{59: "94287082", 1111111109: "07081804", 1234567890: "89005924", 2000000000: "69279037"}
	for ts, want8 := range vectors {
		got, err := TOTPCode(secret, ts/30)
		if err != nil {
			t.Fatal(err)
		}
		if got != want8[2:] { // we use 6 digits; RFC lists 8
			t.Errorf("t=%d: got %s, want %s", ts, got, want8[2:])
		}
	}
}

func TestVerifyTOTPSkewAndReplay(t *testing.T) {
	secret, _ := NewTOTPSecret()
	now := time.Unix(1_800_000_000, 0)
	code, _ := TOTPCode(secret, TOTPStep(now)-1)
	step, ok := VerifyTOTP(secret, code, now, 0)
	if !ok || step != TOTPStep(now)-1 {
		t.Fatal("previous-step code rejected")
	}
	if _, ok := VerifyTOTP(secret, code, now, step); ok {
		t.Fatal("replayed code accepted")
	}
	old, _ := TOTPCode(secret, TOTPStep(now)-3)
	if _, ok := VerifyTOTP(secret, old, now, 0); ok {
		t.Fatal("code from 90s ago accepted")
	}
	if _, ok := VerifyTOTP(secret, "12345", now, 0); ok {
		t.Fatal("short code accepted")
	}
}

func TestHumanCode(t *testing.T) {
	c := newHumanCode(4, 4)
	if len(c) != 19 || strings.Count(c, "-") != 3 {
		t.Fatalf("bad code %q", c)
	}
	if normalizeCode(" K7MQ-2WZA ") != "k7mq2wza" {
		t.Fatal("normalize")
	}
}

func TestLimiterKey(t *testing.T) {
	if limiterKey("2001:db8:1:2:aaaa::1") != limiterKey("2001:db8:1:2:bbbb::9") {
		t.Fatal("addresses in one /64 must share a bucket")
	}
	if limiterKey("2001:db8:1:2::1") == limiterKey("2001:db8:1:3::1") {
		t.Fatal("different /64s must not share a bucket")
	}
	if limiterKey("203.0.113.9") != "203.0.113.9" {
		t.Fatal("IPv4 keys must be the address")
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, time.Minute)
	now := time.Unix(0, 0)
	l.now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if ok, _ := l.Allow("k"); !ok {
			t.Fatal("within capacity refused")
		}
	}
	ok, wait := l.Allow("k")
	if ok || wait <= 0 || wait > time.Minute {
		t.Fatalf("over capacity: ok=%v wait=%v", ok, wait)
	}
	now = now.Add(time.Minute)
	if ok, _ := l.Allow("k"); !ok {
		t.Fatal("token not refilled")
	}
}

func TestLeakedPasswordList(t *testing.T) {
	if !isCommonPassword("QWERTYUIOPASDFGHJKL") && !isCommonPassword("1q2w3e4r5t6y") {
		t.Fatal("well-known leaked passwords not found")
	}
	if len(commonSet) < 40000 {
		t.Fatalf("list has only %d entries", len(commonSet))
	}
	if isCommonPassword("tidy-lamp-orbit-91") {
		t.Fatal("unrelated password flagged")
	}
}
