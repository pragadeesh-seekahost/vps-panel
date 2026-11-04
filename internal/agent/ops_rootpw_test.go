package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

// Ubuntu's default (yescrypt j9T) and the older sha512crypt format.
const (
	yescryptTest5 = "$y$j9T$fqIAg4Vpv9o1MKgWMnyax.$BxkUx27fLJlPOfyIfNEBPzjrDQ95LXKgN5OJii3GL7."
	sha512Hash    = "$6$abcdefgh$9ka0Rb6fl5YA2JAvsRoDnCHKuMeEkNcSJ/MjRgBkPJXCQXBQP6zMH2d4nt59uJvthaWzr3ynS9rku09RUwxSY/"
)

func shadowFile(t *testing.T, rootHash string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "shadow")
	body := "daemon:*:19000:0:99999:7:::\nroot:" + rootHash + ":19000:0:99999:7:::\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRootPasswordVerify(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name, hash, good string
	}{
		{"yescrypt", yescryptTest5, "test5"},
		{"sha512crypt", sha512Hash, "Correct-Horse-9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rp := &RootPassword{ShadowPath: shadowFile(t, tc.hash), minDelay: time.Millisecond}
			c := startAgentWith(t, &fakeSystemd{}, rp, self())
			var st agentproto.RootPasswordStatus
			if err := c.Call(ctx, agentproto.OpRootPasswordStatus, nil, &st); err != nil || !st.Available {
				t.Fatalf("status: %+v %v", st, err)
			}
			var res agentproto.RootPasswordVerifyResult
			if err := c.Call(ctx, agentproto.OpRootPasswordVerify, agentproto.RootPasswordVerifyParams{Password: tc.good}, &res); err != nil || !res.Valid {
				t.Fatalf("correct password: %+v %v", res, err)
			}
			if err := c.Call(ctx, agentproto.OpRootPasswordVerify, agentproto.RootPasswordVerifyParams{Password: tc.good + "x"}, &res); err != nil || res.Valid {
				t.Fatalf("wrong password: %+v %v", res, err)
			}
		})
	}
}

func TestRootPasswordLockedOrKeyOnly(t *testing.T) {
	ctx := context.Background()
	for _, h := range []string{"*", "!", "!" + yescryptTest5, "", "$1$oldmd5$xxxx"} {
		rp := &RootPassword{ShadowPath: shadowFile(t, h), minDelay: time.Millisecond}
		c := startAgentWith(t, &fakeSystemd{}, rp, self())
		var st agentproto.RootPasswordStatus
		if err := c.Call(ctx, agentproto.OpRootPasswordStatus, nil, &st); err != nil || st.Available {
			t.Fatalf("hash %q: status %+v %v", h, st, err)
		}
		err := c.Call(ctx, agentproto.OpRootPasswordVerify, agentproto.RootPasswordVerifyParams{Password: "test5"}, nil)
		if code := agentCode(t, err); code != agentproto.CodeNotFound {
			t.Fatalf("hash %q: verify code %s", h, code)
		}
	}
}

func TestRootPasswordValidation(t *testing.T) {
	rp := &RootPassword{ShadowPath: shadowFile(t, yescryptTest5), minDelay: time.Millisecond}
	c := startAgentWith(t, &fakeSystemd{}, rp, self())
	for _, pw := range []string{"", "a\nb", string(make([]byte, 2000))} {
		err := c.Call(context.Background(), agentproto.OpRootPasswordVerify, agentproto.RootPasswordVerifyParams{Password: pw}, nil)
		if code := agentCode(t, err); code != agentproto.CodeInvalidParams {
			t.Fatalf("password len %d: code %s", len(pw), code)
		}
	}
}

func TestRootPasswordIsThrottled(t *testing.T) {
	rp := &RootPassword{ShadowPath: shadowFile(t, sha512Hash), minDelay: 200 * time.Millisecond}
	ctx := context.Background()
	start := time.Now()
	for i := 0; i < 3; i++ {
		rp.Verify(ctx, "nope")
	}
	if time.Since(start) < 400*time.Millisecond {
		t.Fatal("verifications are not spaced out")
	}
}
