package xtcp

import (
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Shared metric-naming strings for every prometheus.{Counter,Summary,Gauge}Vec
// the package and its tests register. The grpc service constructors and the
// test harnesses all use the same Name/Help/Label values; centralizing them
// here keeps them in lockstep and silences goconst.
const (
	promSubsystemXTCP = "xtcp"

	promNameCounts     = "counts"
	promNameHistograms = "histograms"
	promNameGauge      = "gauge"
	promNameGauges     = "gauges"

	promHelpCounts     = "xtcp counts"
	promHelpHistograms = "xtcp historgrams" //nolint:misspell // preserved spelling from existing metric — renaming would invalidate downstream dashboards
	promHelpGauge      = "xtcp network namespace gauge"
	promHelpGauges     = "xtcp gauges"

	promLabelFunction = "function"
	promLabelVariable = "variable"
	promLabelType     = "type"
	promLabelNetns    = "netns"
	promLabelNetnsIno = "netns_inode"
)

// promLabels is the canonical label set for the {Counter,Summary}Vec metrics
// registered by InitPromethus, NewXtcpConfigService, and
// NewXtcpFlatRecordService. Identical layout across all three so dashboards
// can join on (function, variable, type).
var promLabels = []string{promLabelFunction, promLabelVariable, promLabelType}

func (x *XTCP) InitPromethus(wg *sync.WaitGroup) {

	defer wg.Done()

	// Production callers (NewXTCP / NewNsTestingXTCP) pre-fill x.registry
	// with prometheus.DefaultRegisterer; tests inject a fresh
	// prometheus.NewRegistry() so InitPromethus is re-runnable in the
	// same process without "duplicate metrics collector" panics.
	reg := x.registry
	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}
	factory := promauto.With(reg)

	x.pC = factory.NewCounterVec(
		prometheus.CounterOpts{
			Subsystem: promSubsystemXTCP,
			Name:      promNameCounts,
			Help:      promHelpCounts,
		},
		promLabels,
	)

	x.pH = factory.NewSummaryVec(
		prometheus.SummaryOpts{
			Subsystem: promSubsystemXTCP,
			Name:      promNameHistograms,
			Help:      promHelpHistograms,
			Objectives: map[float64]float64{
				0.1:  quantileError,
				0.5:  quantileError,
				0.99: quantileError,
			},
			MaxAge: summaryVecMaxAge,
		},
		promLabels,
	)

	x.pG = factory.NewGauge(
		prometheus.GaugeOpts{
			Subsystem: promSubsystemXTCP,
			Name:      promNameGauge,
			Help:      promHelpGauge,
		},
	)

	x.pGV = factory.NewGaugeVec(
		prometheus.GaugeOpts{
			Subsystem: promSubsystemXTCP,
			Name:      promNameGauges,
			Help:      promHelpGauges,
		},
		promLabels,
	)

	x.pDumpDropped = factory.NewCounterVec(
		prometheus.CounterOpts{
			Subsystem: promSubsystemXTCP,
			Name:      "dump_dropped_total",
			Help:      "Namespace dumps cut short by -maxDumpBytes (reason=bytes) or -maxRecordsPerNetns (reason=records), at most one per reason per dump.",
		},
		[]string{promLabelReasonCst},
	)
	x.pNetnsDropped = factory.NewCounterVec(
		prometheus.CounterOpts{
			Subsystem: promSubsystemXTCP,
			Name:      "netns_dropped_total",
			Help:      "Live namespaces a reconcile left untracked, counted per reconcile: reason=max_netns (-maxNetns reached), owner_quota (-maxNetnsPerOwner), add_rate (-maxNetnsAddsPerReconcile).",
		},
		[]string{promLabelReasonCst},
	)
	x.pCoverageLag = factory.NewGaugeVec(
		prometheus.GaugeOpts{
			Subsystem: promSubsystemXTCP,
			Name:      "coverage_lag_seconds",
			Help:      "Seconds since this namespace last completed a netlink dump (seeded at discovery; grows until the first dump). netns is the record-stamped name, netns_inode disambiguates same-named namespaces. The label set leaves with the tracked entry — cardinality is the tracked population, not netns churn.",
		},
		[]string{promLabelNetns, promLabelNetnsIno},
	)
	x.pPollSockets = factory.NewGauge(
		prometheus.GaugeOpts{
			Subsystem: promSubsystemXTCP,
			Name:      "poll_sockets",
			Help:      "TCP sockets (inuse + TIME_WAIT, from each namespace's sockstat) counted before the last poll; unknown counts are taken as -maxRecordsPerNetns.",
		},
	)
	x.pPollDegraded = factory.NewCounterVec(
		prometheus.CounterOpts{
			Subsystem: promSubsystemXTCP,
			Name:      "poll_degraded_total",
			Help:      "Namespace polls degraded by -maxRecordsPerPoll: level=states (TIME_WAIT and SYN_RECV not asked for), sample (one port shard of K).",
		},
		[]string{promLabelLevelCst},
	)
	x.pReconcileIncomplete = factory.NewCounterVec(
		prometheus.CounterOpts{
			Subsystem: promSubsystemXTCP,
			Name:      "reconcile_incomplete_total",
			Help:      "Reconciles whose namespace scan stopped early: reason=timeout (-reconcileTimeout), scan_cap (4 x -maxNetns namespaces). An incomplete scan deletes nothing.",
		},
		[]string{promLabelReasonCst},
	)

	x.publishCompiledInEnrichers()
}

// publishCompiledInEnrichers records which compile-time-gated enrichers this
// artifact contains: one series per knownEnrichers entry, 1 when the code is
// linked in and 0 when it is not.
//
// The absent ones are published deliberately rather than omitted. Without
// them, "this image was built without enrich_asn" is invisible in every other
// metric — a binary built without the tag simply never touches the asn
// counters, so the absence looks exactly like "enabled but the artifact never
// loaded". This gauge is what lets an operator staring at empty
// enrich_socket_dest_asn columns tell those two apart, and it is what the
// microVM self-test asserts on as a precondition.
func (x *XTCP) publishCompiledInEnrichers() {
	for _, name := range knownEnrichers {
		compiled := 0.0
		if _, status := lookupEnricherFactory(name); status == enricherLookupFound {
			compiled = 1.0
		}
		x.pGV.WithLabelValues("InitPromethus", "compiledInEnrichers", name).Set(compiled)
	}
}
