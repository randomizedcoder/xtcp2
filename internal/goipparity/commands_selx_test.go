//go:build goip_write

package goipparity

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

const (
	selxSlugPrefixCst    = "selx_"
	selxFlushNoneSlugCst = "selx_nh_flush_none"
)

// selxFlush is whether a row is a W17 flush that deletes something.
func selxFlush(slug string) bool {
	return strings.HasPrefix(slug, selxSlugPrefixCst) && strings.Contains(slug, "_flush_") && slug != selxFlushNoneSlugCst
}

// corpusSelxFlushRow is a W17 flush row's files from its own capture. A rule
// or nexthop DEL is acked, so goip's capture is ip's cut at the first.
func corpusSelxFlushRow(t *testing.T, c Command) writeRowFiles {
	t.Helper()
	dir := strings.ReplaceAll(strings.TrimPrefix(c.Slug, selxSlugPrefixCst), "_", "-")
	f := corpusFlushRow(t, c, filepath.Join(tdWs731, "selx", dir))
	switch {
	case strings.HasPrefix(c.Name, "rule "):
		f.pcaps[SideGoip] = keepBeforeRequest(t, f.pcaps[SideIPA], rtmDelRuleCst)
	case strings.HasPrefix(c.Name, "nexthop "):
		f.pcaps[SideGoip] = keepBeforeRequest(t, f.pcaps[SideIPA], rtmDelNexthopCst)
	}
	return f
}

// TestSelxMatrixRows pins the W17 rows to the corpus: each selx row that
// exits 0 is a matrix row with its command and its fixture.
//
// go test -tags goip_write ./internal/goipparity/ -run TestSelxMatrixRows
func TestSelxMatrixRows(t *testing.T) {
	mine := map[string]Command{}
	for _, c := range Commands() {
		if strings.HasPrefix(c.Slug, selxSlugPrefixCst) {
			mine[strings.TrimPrefix(c.Slug, selxSlugPrefixCst)] = c
		}
	}
	al, err := nlparity.EmbeddedAllowlist()
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := filepath.Glob(filepath.Join(gwWsDir731Cst, "selx", "*", "cmd.json"))
	if err != nil {
		t.Fatal(err)
	}
	flushes, refused := 0, 0
	for _, d := range dirs {
		var row struct {
			gwWsRow
			Modules []string `json:"modules"`
		}
		if err := json.Unmarshal([]byte(mustRead(t, d)), &row); err != nil {
			t.Fatal(err)
		}
		slug := strings.ReplaceAll(filepath.Base(filepath.Dir(d)), "-", "_")
		c, ok := mine[slug]
		if row.Result.RC != 0 {
			refused++
			if ok {
				t.Errorf("negative: %s exits %d and has a row", slug, row.Result.RC)
			}
			continue
		}
		setup, sok := rdSetup(&rdRow{gwWsRow: row.gwWsRow, Modules: row.Modules})
		if !ok || !sok || "ip "+c.Name != row.Cmd || !slices.Equal(c.Setup, setup) {
			t.Errorf("positive: %s: row %q on %q; expected %q on %q", slug, c.Name, c.Setup, row.Cmd, setup)
			continue
		}
		flush := selxFlush(c.Slug)
		if flush {
			flushes++
		}
		if !c.Implemented || c.Write != flush || (c.Writes > 0) != flush || c.Floor < 2 {
			t.Errorf("boundary: %s: Implemented %v, Write %v, Writes %d, Floor %d", slug, c.Implemented, c.Write, c.Writes, c.Floor)
		}
		if !al.IsGated(c.Name) {
			t.Errorf("corner: %s: not gated, after its two clean runs", slug)
		}
	}
	if len(dirs) != 63 || refused != 9 || len(mine) != 54 || flushes != 9 {
		t.Errorf("%d corpus rows, %d refused, %d matrix rows, %d flushes; expected 63, 9, 54, 9",
			len(dirs), refused, len(mine), flushes)
	}
}
