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
	statsxSlugPrefixCst     = "statsx_"
	statsxTCPMPrefixSlugCst = "statsx_tcpm_flush_prefix"
)

// statsxTaken are the corpus rows whose commands were matrix rows before W19.
var statsxTaken = map[string]string{"nh": "nexthop_show_stats", "nh_hw": "nexthop_show_stats2"}

// statsxReplayOnly are the rows nlparity.SplitWrites refuses, whose deletes
// fall between two dumps.
var statsxReplayOnly = map[string]bool{"nh_flush": true, "nh_flush_1": true}

// statsxFlush is whether a row is a W19 flush or deleteall with something
// to delete.
func statsxFlush(slug string) bool {
	return strings.HasPrefix(slug, statsxSlugPrefixCst) && !strings.HasSuffix(slug, "_none") &&
		(strings.Contains(slug, "_flush") || strings.Contains(slug, "_deleteall"))
}

// statsxCorpusDir is a W19 row's directory in the corpus.
func statsxCorpusDir(slug string) string {
	return filepath.Join(gwWsDir731Cst, "statsx", strings.ReplaceAll(strings.TrimPrefix(slug, statsxSlugPrefixCst), "_", "-"))
}

// corpusStatsxFlushRow is a W19 flush row's files from its own capture, as
// corpusSelxFlushRow's: a nexthop DEL is acked.
func corpusStatsxFlushRow(t *testing.T, c Command) writeRowFiles {
	t.Helper()
	if c.Proto == ProtoGenericCst {
		f := corpusGenlWriteRow(t, c)
		f.stdout = mustReadBytes(t, filepath.Join(statsxCorpusDir(c.Slug), "ip.out"))
		return f
	}
	f := corpusFlushRow(t, c, statsxCorpusDir(c.Slug))
	if strings.Contains(c.Name, "nexthop ") {
		f.pcaps[SideGoip] = keepBeforeRequest(t, f.pcaps[SideIPA], rtmDelNexthopCst)
	}
	return f
}

// TestStatsxMatrixRows pins the W19 rows to the corpus: each statsx row that
// exits 0 is a matrix row with its command, fixture, protocol and writes.
//
// go test -tags goip_write ./internal/goipparity/ -run TestStatsxMatrixRows
func TestStatsxMatrixRows(t *testing.T) {
	mine := map[string]Command{}
	bySlug := map[string]Command{}
	for _, c := range Commands() {
		bySlug[c.Slug] = c
		if strings.HasPrefix(c.Slug, statsxSlugPrefixCst) {
			mine[strings.TrimPrefix(c.Slug, statsxSlugPrefixCst)] = c
		}
	}
	al, err := nlparity.EmbeddedAllowlist()
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := filepath.Glob(filepath.Join(gwWsDir731Cst, "statsx", "*", "cmd.json"))
	if err != nil {
		t.Fatal(err)
	}
	protos := map[string]string{"generic": ProtoGenericCst, "xfrm": ProtoXfrmCst}
	refused, replayOnly, flushes, gated := 0, 0, 0, 0
	for _, d := range dirs {
		var row struct {
			gwWsRow
			Modules []string `json:"modules"`
			Proto   string   `json:"proto"`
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
		// The table's section for `ip address` is addr.
		name := strings.Replace(strings.TrimPrefix(row.Cmd, "ip "), " address ", " addr ", 1)
		if other, taken := statsxTaken[slug]; taken {
			if ok || bySlug[other].Name != name {
				t.Errorf("negative: %s has a row %v; expected %s to hold %q", slug, ok, other, name)
			}
			continue
		}
		if statsxReplayOnly[slug] {
			replayOnly++
			if ok {
				t.Errorf("negative: %s has a row, and its deletes are not one run", slug)
			}
			continue
		}
		setup, sok := rdSetup(&rdRow{gwWsRow: row.gwWsRow, Modules: row.Modules})
		setup = oneNeighSetup(slug, setup)
		if !ok || !sok || c.Name != name || !slices.Equal(c.Setup, setup) || c.Proto != protos[row.Proto] {
			t.Errorf("positive: %s: row %q proto %q on %q; expected %q proto %q on %q",
				slug, c.Name, c.Proto, c.Setup, name, protos[row.Proto], setup)
			continue
		}
		flush := statsxFlush(c.Slug)
		if flush {
			flushes++
		}
		if !c.Implemented || c.Write != flush || (c.Writes > 0) != flush || c.Floor < 2 {
			t.Errorf("boundary: %s: Implemented %v, Write %v, Writes %d, Floor %d", slug, c.Implemented, c.Write, c.Writes, c.Floor)
		}
		if al.IsGated(c.Name) {
			gated++
		}
	}
	if len(dirs) != 58 || refused != 3 || replayOnly != 2 || len(mine) != 51 || flushes != 27 {
		t.Errorf("corner: %d corpus rows, %d refused, %d replay only, %d matrix rows, %d flushes; expected 58, 3, 2, 51, 27",
			len(dirs), refused, replayOnly, len(mine), flushes)
	}
	if gated != 0 {
		t.Errorf("corner: %d of %d rows gated, expected none before the VM runs", gated, len(mine))
	}
}
