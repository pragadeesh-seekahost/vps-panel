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

func TestList(t *testing.T) {
	ed, err := Parse("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl laptop")
	if err != nil {
		t.Fatal(err)
	}
	file := "# root's keys\n\n" + ed.Line + "\nnot a key at all\n" +
		`from="203.0.113.0/24",no-pty ` + ed.Line[:strings.LastIndex(ed.Line, " ")] + " backup\n"
	keys := List([]byte(file))
	if len(keys) != 2 || keys[0].Comment != "laptop" || keys[1].Comment != "backup" || keys[1].Fingerprint != ed.Fingerprint || keys[0].Type != "ssh-ed25519" {
		t.Fatalf("%+v", keys)
	}
	if got := List(nil); got == nil || len(got) != 0 {
		t.Fatalf("empty file: %#v", got)
	}
}
