package linkmonitor

import (
	"math"
	"math/bits"
	"strconv"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/linkmonitor/internal/model"
)

const devicesPerPage = 32

type devicePage [devicesPerPage]*deviceBlock

type deviceChecks struct {
	maximumSpeed, maximumWidth, fullDuplex, rdmaReadiness model.Check
	activeBits                                            model.Optional[uint64] // speed the maximumSpeed check measured
}

type deviceBlock struct {
	view       DeviceView
	observed   model.Stamp
	collectors [model.CollectorNetstat + 1]*collectorSnapshot
}

// collectorSnapshot contains no mutable working state or error objects. Its
// sample block and schema are shared across publications until a new result.
type collectorSnapshot struct {
	errors                   [6]uint64
	filtered, stale          model.Optional[uint64]
	support                  model.Support
	reason                   model.ErrorReason
	lastAttempt, lastSuccess model.Stamp
	discontinuities          uint64
	block                    *collectorBlock
	attempted, succeeded     bool
	hasSuccess, fresh        bool
	duration                 model.Optional[time.Duration]
}

type publicationState struct {
	health              Health
	expected            model.Optional[uint64]
	recordedAt          time.Time
	now                 model.Stamp
	baselineWriteErrors uint64
	provisional         bool
}

// unixNanos keeps the zero time distinct. UnixNano is undefined outside years
// 1678–2262; baselines record the current wall time, which is always inside.
func unixNanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func (r *reducer) markDirty(index int) {
	page := index / devicesPerPage
	for len(r.dirtyPages) <= page {
		r.dirtyPages = append(r.dirtyPages, 0)
	}
	r.dirtyPages[page] |= uint32(1) << (index % devicesPerPage)
}

// publish is called only by the session's reducer, once per completed turn.
// It never walks numeric arrays, sorts labels or mutates an older publication.
func (r *reducer) publish(m *Monitor, state publicationState) error {
	previous := m.root.Load()
	version := uint64(1)
	if previous != nil {
		if previous.version == math.MaxUint64 {
			return errSequenceExhausted
		}
		version = previous.version + 1
	}
	r.expire(state.now.Monotonic)
	pageCount := (len(r.slots) + devicesPerPage - 1) / devicesPerPage
	health := r.publicationHealth(state.health.Running, state.expected.Present)
	health.BaselineProvisional = state.expected.Present && state.provisional
	next := &snapshotRoot{
		version: version, namespace: r.namespace, health: health,
		lastResync:          r.lastResync,
		baselineWriteErrors: state.baselineWriteErrors,
		baselineRecordedAt:  unixNanos(state.recordedAt),
		counts:              LinkCounts{current: model.Optional[uint64]{Value: r.upCount, Present: r.lastResync.Present && r.uncertain == 0 && r.rdmaUncertain == 0}, expected: state.expected},
		host:                freezeCollector(&r.host), pages: make([]*devicePage, pageCount),
		published:         state.now,
		problems:          r.problems,
		rdmaEventsBackend: r.rdmaEventsBackend, rdmaEventsUnsupported: r.rdmaEventsUnsupported,
	}
	if previous != nil {
		copy(next.pages, previous.pages)
	}
	renamed := previous == nil || len(previous.pages) != pageCount
	for pageIndex, mask := range r.dirtyPages {
		if pageIndex >= pageCount {
			break
		}
		if mask != 0 {
			var changed bool
			next.pages[pageIndex], changed = r.freezePage(next.pages[pageIndex], pageIndex, mask)
			renamed = renamed || changed
		}
	}
	next.freezeNames(previous, renamed)
	next.freezeExceptions(previous, r.exceptions)
	r.freezeCandidates(next, previous, state.now)
	r.freezeHostProblems(next, previous, state)
	next.resyncs = r.resyncs
	if err := next.freezeDescriptors(previous); err != nil {
		return err
	}
	r.resetDirty(pageCount)
	m.root.Store(next)
	return nil
}

// freezePage also reports whether any device on the page was inserted,
// removed or renamed, so the name index is rebuilt only then.
func (r *reducer) freezePage(previous *devicePage, pageIndex int, mask uint32) (*devicePage, bool) {
	page := new(devicePage)
	if previous != nil {
		*page = *previous
	}
	renamed := false
	for mask != 0 {
		offset := bits.TrailingZeros32(mask)
		mask &^= uint32(1) << offset
		index := pageIndex*devicesPerPage + offset
		old := page[offset]
		page[offset] = nil
		if index < len(r.slots) {
			page[offset] = freezeDevice(r.slots[index])
		}
		renamed = renamed || (old == nil) != (page[offset] == nil) || (old != nil && old.view.name != page[offset].view.name)
	}
	return page, renamed
}

// freezeNames shares the previous name index unless a device was inserted,
// removed or renamed. On a duplicate name the lowest device index wins.
func (r *snapshotRoot) freezeNames(previous *snapshotRoot, renamed bool) {
	if !renamed {
		r.names = previous.names
		return
	}
	r.names = make(map[string]uint32)
	for pageIndex, page := range r.pages {
		if page == nil {
			continue
		}
		for offset, device := range page {
			if device == nil {
				continue
			}
			if _, ok := r.names[device.view.name]; !ok {
				r.names[device.view.name] = uint32(pageIndex*devicesPerPage + offset)
			}
		}
	}
}

func (r *reducer) resetDirty(pageCount int) {
	if pageCount == 0 {
		r.dirtyPages = nil
		return
	}
	r.dirtyPages = r.dirtyPages[:pageCount]
	if cap(r.dirtyPages) > 64 && pageCount <= cap(r.dirtyPages)/4 {
		r.dirtyPages = make([]uint32, pageCount)
	} else {
		clear(r.dirtyPages)
	}
}

func freezeDevice(slot *deviceSlot) *deviceBlock {
	d := &slot.device
	checks := effectiveChecks(slot)
	identity := "netdev:" + strconv.FormatUint(uint64(d.Key.Index), 10)
	name := d.Name
	if d.Key.Kind == model.DeviceNativeRDMA {
		identity = "rdma:" + d.Key.RDMADevice + ":" + strconv.FormatUint(uint64(d.Key.Port), 10)
		name = identity
	}
	block := &deviceBlock{
		view: DeviceView{
			identity: identity, name: name, generation: d.Token.Generation,
			up: d.Up.Value, upKnown: d.Up.Present, eligibility: d.Eligibility,
			maximumSpeed: checks.maximumSpeed, maximumWidth: checks.maximumWidth,
			fullDuplex: checks.fullDuplex, rdmaReadiness: checks.rdmaReadiness, activeBits: checks.activeBits,
			upTransitions: slot.upTransitions, downTransitions: slot.downTransitions,
			problems: staticProblems(slot, checks), evidence: slot.evidence, settledFrom: slot.settledFrom,
		},
		observed: slot.observed,
	}
	for kind := range slot.collectors {
		block.collectors[kind] = freezeCollector(&slot.collectors[kind])
	}
	block.view.collectors = &block.collectors
	return block
}

func freezeCollector(state *collectorState) *collectorSnapshot {
	if state.publication == nil {
		state.publication = &collectorSnapshot{
			errors: state.errors, filtered: state.filtered, stale: state.stale,
			support: state.support, reason: state.reason,
			lastAttempt: state.lastAttempt, lastSuccess: state.lastSuccess,
			discontinuities: state.discontinuities, block: state.block,
			attempted: state.attempted, succeeded: state.succeeded,
			hasSuccess: state.hasSuccess, fresh: state.fresh, duration: state.duration,
		}
	}
	return state.publication
}
