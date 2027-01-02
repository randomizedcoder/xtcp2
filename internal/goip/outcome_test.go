package goip

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"slices"
	"strings"
	"testing"
)

// outcomeUnclassified are the sentinels that never reach exitsProcess, each
// with what stops it.
var outcomeUnclassified = map[string]string{
	"ErrNoObject":      "resolveInvocation's, which do_cmd returns; invocationStatus handles it",
	"ErrUnknownObject": "resolveInvocation's, which do_cmd returns; invocationStatus handles it",
	"ErrRefusedOption": "ResolveShow's only",
	"ErrNoReplay":      "the replay source's, which ip has no counterpart for",
	"ErrWriteVerb":     "ResolveShow's, and inside ErrWriteNotCompiled, which is listed",
	"ErrBpfLoad":       "goip_write only, and always inside ErrLinkUsage, which is listed",
	"ErrBadTimeout":    "OpenNetlinkTimeout's, which Run does not call",
	"ErrNoSuchDevice":  "a tag on another error, which is the one classified",
}

// packageSentinels are the package's `ErrX = errors.New(...)` names, and
// the names in exitingErrors, goipErrors and this file's returningErrors.
func packageSentinels(t *testing.T) (all []string, listed map[string][]string) {
	t.Helper()
	listed = map[string][]string{}
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", func(fi fs.FileInfo) bool {
		return fi.Name() == "outcome_test.go" || !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range pkgs["goip"].Files {
		ast.Inspect(f, func(n ast.Node) bool {
			vs, ok := n.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || len(vs.Values) != 1 {
				return true
			}
			name := vs.Names[0].Name
			switch v := vs.Values[0].(type) {
			case *ast.CallExpr:
				if sel, ok := v.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "New" && strings.HasPrefix(name, "Err") {
					all = append(all, name)
				}
			case *ast.CompositeLit:
				if name != "exitingErrors" && name != "returningErrors" && name != "goipErrors" {
					return true
				}
				for _, e := range v.Elts {
					if id, ok := e.(*ast.Ident); ok {
						listed[id.Name] = append(listed[id.Name], name)
					}
				}
			}
			return true
		})
	}
	return all, listed
}

// TestOutcomeSentinels fails on a sentinel outcome.go does not classify, so
// a new one is looked up in ip's source rather than guessed at.
func TestOutcomeSentinels(t *testing.T) {
	all, listed := packageSentinels(t)
	if len(all) < 50 {
		t.Fatalf("found %d sentinels, so the search is broken", len(all))
	}
	for _, name := range all {
		_, skipped := outcomeUnclassified[name]
		switch n := len(listed[name]); {
		case skipped && n > 0:
			t.Errorf("%s is both listed %v and unclassified", name, listed[name])
		case !skipped && n != 1:
			t.Errorf("%s is in %d of the lists %v, want 1", name, n, listed[name])
		}
	}
	for name := range outcomeUnclassified {
		if !slices.Contains(all, name) {
			t.Errorf("outcomeUnclassified names %s, which is gone", name)
		}
	}
}

// TestExitsProcess: whether a failure ends a -force batch, and its status.
func TestExitsProcess(t *testing.T) {
	type outcome struct {
		exits bool
		code  int
	}
	plain := errors.New("kernel said no")
	tests := []struct {
		description string
		err         error
		expected    outcome
	}{
		{"positive: invarg is exit(-1)", invargErr("bad", "x"), outcome{true, ExitMinusOne}},
		{"positive: duparg", dupargErr("dev", "x"), outcome{true, ExitMinusOne}},
		{"positive: duparg2", duparg2Err("dev", "x"), outcome{true, ExitMinusOne}},
		{"positive: incomplete_command", incompleteErr(), outcome{true, ExitMinusOne}},
		{"positive: missarg", missingErr("dev"), outcome{true, ExitMinusOne}},
		{"positive: an exiting sentinel", ErrDumpTerminated, outcome{true, ExitUsage}},
		{"negative: a plain argument error is returned", fmt.Errorf("%w: x", ErrInvalidArgument), outcome{false, ExitUsage}},
		{"negative: nodev is returned", nodevErr("x"), outcome{false, ExitUsage}},
		{"negative: a kernel refusal is returned", plain, outcome{false, ExitFailure}},
		{"negative: a 255 that is do_cmd's negated 1", ErrVrfInvalid, outcome{false, ExitMinusOne}},
		{"negative: the flush's 255 too", ErrFlushIncomplete, outcome{false, ExitMinusOne}},
		{"negative: goip's own refusal", ErrNotImplemented, outcome{false, ExitUsage}},
		{"boundary: an exiting sentinel around a returned one", fmt.Errorf("%w: %w", ErrNetnsUsage, ErrInvalidArgument),
			outcome{true, ExitMinusOne}},
		{"corner: a mark wins over the sentinel it wraps", returns(ErrDumpTerminated), outcome{false, ExitUsage}},
		{"corner: the outermost mark wins", returns(exits(plain)), outcome{false, ExitFailure}},
		{"corner: a marked kernel refusal keeps its status", exits(plain), outcome{true, ExitFailure}},
		{"corner: a mark on goip's own refusal does nothing", exits(ErrNotImplemented), outcome{false, ExitUsage}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := (outcome{exitsProcess(tc.err), exitCodeOf(tc.err)}); got != tc.expected {
				t.Errorf("got %+v, want %+v", got, tc.expected)
			}
		})
	}
	if exits(nil) != nil || returns(nil) != nil {
		t.Error("a mark on nil is not nil")
	}
}

// returningErrors are the sentinels ip's commands return.
var returningErrors = []error{
	ErrAfstatsDumpTerminated, ErrInvalidArgument, ErrFlushIncomplete, ErrAddrLabelFlushTerminated, ErrAddrLabelDumpTerminated,
	ErrNexthopFlushTerminated, ErrRuleDumpTerminated, ErrRuleInval, ErrRouteDumpFile, ErrStatsInval, ErrStatsShow,
	ErrMptcpReply, ErrMptcpDumpTerminated, ErrMptcpSubscribe, ErrMptcpListen, ErrFouRefused, ErrFouDumpTerminated,
	ErrIlaRefused, ErrIlaDumpTerminated, ErrSrSecretLen, ErrMacsecRefused, ErrTunnelRefused, ErrVrfInvalid, ErrMonitorFile,
}
