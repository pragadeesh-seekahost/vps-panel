package sshkeys

import (
	"strings"
	"testing"
)

func FuzzParse(f *testing.F) {
	f.Add("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl laptop")
	f.Add(`command="sh" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl x`)
	f.Add("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl \x1b[31mred\u202e")
	f.Fuzz(func(t *testing.T, text string) {
		k, err := Parse(text)
		if err != nil {
			return
		}
		if strings.ContainsFunc(k.Line, func(r rune) bool { return r < 0x20 || r >= 0x7f }) {
			t.Fatalf("%q saved as %q", text, k.Line)
		}
		if again, err := Parse(k.Line); err != nil || again != k {
			t.Fatalf("%q saved as %+v, read back as %+v (%v)", text, k, again, err)
		}
	})
}
