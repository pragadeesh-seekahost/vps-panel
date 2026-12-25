package agent

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
)

type paramsTarget struct {
	name   string
	seed   []byte
	decode func(json.RawMessage) error
}

func target[P Params]() paramsTarget {
	var p P
	seed, _ := json.Marshal(p)
	return paramsTarget{reflect.TypeOf(p).Name(), seed, func(raw json.RawMessage) error {
		_, err := decodeParams[P](raw)
		return err
	}}
}

var everyParams = []paramsTarget{
	target[NoParams](), target[acmeClearParams](), target[acmePutParams](), target[appParams](),
	target[backupCheckParams](), target[backupForgetParams](), target[backupLsParams](), target[backupRepoParams](),
	target[backupRestoreParams](), target[backupRunParams](), target[backupSnapshotsParams](), target[cronLogParams](),
	target[cronRunParams](), target[cronSetParams](), target[dbNameParams](), target[dbSiteParams](),
	target[dbUserApplyParams](), target[fail2banApplyParams](), target[fail2banUnbanParams](), target[firewallChangeParams](), target[firewallConfirmParams](), target[fsParams](),
	target[deployRepoParams](), target[deploySiteParams](), target[journalParams](), target[mailApplyParams](), target[mailLogParams](), target[mailTestParams](), target[malwareAckParams](), target[malwareFileParams](), target[malwareItemParams](),
	target[malwareRecentParams](), target[malwareSiteParams](), target[pmaLoginParams](), target[pmaLogoutParams](),
	target[rootPasswordParams](), target[securityInstallParams](), target[securityUpdatesParams](), target[serviceActionParams](),
	target[serviceParams](), target[siteCertParams](), target[siteCopyParams](), target[siteDeleteParams](),
	target[siteSpecParams](), target[siteStatsParams](), target[siteTerminalParams](), target[siteUsageParams](),
	target[sshApplyParams](), target[sshdApplyParams](), target[stackInstallParams](),
	target[statsGeoParams](), target[terminalParams](), target[updatePolicyParams](), target[wpRunParams](),
}

func TestEveryParamsTypeIsFuzzed(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	var declared []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "Validate" || fn.Recv == nil {
				continue
			}
			if id, ok := fn.Recv.List[0].Type.(*ast.Ident); ok {
				declared = append(declared, id.Name)
			}
		}
	}
	var fuzzed []string
	for _, p := range everyParams {
		fuzzed = append(fuzzed, p.name)
	}
	slices.Sort(declared)
	slices.Sort(fuzzed)
	if !slices.Equal(declared, fuzzed) {
		t.Fatalf("Validate methods:\n%v\nfuzzed:\n%v", declared, fuzzed)
	}
}

// Whatever the panel sends, the root agent answers with an error, never a crash.
func FuzzParams(f *testing.F) {
	for i, p := range everyParams {
		f.Add(uint8(i), p.seed)
	}
	f.Fuzz(func(t *testing.T, i uint8, raw []byte) {
		everyParams[int(i)%len(everyParams)].decode(raw)
	})
}

func FuzzStatsLine(f *testing.F) {
	f.Add([]byte(`{"t":"2026-12-09T10:00:00+00:00","ip":"203.0.113.7","host":"example.com","m":"GET","u":"/a?b","s":200,"b":512,"ref":"https://other.example/x","ua":"Mozilla/5.0"}`))
	f.Add([]byte(`{"t":"2026-12-09T1x","s":-1,"b":-5}`))
	f.Add([]byte(`{"t":"2026-12-09T10:00","u":"ÿ\xff","s":404}`))
	f.Fuzz(func(t *testing.T, line []byte) {
		a := newStatsAgg(agentproto.SiteStatsParams{Key: []byte("k"), Hosts: []string{"example.com"}}, nil)
		a.line(line)
		a.line(line)
		var requests int
		for _, d := range a.days {
			for _, c := range d.Hours {
				requests += int(c.Requests)
				if c.Bytes < 0 || c.PageViews > c.Requests {
					t.Fatalf("%q counted as %+v", line, c)
				}
			}
			for _, m := range d.Top {
				for k := range m {
					if len(k) > statsMaxKey || !utf8.ValidString(k) {
						t.Fatalf("top key %q", k)
					}
				}
			}
		}
		if requests+a.skipped != a.lines {
			t.Fatalf("%q: %d counted + %d skipped of %d lines", line, requests, a.skipped, a.lines)
		}
	})
}
