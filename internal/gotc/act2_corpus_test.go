//go:build gotc_write

package gotc

// tcact2writeDir is increment 23's capture space (23C). TestGotcCorpus
// replays it since 23W, with the rows refused by name in corpusRefused.
const tcact2writeDir = "../../pkg/xtcpnl/testdata/7_3_1/ws/tcact2write"

// act2Row is a tcact2write row id as awCase.row names it: a space/row id
// awReplayRow resolves.
func act2Row(id string) string { return "tcact2write/" + id }
