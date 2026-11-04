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
	for _, bad := range []string{"1.2", "1.2.x", "01.2.3", "", "1.2.3.4"} {
		if _, err := ParseVersion(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if !Newer("0.1.0", "0.0.0-dev") || Newer("0.0.0-dev", "0.1.0") || Newer("1.0.0", "1.0.0") {
		t.Fatal("Newer")
	}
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
