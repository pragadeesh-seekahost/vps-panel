package auth

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
)

//go:embed data/common-passwords.txt.gz
var commonPasswordsGz []byte

var (
	commonOnce sync.Once
	commonSet  map[string]struct{}
)

// isCommonPassword reports whether password (case-insensitively) appears in
// the embedded list of leaked passwords. The list loads on first use.
func isCommonPassword(password string) bool {
	commonOnce.Do(func() {
		commonSet = map[string]struct{}{}
		zr, err := gzip.NewReader(bytes.NewReader(commonPasswordsGz))
		if err != nil {
			return
		}
		sc := bufio.NewScanner(zr)
		for sc.Scan() {
			if line := sc.Text(); line != "" {
				commonSet[line] = struct{}{}
			}
		}
	})
	_, found := commonSet[strings.ToLower(password)]
	return found
}
