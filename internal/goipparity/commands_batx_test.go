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

const batxSlugPrefixCst = "batx_"

// batxNoCorpus are the matrix rows with no capture. What most read is not
// netlink, or a namespace the workbench hides.
var batxNoCorpus = []string{"netns_list", "netns_json", "netns_identify", "vrf_identify", "rcvbuf",
	"inside_link", "inside_addr_6", "inside_routes", "family_reset", "netns_details",
	"refused_seg6", "netns_cookie", "netns_cookie_json", "netns_cookie_refused",
	"addr_proto_name", "addr_proto_json", "addr_proto_refused", "xfrm_object",
	"macsec_window", "macsec_window_json", "macsec_address", "afstats_nosuch"}

// batxReplayOnly are the corpus rows the matrix leaves to TestWsBatx: no
// request to hold, a file argument, a pipe of another shape, or (stats-bare)
// a dump of every device, where nlmon0 counts the captures.
var batxReplayOnly = []string{"empty", "exit", "missing", "no-newline", "route-names", "save-exit", "stats-bare", "words"}

// batxCorpusCmd is a Batch row as the corpus writes it.
func batxCorpusCmd(c Command) string {
	lines := strings.ReplaceAll(strings.Join(c.Batch, "\n"), `\`, `\\`)
	return "printf '" + strings.ReplaceAll(lines, "\n", `\n`) + `\n' | ip ` + strings.Join(c.Args, " ")
}

// TestBatxMatrixRows pins W21's rows to the corpus, both ways.
func TestBatxMatrixRows(t *testing.T) {
	mine := map[string]Command{}
	al, err := nlparity.EmbeddedAllowlist()
	if err != nil {
		t.Fatal(err)
	}
	gated := 0
	for _, c := range Commands() {
		if s, ok := strings.CutPrefix(c.Slug, batxSlugPrefixCst); ok {
			mine[s] = c
			if al.IsGated(c.Name) {
				gated++
			}
		}
	}
	dirs, err := filepath.Glob(filepath.Join(filepath.Dir(gwWsDir731Cst), "ws-ip730", "batx", "*", "cmd.json"))
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, d := range dirs {
		var row struct {
			gwWsRow
			Modules []string `json:"modules"`
		}
		if err := json.Unmarshal([]byte(mustRead(t, d)), &row); err != nil {
			t.Fatal(err)
		}
		id := filepath.Base(filepath.Dir(d))
		c, ok := mine[strings.ReplaceAll(id, "-", "_")]
		if only := slices.Contains(batxReplayOnly, id); ok == only {
			t.Errorf("negative: %s: in the matrix %v, replay only %v", id, ok, only)
			continue
		}
		if !ok {
			continue
		}
		seen++
		// The /proc rows add a link line for their floor.
		if want := batxCorpusCmd(c); want != row.Cmd && !strings.HasPrefix(id, "maddr") {
			t.Errorf("positive: %s runs %q, the corpus %q", id, want, row.Cmd)
		}
		if c.Floor < 2 || !c.Implemented || c.Exact == (id == "neigh-dev") {
			t.Errorf("boundary: %s: Floor %d, Implemented %v, Exact %v", id, c.Floor, c.Implemented, c.Exact)
		}
	}
	for _, s := range batxNoCorpus {
		if mine[s].Slug == "" {
			t.Errorf("positive: %s is not in the matrix", s)
		}
	}
	if len(dirs) != 36 || seen+len(batxNoCorpus) != len(mine) || len(mine) != 50 {
		t.Errorf("corner: %d corpus rows, %d of them and %d others in the matrix's %d; expected 36 and 50",
			len(dirs), seen, len(batxNoCorpus), len(mine))
	}
	if gated != len(mine) {
		t.Errorf("corner: %d of %d rows gated, expected all", gated, len(mine))
	}
}
