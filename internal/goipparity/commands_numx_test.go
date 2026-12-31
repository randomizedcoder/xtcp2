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

const numxSlugPrefixCst = "numx_"

// numxFlushes are the W20 rows that write, and how many messages.
var numxFlushes = map[string]int{"num_addr_flush": 2, "num_route_flush": 1}

// numxFlush is whether a row is a W20 flush.
func numxFlush(slug string) bool {
	return numxFlushes[strings.TrimPrefix(slug, numxSlugPrefixCst)] > 0
}

// numxCorpusDir is a W20 row's directory in the corpus.
func numxCorpusDir(slug string) string {
	return filepath.Join(gwWsDir731Cst, "numx", strings.ReplaceAll(strings.TrimPrefix(slug, numxSlugPrefixCst), "_", "-"))
}

// numxSetup is a corpus row's fixture as Setup steps. The traffic fixture is
// a shell loop, which numxTrafficSetup spells out; the alias fixture has
// characters no step may hold, so its rows are replayed only.
func numxSetup(row *rdRow) (setup []string, ok bool) {
	for _, p := range row.Pre {
		if strings.Contains(string(p), "AF_PACKET") {
			return numxTrafficSetup, true
		}
	}
	return rdSetup(row)
}

// TestNumxMatrixRows pins the W20 rows to the corpus: each numx row that
// exits 0 is a matrix row with its command, fixture, protocol and writes.
//
// go test -tags goip_write ./internal/goipparity/ -run TestNumxMatrixRows
func TestNumxMatrixRows(t *testing.T) {
	mine, byName := map[string]Command{}, map[string]Command{}
	for _, c := range Commands() {
		byName[c.Name] = c
		if strings.HasPrefix(c.Slug, numxSlugPrefixCst) {
			mine[strings.TrimPrefix(c.Slug, numxSlugPrefixCst)] = c
		}
	}
	al, err := nlparity.EmbeddedAllowlist()
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := filepath.Glob(filepath.Join(gwWsDir731Cst, "numx", "*", "cmd.json"))
	if err != nil {
		t.Fatal(err)
	}
	protos := map[string]string{"generic": ProtoGenericCst, "generic+route": ProtoGenericCst, "xfrm": ProtoXfrmCst}
	refused, noSetup, taken, gated := 0, 0, 0, 0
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
		// The table's section for `ip address` is addr.
		name := strings.Replace(strings.TrimPrefix(row.Cmd, "ip "), " address ", " addr ", 1)
		setup, sok := numxSetup(&rdRow{gwWsRow: row.gwWsRow, Modules: row.Modules})
		if row.Result.RC != 0 || !sok || (!ok && byName[name].Slug != "") {
			switch {
			case row.Result.RC != 0:
				refused++
			case !sok:
				noSetup++
			default:
				taken++
			}
			if ok {
				t.Errorf("negative: %s exits %d, fixture %v, and has a row", slug, row.Result.RC, sok)
			}
			continue
		}
		if !ok || c.Name != name || !slices.Equal(c.Setup, setup) || c.Proto != protos[row.Proto] {
			t.Errorf("positive: %s: row %q proto %q on %q; expected %q proto %q on %q",
				slug, c.Name, c.Proto, c.Setup, name, protos[row.Proto], setup)
			continue
		}
		writes := numxFlushes[slug]
		if !c.Implemented || c.Write != (writes > 0) || c.Writes != writes || c.Floor < 2 {
			t.Errorf("boundary: %s: Implemented %v, Write %v, Writes %d, Floor %d", slug, c.Implemented, c.Write, c.Writes, c.Floor)
		}
		if al.IsGated(c.Name) {
			gated++
		}
	}
	if len(dirs) != 91 || refused != 2 || noSetup != 2 || taken != 1 || len(mine) != 86 {
		t.Errorf("corner: %d corpus rows, %d refused, %d with no fixture, %d taken, %d matrix rows; expected 91, 2, 2, 1, 86",
			len(dirs), refused, noSetup, taken, len(mine))
	}
	if gated != len(mine) {
		t.Errorf("corner: %d of %d rows gated, expected all", gated, len(mine))
	}
}
