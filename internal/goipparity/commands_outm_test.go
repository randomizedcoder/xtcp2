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
	outmSlugPrefixCst = "outm_"
	// outmTakenSlugCst is `-o -6 address show`, a matrix row before W18.
	outmTakenSlugCst = "o_addr_6"
)

// TestOutmMatrixRows pins the W18 rows to the corpus: each outm row that
// exits 0 is a matrix row with its command, its fixture and its protocol.
//
// go test -tags goip_write ./internal/goipparity/ -run TestOutmMatrixRows
func TestOutmMatrixRows(t *testing.T) {
	mine := map[string]Command{}
	for _, c := range Commands() {
		if strings.HasPrefix(c.Slug, outmSlugPrefixCst) {
			mine[strings.TrimPrefix(c.Slug, outmSlugPrefixCst)] = c
		}
	}
	al, err := nlparity.EmbeddedAllowlist()
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := filepath.Glob(filepath.Join(gwWsDir731Cst, "outm", "*", "cmd.json"))
	if err != nil {
		t.Fatal(err)
	}
	protos := map[string]string{"generic": ProtoGenericCst, "generic+route": ProtoGenericCst, "xfrm": ProtoXfrmCst}
	refused, gated := 0, 0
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
		if slug == outmTakenSlugCst {
			if ok {
				t.Errorf("negative: %s has a row, and addr_show_oneline_v6 has its command", slug)
			}
			continue
		}
		setup, sok := rdSetup(&rdRow{gwWsRow: row.gwWsRow, Modules: row.Modules})
		// The table's section for `ip address` is addr.
		name := strings.Replace(strings.TrimPrefix(row.Cmd, "ip "), " address show", " addr show", 1)
		if !ok || !sok || c.Name != name || !slices.Equal(c.Setup, setup) || c.Proto != protos[row.Proto] {
			t.Errorf("positive: %s: row %q proto %q on %q; expected %q proto %q on %q",
				slug, c.Name, c.Proto, c.Setup, name, protos[row.Proto], setup)
			continue
		}
		if !c.Implemented || c.Write || c.Floor < 2 {
			t.Errorf("boundary: %s: Implemented %v, Write %v, Floor %d", slug, c.Implemented, c.Write, c.Floor)
		}
		if al.IsGated(c.Name) {
			gated++
		}
	}
	if len(dirs) != 61 || refused != 2 || len(mine) != 58 {
		t.Errorf("corner: %d corpus rows, %d refused, %d matrix rows; expected 61, 2, 58", len(dirs), refused, len(mine))
	}
	if gated != 0 && gated != len(mine) {
		t.Errorf("corner: %d of %d rows gated, expected none or all", gated, len(mine))
	}
}
