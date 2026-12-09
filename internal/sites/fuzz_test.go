package sites

import (
	"testing"

	"github.com/pragadeesh-seekahost/vps-panel/internal/stack"
)

func FuzzNormalizeDomain(f *testing.F) {
	for _, s := range []string{"Example.COM", "https://shop.example.com:8443/x?y", "café.fr", "xn--caf-dma.fr", " www.example.com. ", "münchen.de/", "a..b", "ｅｘａｍｐｌｅ.com", "😀.example"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		d, err := NormalizeDomain(in)
		if err != nil {
			return
		}
		if err := stack.ValidDomain(d); err != nil {
			t.Fatalf("%q gives %q: %v", in, d, err)
		}
		if again, err := NormalizeDomain(d); err != nil || again != d {
			t.Fatalf("%q gives %q, then %q (%v)", in, d, again, err)
		}
		if back, err := NormalizeDomain(display(d)); err != nil || back != d {
			t.Fatalf("%q shown as %q reads back as %q (%v)", d, display(d), back, err)
		}
	})
}
