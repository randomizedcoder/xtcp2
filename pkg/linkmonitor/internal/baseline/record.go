package baseline

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/linkmonitor/internal/model"
)

// MaxFileBytes bounds startup reads, including malformed or oversized files.
const MaxFileBytes = 64 * 1024

// checksumDomain separates this digest from every other hex sha256 in the
// codebase (rdmacapture manifests, bootstrap artifact pins): a digest lifted
// from one of those validates nothing here.
const checksumDomain = "xtcp2-baseline-v1"

type wireRecord struct {
	Version    *int       `json:"version"`
	Count      *uint64    `json:"expected_up_links"`
	RecordedAt *time.Time `json:"recorded_at"`
	Checksum   *string    `json:"checksum"`
}

// checksumRecord is the baseline's integrity digest (#401): every field the
// monitor trusts, over the record's canonical values. encodeRecord embeds it;
// decodeRecord requires and verifies it. A file the daemon never wrote — a
// crafted-but-valid record dropped through the bind-mounted /var/lib/xtcp2,
// the rt-6-4 poison — fails this check and takes the corrupt-baseline
// degradation: the monitor refuses to load it, measurably, instead of arming
// a fake up_links_delta. This is integrity, not authenticity: it is not keyed,
// and a writer who reads this source can compute it too. What it removes is
// the one-file-write poison that needs no source access — the measured
// attack — and accidental edits; the shared-mount trust decision remains the
// operator's (docs/security.md).
func checksumRecord(version int, count uint64, recordedAt time.Time) string {
	canonical := fmt.Sprintf("%s|%d|%d|%s", checksumDomain, version, count, recordedAt.UTC().Format(time.RFC3339Nano))
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

func decodeRecord(data []byte) (model.Baseline, error) {
	var record model.Baseline
	if err := validateKeys(data); err != nil {
		return record, err
	}
	var wire wireRecord
	if err := json.Unmarshal(data, &wire); err != nil {
		return record, fmt.Errorf("decode baseline: %w", err)
	}
	if wire.Version == nil || wire.Count == nil || wire.RecordedAt == nil || wire.Checksum == nil {
		return record, fmt.Errorf("baseline lacks required fields")
	}
	if !hmac.Equal([]byte(*wire.Checksum), []byte(checksumRecord(*wire.Version, *wire.Count, *wire.RecordedAt))) {
		return record, fmt.Errorf("baseline integrity check failed (checksum mismatch; refusing to load an unverified record)")
	}
	record = model.Baseline{Version: *wire.Version, Count: *wire.Count, RecordedAt: *wire.RecordedAt}
	return record, validateRecord(record)
}

func validateKeys(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	start, err := decoder.Token()
	if err != nil {
		return err
	}
	if start != json.Delim('{') {
		return fmt.Errorf("baseline must be an object")
	}
	seen := make(map[string]bool, 4)
	for decoder.More() {
		token, tokenErr := decoder.Token()
		if tokenErr != nil {
			return tokenErr
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return fmt.Errorf("duplicate or invalid baseline key %v", token)
		}
		switch key {
		case "version", "expected_up_links", "recorded_at", "checksum":
		default:
			return fmt.Errorf("unknown baseline key %q", key)
		}
		seen[key] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("trailing baseline data")
	}
	return nil
}

func validateRecord(record model.Baseline) error {
	if record.Version != 1 {
		return fmt.Errorf("unsupported baseline version %d", record.Version)
	}
	if record.RecordedAt.IsZero() {
		return fmt.Errorf("baseline timestamp is zero")
	}
	return nil
}

func encodeRecord(record model.Baseline) ([]byte, error) {
	if err := validateRecord(record); err != nil {
		return nil, err
	}
	utc := record.RecordedAt.UTC()
	checksum := checksumRecord(record.Version, record.Count, utc)
	data, err := json.Marshal(wireRecord{Version: &record.Version, Count: &record.Count, RecordedAt: &utc, Checksum: &checksum})
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
