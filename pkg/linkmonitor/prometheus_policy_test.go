package linkmonitor_test

import (
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/randomizedcoder/xtcp2/pkg/linkmonitor"
)

func TestPrometheusRDMAScope(t *testing.T) {
	for _, tc := range []struct {
		name, category, description, expectedOutcome string
		native                                       bool
		links                                        float64
	}{
		{"native", "positive", "two native InfiniBand ports", "two canonical links with transport duplex", true, 2},
		{"roce", "corner", "two RoCE ports sharing Ethernet", "one link and two port series", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Logf("%s: %s; expected: %s", tc.category, tc.description, tc.expectedOutcome)
			f := linkmonitor.NewPrometheusFixture(t)
			f.RDMA(tc.native)
			f.Publish(uint64(tc.links))
			families := gathered(t, monitorRegistry(t, f.Monitor))
			if metricValue(families["go_link_monitor_up_links"].Metric[0]) != tc.links {
				t.Fatal("duplicate or missing link count")
			}
			port := families["go_link_monitor_rdma_port_up"]
			if port == nil || len(port.Metric) != 2 {
				t.Fatal("port identities merged")
			}
			for _, metric := range port.Metric {
				if len(metric.Label) != 3 || metricValue(metric) != 1 {
					t.Fatal("wrong RDMA port labels/state")
				}
			}
			duplex := families["go_link_monitor_interface_duplex_info"]
			if tc.native {
				if duplex == nil || len(duplex.Metric) != 2 {
					t.Fatal("native duplex missing")
				}
				for _, metric := range duplex.Metric {
					for _, label := range metric.Label {
						if label.GetName() == "source" && label.GetValue() != "transport" {
							t.Fatal("fabricated ethtool evidence")
						}
					}
				}
			} else if duplex != nil {
				t.Fatal("RDMA fabricated Ethernet duplex")
			}
		})
	}
}

func TestPrometheusExceptionAndOneHot(t *testing.T) {
	t.Log("positive/corner: matched and missing selectors; expected: complete one-hot states without changing unknown raw checks")
	f := linkmonitor.NewPrometheusFixture(t)
	f.Device(1, "eth0", true)
	f.Exceptions("eth0", "missing")
	f.Publish(1)
	families := gathered(t, monitorRegistry(t, f.Monitor))
	for _, name := range []string{"interface_check", "collector_support", "max_speed_exception_match", "interface_classification"} {
		family := families["go_link_monitor_"+name]
		if family == nil {
			t.Fatalf("missing %s", name)
		}
		groups := make(map[string]float64)
		counts := make(map[string]int)
		for _, metric := range family.Metric {
			key := ""
			for _, label := range metric.Label {
				if label.GetName() != "status" {
					key += label.GetName() + "=" + label.GetValue() + ";"
				}
			}
			groups[key] += metricValue(metric)
			counts[key]++
		}
		want := 4
		if name == "max_speed_exception_match" || name == "interface_classification" {
			want = 3
		}
		for key, value := range groups {
			if value != 1 || counts[key] != want {
				t.Fatalf("%s/%s invalid one-hot %v/%d", name, key, value, counts[key])
			}
		}
	}
}

func TestPrometheusBeforeInventoryAndDeletion(t *testing.T) {
	t.Log("boundary/corner: unstarted monitor, known-empty inventory and deletion; expected: unknown counts omitted, then known zero and no deleted series")
	f := linkmonitor.NewPrometheusFixture(t)
	r := monitorRegistry(t, f.Monitor)
	if gathered(t, r)["go_link_monitor_up_links"] != nil {
		t.Fatal("unknown count fabricated")
	}
	f.Publish(0)
	if metricValue(gathered(t, r)["go_link_monitor_up_links"].Metric[0]) != 0 {
		t.Fatal("known zero omitted")
	}
	f.Device(1, "eth0", true)
	f.Publish(1)
	if gathered(t, r)["go_link_monitor_interface_up"] == nil {
		t.Fatal("device missing")
	}
	f.Remove(1)
	f.Publish(1)
	if gathered(t, r)["go_link_monitor_interface_up"] != nil {
		t.Fatal("deleted series retained")
	}
}

func TestPrometheusExpectedSpeedException(t *testing.T) {
	const absent = -1.0
	for _, tc := range []struct {
		name, category, description, expected string
		selector                              string
		up                                    bool
		activeMbps, maximumMbps               uint64
		check                                 string
		exception, expectedBits               float64
	}{
		{"at expected", "positive", "1G link on a 10G port, exception eth0=1G", "max_speed fails, exempt, expected speed 1e9",
			"eth0=1G", true, 1000, 10000, "fail", 1, 1e9},
		{"below expected", "negative", "the same port fallen to 100M", "max_speed fails and is no longer exempt",
			"eth0=1G", true, 100, 10000, "fail", 0, 1e9},
		{"above expected", "negative", "2.5G, above the expected 1G but under the 10G maximum", "not exempt: the expected speed is stale",
			"eth0=1G", true, 2500, 10000, "fail", 0, 1e9},
		{"at maximum", "boundary", "link at its 10G maximum, exception eth0=10G", "max_speed passes, exempt",
			"eth0=10G", true, 10000, 10000, "pass", 1, 1e10},
		{"maximum not expected", "corner", "link at its 10G maximum, exception eth0=1G", "max_speed passes, so nothing alerts; not exempt",
			"eth0=1G", true, 10000, 10000, "pass", 0, 1e9},
		{"Mb/s granularity", "boundary", "2.5G link, exception eth0=2500M", "exempt at exactly 2.5e9",
			"eth0=2500M", true, 2500, 10000, "fail", 1, 2.5e9},
		{"bare name", "positive", "100M link, bare exception eth0", "exempt at any speed, no expected-speed series (unchanged)",
			"eth0", true, 100, 10000, "fail", 1, absent},
		{"down", "corner", "link down, exception eth0=1G", "max_speed not_applicable; no measured speed, so not exempt",
			"eth0=1G", false, 1000, 10000, "not_applicable", 0, 1e9},
		{"down bare", "corner", "link down, bare exception eth0", "exempt as before",
			"eth0", false, 1000, 10000, "not_applicable", 1, absent},
		{"unmatched", "negative", "exception for an interface that is not present", "no exemption, no expected-speed series",
			"eth9=1G", true, 1000, 10000, "fail", 0, absent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Logf("%s: %s; expected: %s", tc.category, tc.description, tc.expected)
			f := linkmonitor.NewPrometheusFixture(t)
			f.Device(1, "eth0", tc.up)
			f.Speed(1, tc.activeMbps, tc.maximumMbps)
			f.Exceptions(tc.selector)
			f.Publish(1)
			families := gathered(t, monitorRegistry(t, f.Monitor))
			check := ""
			for _, metric := range families["go_link_monitor_interface_check"].GetMetric() {
				if labelValue(metric, "check") == "max_speed" && metricValue(metric) == 1 {
					check = labelValue(metric, "status")
				}
			}
			exception := seriesValue(families["go_link_monitor_interface_max_speed_exception"], absent)
			expectedBits := seriesValue(families["go_link_monitor_interface_expected_speed_bits_per_second"], absent)
			if check != tc.check || exception != tc.exception || expectedBits != tc.expectedBits {
				t.Fatalf("got max_speed %s, exception %v, expected speed %v; want %s, %v, %v",
					check, exception, expectedBits, tc.check, tc.exception, tc.expectedBits)
			}
		})
	}
}

// TestPrometheusExpectedSpeedLifecycle follows one exception across several
// publications: the exemption must track the speed the link runs at now.
func TestPrometheusExpectedSpeedLifecycle(t *testing.T) {
	const absent = -1.0
	type step func(f *linkmonitor.PrometheusFixture)
	speed := func(mbps uint64) step {
		return func(f *linkmonitor.PrometheusFixture) { f.Speed(1, mbps, 10000); f.Publish(1) }
	}
	expire := func(at time.Duration) step {
		return func(f *linkmonitor.PrometheusFixture) { f.Expire(at); f.Publish(1) }
	}
	bounce := func(f *linkmonitor.PrometheusFixture) {
		f.Device(1, "eth0", false)
		f.Device(1, "eth0", true)
		f.Publish(1)
	}
	remove := func(f *linkmonitor.PrometheusFixture) { f.Remove(1); f.Publish(0) }
	for _, tc := range []struct {
		name, category, description, expected string
		selector                              string
		steps                                 []step
		check                                 string
		exception, expectedBits               float64
	}{
		{"drops", "negative", "exempt at 1G, then the link falls to 100M", "no longer exempt",
			"eth0=1G", []step{speed(1000), speed(100)}, "fail", 0, 1e9},
		{"recovers", "positive", "1G, down to 100M, back to 1G", "exempt again",
			"eth0=1G", []step{speed(1000), speed(100), speed(1000)}, "fail", 1, 1e9},
		{"rises", "negative", "1G, then 2.5G under the 10G maximum", "not exempt: the expected speed no longer holds",
			"eth0=1G", []step{speed(1000), speed(2500)}, "fail", 0, 1e9},
		{"before expiry", "boundary", "settings one ns before their 45s lifetime ends", "still exempt",
			"eth0=1G", []step{speed(1000), expire(45*time.Second - time.Nanosecond)}, "fail", 1, 1e9},
		{"expired", "corner", "settings reach their 45s lifetime", "max_speed unknown; a stale speed cannot keep the exemption",
			"eth0=1G", []step{speed(1000), expire(45 * time.Second)}, "unknown", 0, 1e9},
		{"expired bare", "corner", "the same expiry with a bare exception", "still exempt: bare means any speed",
			"eth0", []step{speed(100), expire(45 * time.Second)}, "unknown", 1, absent},
		{"expired then measured", "positive", "settings expire, then a fresh 1G measurement", "exempt again",
			"eth0=1G", []step{speed(1000), expire(45 * time.Second), speed(1000)}, "fail", 1, 1e9},
		{"bounce", "corner", "link down and up, not yet re-measured", "max_speed unknown, not exempt",
			"eth0=1G", []step{speed(1000), bounce}, "unknown", 0, 1e9},
		{"bounce measured", "positive", "link down and up, re-measured at 1G", "exempt",
			"eth0=1G", []step{speed(1000), bounce, speed(1000)}, "fail", 1, 1e9},
		{"removed", "negative", "the interface is removed", "no exemption or expected-speed series left",
			"eth0=1G", []step{speed(1000), remove}, "", absent, absent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Logf("%s: %s; expected: %s", tc.category, tc.description, tc.expected)
			f := linkmonitor.NewPrometheusFixture(t)
			f.Device(1, "eth0", true)
			f.Exceptions(tc.selector)
			for _, s := range tc.steps {
				s(f)
			}
			families := gathered(t, monitorRegistry(t, f.Monitor))
			check := ""
			for _, metric := range families["go_link_monitor_interface_check"].GetMetric() {
				if labelValue(metric, "check") == "max_speed" && metricValue(metric) == 1 {
					check = labelValue(metric, "status")
				}
			}
			exception := seriesValue(families["go_link_monitor_interface_max_speed_exception"], absent)
			expectedBits := seriesValue(families["go_link_monitor_interface_expected_speed_bits_per_second"], absent)
			if check != tc.check || exception != tc.exception || expectedBits != tc.expectedBits {
				t.Fatalf("got max_speed %q, exception %v, expected speed %v; want %q, %v, %v",
					check, exception, expectedBits, tc.check, tc.exception, tc.expectedBits)
			}
		})
	}
}

func TestPrometheusExpectedSpeedFrozen(t *testing.T) {
	t.Log("corner: a snapshot published at 1G, then the link falls to 100M; expected: the old snapshot stays exempt, the new one is not")
	f := linkmonitor.NewPrometheusFixture(t)
	f.Device(1, "eth0", true)
	f.Exceptions("eth0=1G")
	f.Speed(1, 1000, 10000)
	f.Publish(1)
	old := f.Monitor.Snapshot()
	f.Speed(1, 100, 10000)
	f.Publish(1)
	exempt := func(s linkmonitor.Snapshot) (got bool) {
		s.RangeDevices(func(d linkmonitor.DeviceView) bool { got = s.MaximumSpeedException(d); return false })
		return got
	}
	if !exempt(old) || exempt(f.Monitor.Snapshot()) {
		t.Fatalf("old exempt %v, new exempt %v; want true, false", exempt(old), exempt(f.Monitor.Snapshot()))
	}
}

func labelValue(metric *dto.Metric, name string) string {
	for _, label := range metric.GetLabel() {
		if label.GetName() == name {
			return label.GetValue()
		}
	}
	return ""
}

// seriesValue returns the one eth0 series of a family, or absent.
func seriesValue(family *dto.MetricFamily, absent float64) float64 {
	for _, metric := range family.GetMetric() {
		if labelValue(metric, "interface") == "eth0" {
			return metricValue(metric)
		}
	}
	return absent
}

// TestPrometheusRDMAEventsBackend: the backend family is one series naming
// the resolved backend while RDMA events run, and absent otherwise.
func TestPrometheusRDMAEventsBackend(t *testing.T) {
	for _, tc := range []struct {
		name, category, description, expected, backend string
	}{
		{"netlink", "positive", "netlink backend", "one series, backend=netlink", "netlink"},
		{"verbs", "positive", "verbs backend", "one series, backend=verbs", "verbs"},
		{"none", "negative", "RDMA events not configured", "family absent", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Logf("%s: %s; expected: %s", tc.category, tc.description, tc.expected)
			f := linkmonitor.NewPrometheusFixture(t)
			f.Device(1, "eth0", true)
			f.RDMAEventsBackend(tc.backend)
			f.Publish(1)
			family := gathered(t, monitorRegistry(t, f.Monitor))["go_link_monitor_rdma_events_backend_info"]
			if tc.backend == "" {
				if family != nil {
					t.Fatalf("%s: got %v", tc.expected, family)
				}
				return
			}
			if family == nil || len(family.Metric) != 1 || metricValue(family.Metric[0]) != 1 ||
				len(family.Metric[0].Label) != 1 || family.Metric[0].Label[0].GetValue() != tc.backend {
				t.Fatalf("%s: got %v", tc.expected, family)
			}
		})
	}
}

// TestPrometheusRDMAEventsUnsupported is the rt-5-5 finding's fix: a kernel
// that refuses the NLDEV monitor subscription (stock Ubuntu 6.8 ib_core,
// EOPNOTSUPP) must be scrapeable, not a one-shot startup log line. The
// collector_support rows that were supposed to carry "unsupported" need a
// committed RDMA port, and on the refusing kernels none ever commits — so the
// operator saw every rdma_* collector "unknown", zero errors, zero problems,
// while rdma_events_backend_info claimed the netlink path.
func TestPrometheusRDMAEventsUnsupported(t *testing.T) {
	for _, tc := range []struct {
		name, category, description, expected, backend string
		refused                                        bool
		value                                          float64
	}{
		{"refused", "positive", "the latched refusal, stock 6.8 shape", "one series, backend=netlink, value 1", "netlink", true, 1},
		{"supported", "positive", "a kernel with NLDEV monitor support", "one series, value 0", "netlink", false, 0},
		{"verbs", "corner", "the legacy verbs backend, refused", "the gauge follows the claimed backend", "verbs", true, 1},
		{"none", "negative", "RDMA events not configured", "family absent", "", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Logf("%s: %s; expected: %s", tc.category, tc.description, tc.expected)
			f := linkmonitor.NewPrometheusFixture(t)
			f.Device(1, "eth0", true)
			f.RDMAEventsBackend(tc.backend)
			if tc.refused {
				f.RDMAEventsUnsupported()
			}
			f.Publish(1)
			family := gathered(t, monitorRegistry(t, f.Monitor))["go_link_monitor_rdma_events_unsupported"]
			if tc.backend == "" {
				if family != nil {
					t.Fatalf("%s: got %v", tc.expected, family)
				}
				return
			}
			if family == nil || len(family.Metric) != 1 || metricValue(family.Metric[0]) != tc.value ||
				len(family.Metric[0].Label) != 1 || family.Metric[0].Label[0].GetValue() != tc.backend {
				t.Fatalf("%s: got %v", tc.expected, family)
			}
		})
	}
}
