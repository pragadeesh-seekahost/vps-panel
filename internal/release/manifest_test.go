package release

import "testing"

func TestVersionCompare(t *testing.T) {
	order := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.2.0", "2.0.0"}
	for i := 0; i < len(order)-1; i++ {
		a, _ := ParseVersion(order[i])
		b, err := ParseVersion(order[i+1])
		if err != nil {
			t.Fatal(err)
		}
		if a.Compare(b) != -1 || b.Compare(a) != 1 {
			t.Errorf("%s should sort before %s", order[i], order[i+1])
		}
	}
	for _, bad := range []string{"1.2", "1.2.x", "01.2.3", "", "1.2.3.4", "+1.2.3", "1.2.3-", "1.2.3-a..b", "1.2.3-01", "1.2.3-a_b"} {
		if _, err := ParseVersion(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if !Newer("0.1.0", "0.0.0-dev") || Newer("0.0.0-dev", "0.1.0") || Newer("1.0.0", "1.0.0") {
		t.Fatal("Newer")
	}
}

func TestVersionBuildMetadataIsIgnored(t *testing.T) {
	v, err := ParseVersion("1.2.3+build-7")
	if err != nil || v.String() != "1.2.3" {
		t.Fatalf("%v %v", v, err)
	}
}

func FuzzVersion(f *testing.F) {
	for _, s := range []string{"1.0.0-beta.1", "v2.3.4-rc.1+x", "1.0.0-alpha.beta", "0.0.0-dev", "1.0.0-1.a-b"} {
		f.Add(s, "1.0.0-beta.2")
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		va, err := ParseVersion(a)
		if err != nil {
			return
		}
		if again, err := ParseVersion(va.String()); err != nil || again != va {
			t.Fatalf("%q is %q, reads back as %+v (%v)", a, va, again, err)
		}
		vb, err := ParseVersion(b)
		if err != nil {
			return
		}
		if c := va.Compare(vb); c != -vb.Compare(va) || (c == 0) != (va == vb) {
			t.Fatalf("%q vs %q: %d, %d", va, vb, c, vb.Compare(va))
		}
	})
}

func TestValidChannel(t *testing.T) {
	for _, ok := range []string{"stable", "beta", "edge-2"} {
		if !ValidChannel(ok) {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", "Stable", "../x", "a/b", "stable.json"} {
		if ValidChannel(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}
