package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"buf.build/go/protovalidate"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"
	"github.com/randomizedcoder/xtcp2/pkg/listener"
	"github.com/randomizedcoder/xtcp2/pkg/listenerauth"
	"github.com/randomizedcoder/xtcp2/pkg/xtcp"
)

// envHelperReset tears down any flag-package state captured by other
// tests that called flag.X(). cmd/xtcp2 uses the global flag set, and
// re-entering defineFlags after flag.Parse would panic with
// "flag redefined". Each test that needs a fresh flagset calls this.
func envHelperReset(t *testing.T) {
	t.Helper()
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
}

// captureLog redirects the standard log output for the duration of the
// callback so debug-printf branches don't pollute test output.
func captureLog(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	orig := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(orig) })
	fn()
	return buf.String()
}

// ───────────────────────────────────────────────────────────────────────
// Typed-env helpers
// ───────────────────────────────────────────────────────────────────────

func TestEnvUint64(t *testing.T) {
	cases := []struct {
		name    string
		key     string
		set     bool
		val     string
		wantVal uint64
		wantOK  bool
	}{
		{name: "unset", key: "TEST_U64_UNSET", set: false, wantOK: false},
		{name: "valid", key: "TEST_U64_OK", set: true, val: "42", wantVal: 42, wantOK: true},
		{name: "zero", key: "TEST_U64_ZERO", set: true, val: "0", wantVal: 0, wantOK: true},
		{name: "unparseable", key: "TEST_U64_BAD", set: true, val: "abc", wantOK: false},
		{name: "empty", key: "TEST_U64_EMPTY", set: true, val: "", wantOK: false},
		// Negative values used to ParseInt-then-cast through uint64,
		// silently producing MaxUint64. Now rejected via ParseUint.
		{name: "negative", key: "TEST_U64_NEG", set: true, val: "-1", wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.set {
				t.Setenv(tc.key, tc.val)
			}
			got, ok := envUint64(tc.key)
			if ok != tc.wantOK {
				t.Fatalf("ok=%v want %v", ok, tc.wantOK)
			}
			if got != tc.wantVal {
				t.Fatalf("got %d want %d", got, tc.wantVal)
			}
		})
	}
}

func TestEnvUint32(t *testing.T) {
	t.Setenv("TEST_U32_OK", "12345")
	if v, ok := envUint32("TEST_U32_OK"); !ok || v != 12345 {
		t.Fatalf("envUint32 ok=%v v=%d", ok, v)
	}
	if _, ok := envUint32("TEST_U32_UNSET"); ok {
		t.Fatal("unset key should return ok=false")
	}
	t.Setenv("TEST_U32_BAD", "not-a-number")
	if _, ok := envUint32("TEST_U32_BAD"); ok {
		t.Fatal("unparseable should return ok=false")
	}
	// Negative values previously wrapped to MaxUint32 via Atoi+cast.
	// ParseUint rejects them.
	t.Setenv("TEST_U32_NEG", "-1")
	if _, ok := envUint32("TEST_U32_NEG"); ok {
		t.Fatal("negative value should return ok=false (would silently wrap to MaxUint32 pre-fix)")
	}
}

func TestEnvFileMode(t *testing.T) {
	const key = "TEST_UNIX_SOCKET_MODE"
	cases := []struct {
		category    string
		description string
		set         bool
		val         string
		expected    uint32
		expectedOK  bool
	}{
		{"positive", "a leading 0 is octal, as for -promUnixSocketMode", true, "0600", 0o600, true},
		{"positive", "group-writable octal", true, "0660", 0o660, true},
		{"positive", "an explicit 0o prefix is octal", true, "0o640", 0o640, true},
		{"positive", "a bare number stays decimal, as documented before", true, "384", 0o600, true},
		{"negative", "unset leaves the default", false, "", 0, false},
		{"negative", "not a number", true, "rw-------", 0, false},
		{"negative", "a negative value", true, "-1", 0, false},
		{"negative", "an 8 is not an octal digit", true, "0680", 0, false},
		{"negative", "decimal 600 is 0o1130, setting the sticky bit", true, "600", 0, false},
		{"boundary", "0777 is the largest mode", true, "0777", 0o777, true},
		{"boundary", "01000 is one past it", true, "01000", 0, false},
		{"boundary", "0 parses; the listener then uses its 0600 default", true, "0", 0, true},
		{"corner", "empty string", true, "", 0, false},
		{"corner", "setuid bits are refused", true, "04755", 0, false},
		{"corner", "surrounding space is not trimmed", true, " 0600", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			t.Logf("%s: %s; expected: %#o ok=%t", tc.category, tc.description, tc.expected, tc.expectedOK)
			if tc.set {
				t.Setenv(key, tc.val)
			}
			got, ok := envFileMode(key)
			if ok != tc.expectedOK || got != tc.expected {
				t.Fatalf("envFileMode(%q) = %#o, %t; expected %#o, %t", tc.val, got, ok, tc.expected, tc.expectedOK)
			}
		})
	}
}

func TestEnvBool(t *testing.T) {
	t.Setenv("TEST_BOOL_TRUE", "true")
	if v, ok := envBool("TEST_BOOL_TRUE"); !ok || !v {
		t.Fatalf("envBool true: ok=%v v=%v", ok, v)
	}
	t.Setenv("TEST_BOOL_ONE", "1")
	if v, ok := envBool("TEST_BOOL_ONE"); !ok || !v {
		t.Fatalf("envBool 1: ok=%v v=%v", ok, v)
	}
	t.Setenv("TEST_BOOL_FALSE", "false")
	if v, ok := envBool("TEST_BOOL_FALSE"); !ok || v {
		t.Fatalf("envBool false: ok=%v v=%v", ok, v)
	}
	if _, ok := envBool("TEST_BOOL_UNSET"); ok {
		t.Fatal("unset key should return ok=false")
	}
	// Unparseable leaves the config default untouched (ok=false) rather than
	// silently flipping the flag.
	t.Setenv("TEST_BOOL_BAD", "yes-please")
	if _, ok := envBool("TEST_BOOL_BAD"); ok {
		t.Fatal("unparseable should return ok=false")
	}
}

func TestEnvDuration(t *testing.T) {
	t.Setenv("TEST_DUR_OK", "3s")
	if d, ok := envDuration("TEST_DUR_OK"); !ok || d != 3*time.Second {
		t.Fatalf("envDuration ok=%v d=%s", ok, d)
	}
	if _, ok := envDuration("TEST_DUR_UNSET"); ok {
		t.Fatal("unset key should return ok=false")
	}
	t.Setenv("TEST_DUR_BAD", "infinity")
	if _, ok := envDuration("TEST_DUR_BAD"); ok {
		t.Fatal("unparseable should return ok=false")
	}
}

func TestEnvString(t *testing.T) {
	t.Setenv("TEST_STR_OK", "hello")
	if v, ok := envString("TEST_STR_OK"); !ok || v != "hello" {
		t.Fatalf("envString ok=%v v=%q", ok, v)
	}
	if _, ok := envString("TEST_STR_UNSET"); ok {
		t.Fatal("unset key should return ok=false")
	}
	// Empty-string set: env reads it as set with empty value.
	t.Setenv("TEST_STR_EMPTY", "")
	if v, ok := envString("TEST_STR_EMPTY"); !ok || v != "" {
		t.Fatalf("empty-string env should be ok=true v=\"\"; got ok=%v v=%q", ok, v)
	}
}

// logEnv only prints when debugLevel > 10. Both branches are tested
// here so the function reaches 100%.
func TestLogEnv(t *testing.T) {
	out := captureLog(t, func() { logEnv("KEY", "x", 11) })
	if !strings.Contains(out, "key:KEY") || !strings.Contains(out, "x") {
		t.Fatalf("logEnv should have printed; got %q", out)
	}
	out = captureLog(t, func() { logEnv("KEY", "x", 0) })
	if out != "" {
		t.Fatalf("logEnv should have been silent at low debug; got %q", out)
	}
}

// ───────────────────────────────────────────────────────────────────────
// Per-category env override helpers
// ───────────────────────────────────────────────────────────────────────

func TestEnvOverridePolling(t *testing.T) {
	c := &xtcp_config.XtcpConfig{}
	t.Setenv("NLTIMEOUTMS", "250")
	t.Setenv("POLL_FREQUENCY", "5s")
	t.Setenv("POLL_TIMEOUT", "2s")
	t.Setenv("MAX_LOOPS", "100")
	t.Setenv("MODULUS", "7")
	t.Setenv("POLL_JITTER_PCT", "35")
	envOverridePolling(c, 0)
	if c.PollJitterPct != 35 {
		t.Errorf("PollJitterPct = %d, want 35", c.PollJitterPct)
	}
	if c.NlTimeoutMilliseconds != 250 {
		t.Errorf("NlTimeoutMilliseconds = %d, want 250", c.NlTimeoutMilliseconds)
	}
	if c.PollFrequency == nil || c.PollFrequency.AsDuration() != 5*time.Second {
		t.Errorf("PollFrequency = %v", c.PollFrequency)
	}
	if c.PollTimeout == nil || c.PollTimeout.AsDuration() != 2*time.Second {
		t.Errorf("PollTimeout = %v", c.PollTimeout)
	}
	if c.MaxLoops != 100 {
		t.Errorf("MaxLoops = %d, want 100", c.MaxLoops)
	}
	if c.Modulus != 7 {
		t.Errorf("Modulus = %d, want 7", c.Modulus)
	}
}

func TestEnvOverridePolling_unset(t *testing.T) {
	// With no env vars set, the config struct keeps its zero values.
	c := &xtcp_config.XtcpConfig{NlTimeoutMilliseconds: 999}
	envOverridePolling(c, 0)
	if c.NlTimeoutMilliseconds != 999 {
		t.Errorf("unset env should leave NlTimeoutMilliseconds at 999, got %d",
			c.NlTimeoutMilliseconds)
	}
}

func TestEnvOverrideDebugPrometheus(t *testing.T) {
	tests := []struct {
		description string
		env         string // "" leaves it unset
		start       bool
		expected    bool
	}{
		{description: "positive: true turns it on", env: "true", expected: true},
		{description: "positive: false turns it off", env: "false", start: true, expected: false},
		{description: "boundary: unset keeps the flag's value", env: "", start: true, expected: true},
		{description: "negative: not a bool keeps the flag's value", env: "yes please", start: true, expected: true},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv("DEBUG_PROMETHEUS", tc.env)
			}
			c := &xtcp_config.XtcpConfig{DebugPrometheus: tc.start}
			envOverrideNetlinker(c, 0)
			if c.DebugPrometheus != tc.expected {
				t.Errorf("DebugPrometheus = %v, expected %v", c.DebugPrometheus, tc.expected)
			}
		})
	}
}

func TestEnvOverrideNetlinker(t *testing.T) {
	c := &xtcp_config.XtcpConfig{}
	t.Setenv("NETLINKERS", "8")
	t.Setenv("NETLINKERS_DONE_CHAN_SIZE", "64")
	t.Setenv("NLMSQSEQ", "1234")
	envOverrideNetlinker(c, 0)
	if c.Netlinkers != 8 || c.NetlinkersDoneChanSize != 64 || c.NlmsgSeq != 1234 {
		t.Errorf("envOverrideNetlinker mismatch: %+v", c)
	}
}

func TestEnvOverridePacket(t *testing.T) {
	c := &xtcp_config.XtcpConfig{}
	t.Setenv("PACKET_SIZE", "4096")
	t.Setenv("PACKETSIZEMPLY", "2")
	t.Setenv("WRITEFILES", "5")
	t.Setenv("CAPTUREPATH", "/tmp/captures/")
	envOverridePacket(c, 0)
	if c.PacketSize != 4096 || c.PacketSizeMply != 2 || c.WriteFiles != 5 ||
		c.CapturePath != "/tmp/captures/" {
		t.Errorf("envOverridePacket mismatch: %+v", c)
	}
}

func TestEnvOverrideMarshalAndDest(t *testing.T) {
	c := &xtcp_config.XtcpConfig{}
	t.Setenv("MARSHAL", "protoJson")
	t.Setenv("DEST", "null")
	t.Setenv("DEST_WRITE_FILES", "3")
	t.Setenv("S3_FLUSH_INTERVAL", "45m")
	t.Setenv("S3_FLUSH_JITTER_PCT", "25")
	t.Setenv("S3_FLUSH_THRESHOLD_JITTER_PCT", "15")
	t.Setenv("S3_UPLOAD_MAX_ATTEMPTS", "7")
	t.Setenv("S3_UPLOAD_BACKOFF_CAP", "90s")
	t.Setenv("S3_QUEUE_DEPTH", "64")
	t.Setenv("S3_MAX_BUFFERED_BYTES", "1048576")
	t.Setenv("S3_SPILL_DIR", "/var/lib/xtcp2/s3spill")
	t.Setenv("S3_SPILL_MAX_BYTES", "2097152")
	envOverrideMarshalAndDest(c, 0)
	envOverrideS3Queue(c, 0)
	if c.MarshalTo != "protoJson" ||
		c.Dest != "null" || c.DestWriteFiles != 3 {
		t.Errorf("envOverrideMarshalAndDest mismatch: %+v", c)
	}
	if c.S3FlushInterval.AsDuration() != 45*time.Minute {
		t.Errorf("S3FlushInterval = %v, want 45m", c.S3FlushInterval.AsDuration())
	}
	if c.S3FlushJitterPct != 25 || c.S3FlushThresholdJitterPct != 15 {
		t.Errorf("S3 flush jitter pcts = %d/%d, want 25/15", c.S3FlushJitterPct, c.S3FlushThresholdJitterPct)
	}
	if c.S3UploadMaxAttempts != 7 {
		t.Errorf("S3UploadMaxAttempts = %d, want 7", c.S3UploadMaxAttempts)
	}
	if c.S3UploadBackoffCap.AsDuration() != 90*time.Second {
		t.Errorf("S3UploadBackoffCap = %v, want 90s", c.S3UploadBackoffCap.AsDuration())
	}
	if c.S3QueueDepth != 64 || c.S3MaxBufferedBytes != 1048576 {
		t.Errorf("S3QueueDepth/S3MaxBufferedBytes = %d/%d, want 64/1048576", c.S3QueueDepth, c.S3MaxBufferedBytes)
	}
	if c.S3SpillDir != "/var/lib/xtcp2/s3spill" || c.S3SpillMaxBytes != 2097152 {
		t.Errorf("S3SpillDir/S3SpillMaxBytes = %q/%d, want /var/lib/xtcp2/s3spill/2097152", c.S3SpillDir, c.S3SpillMaxBytes)
	}
}

// TestEnvOverrideS3SecretFile covers the Docker `_FILE` convention: the S3
// credential is read from a file named by S3_ACCESS_KEY_FILE /
// S3_SECRET_KEY_FILE, the contents are trimmed, and the file form wins over
// the inline S3_ACCESS_KEY / S3_SECRET_KEY env when both are set.
func TestEnvOverrideS3SecretFile(t *testing.T) {
	dir := t.TempDir()
	accessPath := filepath.Join(dir, "access")
	secretPath := filepath.Join(dir, "secret")
	// Trailing newline is intentional — mimics `echo`/`aws ssm get-parameter`
	// output; readSecretFile must trim it.
	if err := os.WriteFile(accessPath, []byte("AKIAFROMFILE\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secretPath, []byte("  secretFromFile  \n"), 0o400); err != nil {
		t.Fatal(err)
	}

	c := &xtcp_config.XtcpConfig{}
	// Inline env set too — the _FILE form should override it.
	t.Setenv("S3_ACCESS_KEY", "inlineAccess")
	t.Setenv("S3_SECRET_KEY", "inlineSecret")
	t.Setenv("S3_ACCESS_KEY_FILE", accessPath)
	t.Setenv("S3_SECRET_KEY_FILE", secretPath)
	envOverrideMarshalAndDest(c, 0)
	if err := applySecretFiles(c); err != nil {
		t.Fatalf("applySecretFiles: %v", err)
	}
	if c.S3AccessKey != "AKIAFROMFILE" {
		t.Errorf("S3AccessKey = %q, want trimmed file contents", c.S3AccessKey)
	}
	if c.S3SecretKey != "secretFromFile" {
		t.Errorf("S3SecretKey = %q, want trimmed file contents", c.S3SecretKey)
	}
}

func TestEnvOverrideKafka(t *testing.T) {
	c := &xtcp_config.XtcpConfig{}
	t.Setenv("TOPIC", "xtcp-test")
	t.Setenv("XTCP_PROTO_FILE", "/srv/proto/xtcp.proto")
	t.Setenv("KAFKA_SCHEMA_URL", "http://schema.local:8081")
	t.Setenv("KAFKA_PRODUCE_TIMEOUT", "750ms")
	envOverrideKafka(c, 0)
	if c.Topic != "xtcp-test" || c.XtcpProtoFile != "/srv/proto/xtcp.proto" ||
		c.KafkaSchemaUrl != "http://schema.local:8081" {
		t.Errorf("envOverrideKafka string fields mismatch: %+v", c)
	}
	if c.KafkaProduceTimeout == nil || c.KafkaProduceTimeout.AsDuration() != 750*time.Millisecond {
		t.Errorf("KafkaProduceTimeout = %v, want 750ms", c.KafkaProduceTimeout)
	}
}

// TestEnvOverrideLabeling covers the five vars that stamp identity on every
// record. It used to cover eight: IPV4_TTL, IPV6_HOP_LIMIT and GRPC_PORT were
// moved to envOverrideListeners when envOverrideLabeling was split for funlen,
// and their assertions moved to TestEnvOverrideListeners with them rather than
// being dropped.
func TestEnvOverrideLabeling(t *testing.T) {
	c := &xtcp_config.XtcpConfig{}
	t.Setenv("LABEL", "prod")
	t.Setenv("TAG", "host=foo")
	t.Setenv("LOCATION", "eu-ro-1")
	t.Setenv("XTCP_HOSTNAME", "runpod435")
	t.Setenv("CONTAINER_ID_RESOLVE", "true")
	envOverrideLabeling(c, 0)
	if c.Label != "prod" || c.Tag != "host=foo" {
		t.Errorf("envOverrideLabeling mismatch: %+v", c)
	}
	if c.Location != "eu-ro-1" || c.Hostname != "runpod435" || !c.ResolveContainerId {
		t.Errorf("envOverrideLabeling identity mismatch: Location=%q Hostname=%q Resolve=%v", c.Location, c.Hostname, c.ResolveContainerId)
	}
	// The three moved vars must no longer be applied here. Asserting their
	// absence is what makes the move a move rather than a duplication: if a
	// later edit re-adds one, the field it writes is no longer owned by one
	// function and the two could disagree.
	if c.Ipv4Ttl != 0 || c.Ipv6HopLimit != 0 || c.GrpcPort != 0 {
		t.Errorf("envOverrideLabeling still applies the three listener vars it handed to envOverrideListeners: Ipv4Ttl=%d Ipv6HopLimit=%d GrpcPort=%d",
			c.Ipv4Ttl, c.Ipv6HopLimit, c.GrpcPort)
	}
}

func TestEnvOverrideListeners(t *testing.T) {
	c := &xtcp_config.XtcpConfig{}
	t.Setenv("GRPC_LISTEN_NETWORK", "unix")
	t.Setenv("GRPC_LISTEN_ADDRESS", "/run/xtcp2/grpc.sock")
	t.Setenv("GRPC_UNIX_SOCKET_MODE", "432")
	t.Setenv("GRPC_UNLINK_STALE_UNIX_SOCKET", "false")
	t.Setenv("PROM_LISTEN_NETWORK", "unix")
	t.Setenv("PROM_LISTEN", "/run/xtcp2/prom.sock")
	t.Setenv("PROM_UNIX_SOCKET_MODE", "384")
	t.Setenv("PROM_UNLINK_STALE_UNIX_SOCKET", "true")
	// Moved here from TestEnvOverrideLabeling along with the vars themselves.
	// All three write top-level scalars rather than going through
	// ensureGrpcListener/ensurePrometheusListener, which is why they need no
	// endpoint to exist first.
	t.Setenv("IPV4_TTL", "3")
	t.Setenv("IPV6_HOP_LIMIT", "9")
	t.Setenv("GRPC_PORT", "9000")

	envOverrideListeners(c, 0)

	if c.Ipv4Ttl != 3 || c.Ipv6HopLimit != 9 {
		t.Errorf("envOverrideListeners ttl mismatch: Ipv4Ttl=%d Ipv6HopLimit=%d", c.Ipv4Ttl, c.Ipv6HopLimit)
	}
	if c.GrpcPort != 9000 {
		t.Errorf("envOverrideListeners GrpcPort = %d, want 9000", c.GrpcPort)
	}

	tests := []struct {
		description     string
		got             *xtcp_config.ListenerEndpoint
		wantAddress     string
		wantMode        uint32
		wantUnlink      bool
		expectedOutcome string
	}{
		{
			description:     "gRPC listener env creates a unix endpoint",
			got:             c.GrpcListener,
			wantAddress:     "/run/xtcp2/grpc.sock",
			wantMode:        0o660,
			wantUnlink:      false,
			expectedOutcome: "gRPC config carries the UDS env settings",
		},
		{
			description:     "Prometheus listener env creates a unix endpoint",
			got:             c.PrometheusListener,
			wantAddress:     "/run/xtcp2/prom.sock",
			wantMode:        0o600,
			wantUnlink:      true,
			expectedOutcome: "Prometheus config carries the UDS env settings",
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if tt.got == nil {
				t.Fatalf("expected outcome %q: endpoint is nil", tt.expectedOutcome)
			}
			if tt.got.Network != xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNIX ||
				tt.got.Address != tt.wantAddress ||
				tt.got.UnixSocketMode != tt.wantMode ||
				tt.got.UnlinkStaleUnixSocket != tt.wantUnlink {
				t.Fatalf("expected outcome %q: got=%+v", tt.expectedOutcome, tt.got)
			}
		})
	}
}

// environmentOverrideConfig wires the six helpers above together. One
// integrated test verifies every category gets dispatched.
func TestEnvironmentOverrideConfig(t *testing.T) {
	c := &xtcp_config.XtcpConfig{}
	t.Setenv("NLTIMEOUTMS", "111")
	t.Setenv("NETLINKERS", "2")
	t.Setenv("PACKET_SIZE", "8192")
	t.Setenv("MARSHAL", "msgpack")
	t.Setenv("TOPIC", "xtcp")
	t.Setenv("LABEL", "qa")
	environmentOverrideConfig(c, 0)
	if c.NlTimeoutMilliseconds != 111 || c.Netlinkers != 2 || c.PacketSize != 8192 ||
		c.MarshalTo != "msgpack" || c.Topic != "xtcp" || c.Label != "qa" {
		t.Errorf("environmentOverrideConfig dispatch failed: %+v", c)
	}
}

// ───────────────────────────────────────────────────────────────────────
// Pointer-mutating overrides for prom + goMaxProcs + debugLevel
// ───────────────────────────────────────────────────────────────────────

func TestEnvironmentOverrideProm(t *testing.T) {
	listen := ":9000"
	path := "/m"
	t.Setenv("PROM_LISTEN", ":9999")
	t.Setenv("PROM_PATH", "/metrics2")
	environmentOverrideProm(&listen, &path, 0)
	if listen != ":9999" || path != "/metrics2" {
		t.Errorf("environmentOverrideProm mismatch: listen=%q path=%q", listen, path)
	}
}

func TestEnvironmentOverrideProm_debugLog(t *testing.T) {
	listen := ":9000"
	path := "/m"
	t.Setenv("PROM_LISTEN", ":1111")
	t.Setenv("PROM_PATH", "/p")
	environmentOverrideProm(&listen, &path, 11) // > 10 → log.Printf branch
	if listen != ":1111" || path != "/p" {
		t.Errorf("debug-log run still must set values; got listen=%q path=%q", listen, path)
	}
}

func TestEnvironmentOverrideDebugLevel_debugLog(t *testing.T) {
	var d uint = 5
	t.Setenv("DEBUG_LEVEL", "9")
	environmentOverrideDebugLevel(&d, 11) // > 10 → log branch
	if d != 9 {
		t.Errorf("d = %d, want 9", d)
	}
}

func TestEnvironmentOverrideGoMaxProcs_debugLog(t *testing.T) {
	var p uint = 4
	t.Setenv("GOMAXPROCS", "8")
	environmentOverrideGoMaxProcs(&p, 11) // > 10 → log branch
	if p != 8 {
		t.Errorf("p = %d, want 8", p)
	}
}

func TestAwaitSignalAndShutdown_completeBeforeTimeout(t *testing.T) {
	sigs := make(chan os.Signal, 1)
	complete := make(chan struct{}, 1)
	_, cancel := context.WithCancel(context.Background())
	var cancelCalled bool
	wrap := func() {
		cancelCalled = true
		cancel()
	}
	done := make(chan struct{})
	go func() {
		awaitSignalAndShutdown(sigs, wrap, complete, 200*time.Millisecond, false, nil)
		close(done)
	}()
	sigs <- syscall.SIGTERM
	time.Sleep(20 * time.Millisecond)
	complete <- struct{}{}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("awaitSignalAndShutdown did not return on complete")
	}
	if !cancelCalled {
		t.Error("cancel() was not called")
	}
}

func TestProbeReady(t *testing.T) {
	serve := func(code int) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
		t.Cleanup(srv.Close)
		_, p, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
		return p
	}
	tests := []struct {
		name, category, description string
		address                     string
		expected                    int
	}{
		{"ready_any_address", "positive", "a listener on all addresses is probed on loopback", ":" + serve(http.StatusOK), 0},
		{"ready_explicit", "positive", "an explicit loopback address is probed as is", "127.0.0.1:" + serve(http.StatusOK), 0},
		{"not_ready", "negative", "503 from /readyz", ":" + serve(http.StatusServiceUnavailable), 1},
		{"unreachable", "boundary", "nothing listening", "127.0.0.1:1", 1},
		{"no_port", "corner", "an address without a port", "127.0.0.1", 1},
	}
	for _, tc := range tests {
		t.Run(tc.category+"/"+tc.name, func(t *testing.T) {
			ep := listener.Endpoint{Network: listener.NetworkTCP, Address: tc.address}
			var rc int
			captureLog(t, func() { rc = probeReady(context.Background(), ep, listenerauth.ClientAuth{}) })
			if rc != tc.expected {
				t.Errorf("%s: rc = %d, want %d", tc.description, rc, tc.expected)
			}
		})
	}
}

// TestRunHealthcheck drives -healthcheck end to end: it finds the health
// listener from the same flags and env as the daemon and sends its
// credential.
func TestRunHealthcheck(t *testing.T) {
	tests := []struct {
		name, category, description string
		args                        func(sock, tokenFile string) []string
		env                         func(sock, tokenFile string) map[string]string
		serverToken                 string
		expected                    int
	}{
		{"listeners_env", "positive", "LISTENERS names the health listener",
			func(string, string) []string { return nil },
			func(sock, _ string) map[string]string {
				return map[string]string{"LISTENERS": "name=h,serves=health+metrics,address=" + sock + ",auth=disabled"}
			}, "", 0},
		{"listener_flag_token", "positive", "the probe sends the listener's token file",
			func(sock, tf string) []string {
				return []string{"-listener", "name=h,serves=health,address=" + sock + ",tokenFile=" + tf}
			},
			func(string, string) map[string]string { return nil }, "tok", 0},
		{"legacy_prom_flags", "positive", "the deprecated -promListen flags still find the listener",
			func(sock, _ string) []string { return []string{"-promListenNetwork", "unix", "-promListen", sock} },
			func(string, string) map[string]string { return map[string]string{"LISTENER_AUTH_MODE": "disabled"} }, "", 0},
		{"no_health_listener", "negative", "no listener serves health",
			func(sock, _ string) []string {
				return []string{"-listener", "name=m,serves=metrics,address=" + sock + ",auth=disabled"}
			},
			func(string, string) map[string]string { return nil }, "", 1},
		{"default_without_token", "negative", "the default listener needs a token the probe does not have",
			func(string, string) []string { return nil },
			func(string, string) map[string]string { return nil }, "", 1},
		{"wrong_token", "boundary", "the listener's token differs from the server's",
			func(sock, tf string) []string {
				return []string{"-listener", "name=h,serves=health,address=" + sock + ",tokenFile=" + tf}
			},
			func(string, string) map[string]string { return nil }, "other", 1},
	}
	for _, tc := range tests {
		t.Run(tc.category+"/"+tc.name, func(t *testing.T) {
			envHelperReset(t)
			dir, err := os.MkdirTemp("/tmp", "xtcp2-hc-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			sock := filepath.Join(dir, "h.sock")
			tf := filepath.Join(dir, "token")
			if err := os.WriteFile(tf, []byte("tok\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatal(err)
			}
			srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.serverToken != "" && r.Header.Get("Authorization") != "Bearer "+tc.serverToken {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				w.WriteHeader(http.StatusOK)
			})}
			go func() { _ = srv.Serve(ln) }()
			t.Cleanup(func() { _ = srv.Close() })
			for k, v := range tc.env(sock, tf) {
				t.Setenv(k, v)
			}
			f := defineFlags()
			if err := flag.CommandLine.Parse(tc.args(sock, tf)); err != nil {
				t.Fatal(err)
			}
			var rc int
			captureLog(t, func() { rc = runHealthcheck(context.Background(), f) })
			if rc != tc.expected {
				t.Errorf("%s: rc = %d, want %d", tc.description, rc, tc.expected)
			}
		})
	}
}

func TestProbeReadyUnix(t *testing.T) {
	raw := func(token string) *xtcp_config.ListenerAuth {
		return &xtcp_config.ListenerAuth{Mode: xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_RAW_TOKEN, RawToken: token}
	}
	hmacKey := func(key string) *xtcp_config.ListenerAuth {
		return &xtcp_config.ListenerAuth{Mode: xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_HMAC_UTC_MINUTE, HmacSharedKey: key}
	}
	tests := []struct {
		category    string
		description string
		server      *xtcp_config.ListenerAuth // nil: /readyz is open
		client      *xtcp_config.ListenerAuth // the probe's own -listenerAuth* config
		notReady    bool
		socket      string // "" uses the listening socket; "missing" a path nothing listens on
		expected    int
	}{
		{"positive", "no auth on either side", nil, &xtcp_config.ListenerAuth{}, false, "", 0},
		{"positive", "the probe sends the matching raw token", raw("read-token"), raw("read-token"), false, "", 0},
		{"positive", "the probe signs with the shared HMAC key", hmacKey("shared"), hmacKey("shared"), false, "", 0},
		{"negative", "a wrong raw token is refused", raw("read-token"), raw("other-token"), false, "", 1},
		{"negative", "auth on the listener but none configured for the probe", raw("read-token"), &xtcp_config.ListenerAuth{}, false, "", 1},
		{"negative", "an HMAC token signed with another key is refused", hmacKey("shared"), hmacKey("other"), false, "", 1},
		{"negative", "an authenticated probe of a not-ready daemon still fails", raw("read-token"), raw("read-token"), true, "", 1},
		{"boundary", "nothing listens on the socket path", nil, &xtcp_config.ListenerAuth{}, false, "missing", 1},
		{"boundary", "an empty socket path fails", nil, &xtcp_config.ListenerAuth{}, false, "empty", 1},
		{"corner", "no client credential sends no header, so an auth-on listener refuses it", raw("read-token"), nil, false, "", 1},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Logf("%s: %s; expected: rc=%d", tc.category, tc.description, tc.expected)
			dir, err := os.MkdirTemp("/tmp", "xtcp2-pr-") // short: sun_path is 108 bytes
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			sock := filepath.Join(dir, "prom.sock")
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatalf("net.Listen(unix): %v", err)
			}
			var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path != "/readyz":
					w.WriteHeader(http.StatusNotFound)
				case tc.notReady:
					w.WriteHeader(http.StatusServiceUnavailable)
				default:
					w.WriteHeader(http.StatusOK)
				}
			})
			if tc.server != nil {
				tc.server.FailureJitterMin = durationpb.New(0)
				tc.server.FailureJitterMax = durationpb.New(0)
				serverAuth, err := listenerauth.New(tc.server)
				if err != nil {
					t.Fatalf("server listenerauth.New: %v", err)
				}
				h = serverAuth.WrapHTTP(h)
			}
			srv := &http.Server{Handler: h, ReadHeaderTimeout: time.Second}
			go func() { _ = srv.Serve(ln) }()
			t.Cleanup(func() { _ = srv.Close() })

			var clientAuth listenerauth.ClientAuth
			if tc.client != nil {
				clientAuth = listenerauth.ClientAuth{RawToken: tc.client.GetRawToken(), HMACSharedKey: tc.client.GetHmacSharedKey()}
			}
			path := sock
			switch tc.socket {
			case "missing":
				path = filepath.Join(t.TempDir(), "missing.sock")
			case "empty":
				path = ""
			}
			ep := listener.Endpoint{Network: listener.NetworkUnix, Address: path}
			if rc := probeReady(context.Background(), ep, clientAuth); rc != tc.expected {
				t.Errorf("rc=%d, want %d", rc, tc.expected)
			}
		})
	}
}

// runMain with a -v flag short-circuits before any daemon launch.
// Reset flag.CommandLine + os.Args around the call so we don't disturb
// global state.
func TestRunMain_version(t *testing.T) {
	envHelperReset(t)
	prevArgs := os.Args
	os.Args = []string{"xtcp2", "-v"}
	t.Cleanup(func() { os.Args = prevArgs })

	stubListeners(t)

	// runMain routes signals and spawns a signal-handler goroutine.
	// The goroutine leak is fine for a test that exits quickly.
	captureLog(t, func() {
		if rc := runMain(t.Context()); rc != 0 {
			t.Errorf("rc = %d, want 0", rc)
		}
	})
}

// runMain with -conf short-circuits after building config (also returns 0).
func TestRunMain_conf(t *testing.T) {
	envHelperReset(t)
	prevArgs := os.Args
	os.Args = []string{"xtcp2", "-conf"}
	t.Cleanup(func() { os.Args = prevArgs })

	stubListeners(t)

	captureLog(t, func() {
		if rc := runMain(t.Context()); rc != 0 {
			t.Errorf("rc = %d, want 0", rc)
		}
	})
}

// runMain happy path with stubbed daemon: parses flags, runs through
// the full setup, then daemonRunner returns immediately.
func TestRunMain_stubbedDaemon(t *testing.T) {
	envHelperReset(t)
	prevArgs := os.Args
	os.Args = []string{"xtcp2", "-dest", "null"}
	t.Cleanup(func() { os.Args = prevArgs })

	stubListeners(t)

	prevDaemon := daemonRunner
	called := false
	daemonRunner = func(context.Context, context.CancelFunc, *xtcp_config.XtcpConfig, []xtcp.GRPCListener) {
		called = true
	}
	t.Cleanup(func() { daemonRunner = prevDaemon })

	captureLog(t, func() {
		if rc := runMain(t.Context()); rc != 0 {
			t.Errorf("rc = %d, want 0", rc)
		}
	})
	if !called {
		t.Error("daemonRunner stub was not invoked")
	}
}

func TestAwaitSignalAndShutdown_timeoutPath(t *testing.T) {
	sigs := make(chan os.Signal, 1)
	complete := make(chan struct{}) // never signaled
	_, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		awaitSignalAndShutdown(sigs, cancel, complete, 30*time.Millisecond, false, nil)
		close(done)
	}()
	sigs <- syscall.SIGINT
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout path did not fire")
	}
}

func TestEnvironmentOverrideGoMaxProcs_garbage(t *testing.T) {
	var p uint = 4
	t.Setenv("GOMAXPROCS", "not-a-number")
	environmentOverrideGoMaxProcs(&p, 0)
	if p != 4 {
		t.Errorf("garbage env should leave p alone; got %d", p)
	}
}

func TestEnvironmentOverrideProm_unset(t *testing.T) {
	listen := ":9000"
	path := "/m"
	environmentOverrideProm(&listen, &path, 0)
	if listen != ":9000" || path != "/m" {
		t.Errorf("unset env should preserve values; got listen=%q path=%q", listen, path)
	}
}

func TestEnvironmentOverrideDebugLevel(t *testing.T) {
	cases := []struct {
		name        string
		envValue    string
		initial     uint
		want        uint
		description string
	}{
		{"set_to_20", "20", 5, 20, "valid value overwrites"},
		{"garbage_left_alone", "garbage", 7, 7, "unparseable env leaves value alone"},
		// Bug 60 regression: Atoi+uint(i) wrapped negative values to
		// MaxUint, silently turning every `if debugLevel > 10` check
		// into "yes". ParseUint rejects the negative input outright.
		{"negative_rejected", "-5", 9, 9, "negative env rejected, value left alone"},
		{"zero_accepted", "0", 11, 0, "zero is a valid debug level"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.initial
			t.Setenv("DEBUG_LEVEL", tc.envValue)
			environmentOverrideDebugLevel(&d, 0)
			if d != tc.want {
				t.Errorf("%s: d = %d, want %d", tc.description, d, tc.want)
			}
		})
	}
}

func TestEnvironmentOverrideGoMaxProcs(t *testing.T) {
	cases := []struct {
		name     string
		envValue string
		initial  uint
		want     uint
	}{
		{"set_to_16", "16", 4, 16},
		{"garbage_left_alone", "abc", 8, 8},
		{"negative_rejected", "-1", 12, 12}, // bug 60 regression
		{"zero_accepted", "0", 6, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.initial
			t.Setenv("GOMAXPROCS", tc.envValue)
			environmentOverrideGoMaxProcs(&p, 0)
			if p != tc.want {
				t.Errorf("p = %d, want %d", p, tc.want)
			}
		})
	}
}

// ───────────────────────────────────────────────────────────────────────
// getDeserializers — pure comma-separated parsing
// ───────────────────────────────────────────────────────────────────────

func TestGetDeserializers(t *testing.T) {
	cases := []struct {
		name        string
		input       string
		envOverride string
		envSet      bool
		want        []string // keys that must be true; rest must be false/absent
	}{
		{name: "empty", input: "", want: nil},
		{name: "single", input: "info", want: []string{"info"}},
		{name: "multiple", input: "info,cong,vegas", want: []string{"info", "cong", "vegas"}},
		{name: "all_keyword", input: "all", want: nil /* checked separately */},
		{name: "default_keyword", input: "default", want: nil /* checked separately */},
		{name: "env_overrides_arg", input: "info", envSet: true, envOverride: "vegas",
			want: []string{"vegas"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.envSet {
				t.Setenv("DESERIALIZERS", tc.envOverride)
			} else {
				os.Unsetenv("DESERIALIZERS")
			}
			got := getDeserializers(tc.input)
			if got == nil {
				t.Fatal("getDeserializers returned nil")
			}
			if tc.name == "all_keyword" {
				if len(got.Enabled) < 5 {
					t.Errorf("all_keyword should enable many deserializers; got %d", len(got.Enabled))
				}
				if !got.Enabled["meminfo"] {
					t.Errorf("all_keyword should include meminfo (explicit opt-in); map=%+v", got.Enabled)
				}
				return
			}
			if tc.name == "default_keyword" {
				if len(got.Enabled) < 5 {
					t.Errorf("default_keyword should enable many deserializers; got %d", len(got.Enabled))
				}
				// meminfo is off by default (redundant with sk_mem_info).
				if got.Enabled["meminfo"] {
					t.Errorf("default_keyword should exclude meminfo; map=%+v", got.Enabled)
				}
				if !got.Enabled["skmem"] {
					t.Errorf("default_keyword should include skmem; map=%+v", got.Enabled)
				}
				return
			}
			for _, want := range tc.want {
				if !got.Enabled[want] {
					t.Errorf("expected %q enabled; map=%+v", want, got.Enabled)
				}
			}
			if tc.input == "" && len(got.Enabled) != 0 {
				t.Errorf("empty input should produce empty map; got %+v", got.Enabled)
			}
		})
	}
}

// ───────────────────────────────────────────────────────────────────────
// printConfig / printFlags — observability sanity (output not parsed,
// just exercise the branches)
// ───────────────────────────────────────────────────────────────────────

func TestPrintConfig(t *testing.T) {
	c := &xtcp_config.XtcpConfig{
		MarshalTo: "protobufList",
		Dest:      "null",
	}
	r, w, _ := os.Pipe()
	orig := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = orig })
	done := make(chan struct{})
	var out strings.Builder
	go func() {
		_, _ = io.Copy(&out, r)
		close(done)
	}()
	printConfig(c, "test snapshot")
	_ = w.Close()
	<-done
	if !strings.Contains(out.String(), "test snapshot") || !strings.Contains(out.String(), "protobufList") {
		t.Errorf("printConfig should include comment + fields; got %q", out.String())
	}
}

// printFlags exercises every flag.Println — verifies the function
// doesn't panic on a populated mainFlags.
func TestPrintFlags(t *testing.T) {
	envHelperReset(t)
	f := &mainFlags{}
	// allocate every field as the real defineFlags would.
	n64 := uint64(0)
	d := time.Second
	n := uint(0)
	s := ""
	b := false
	f.nltimeout = &n64
	f.pollFrequency = &d
	f.pollTimeout = &d
	f.maxLoops = &n64
	f.netlinkers = &n
	f.nlmsgSeq = &n
	f.packetSize = &n64
	f.packetSizeMply = &n
	f.writeFiles = &n
	f.capturePath = &s
	f.modulus = &n64
	f.marshal = &s
	f.columns = &s
	f.envelopeFlushBytes = &n
	f.envelopeFlushRows = &n
	f.kafkaCompression = &s
	f.s3Endpoint = &s
	f.s3Bucket = &s
	f.s3Prefix = &s
	f.s3AccessKey = &s
	f.s3SecretKey = &s
	f.s3Region = &s
	f.s3SkipBucketProbe = &b
	f.s3AllowInsecure = &b
	f.s3CAFile = &s
	f.s3ParquetFlushBytes = &n
	f.pollJitterPct = &n
	f.s3FlushInterval = &d
	f.s3FlushJitterPct = &n
	f.s3FlushThresholdJitterPct = &n
	f.s3UploadMaxAttempts = &n
	f.s3UploadBackoffCap = &d
	f.s3QueueDepth = &n
	f.s3MaxBufferedBytes = &n64
	f.s3SpillDir = &s
	f.s3SpillMaxBytes = &n64
	f.tcpWriteTimeout = &d
	f.tcpQueueDepth = &n
	f.tcpMaxBufferedBytes = &n64
	f.reconcileFrequency = &d
	f.reconcileBeforePoll = &b
	f.reportOwnListenerSockets = &b
	f.maxDumpBytes = &n64
	f.maxRecordsPerNetns = &n64
	f.maxNetns = &n
	f.maxRecordsPerPoll = &n64
	f.ioUringSockstatBatchSize = &n
	f.ioUringSockstatWorkers = &n
	f.reconcileTimeout = &d
	f.maxNetnsPerOwner = &n
	f.maxNetnsAddsPerReconcile = &n
	f.nsDiscovery = &s
	f.pyroscopeUrl = &s
	f.pyroscopeAppName = &s
	f.pyroscopeSampleHz = &n
	f.pyroscopeUploadSec = &n
	f.dest = &s
	f.destWriteFiles = &n
	f.topic = &s
	f.xtcpProtoFile = &s
	f.kafkaSchemaUrl = &s
	f.produceTimeout = &d
	f.listenerAuthMode = &s
	f.listenerRawToken = &s
	f.listenerHMACKey = &s
	f.listenerSignedSkew = &n
	f.listenerJitterMin = &d
	f.listenerJitterMax = &d
	f.listenerAdminMode = &s
	f.listenerAdminToken = &s
	f.listenerAdminHMAC = &s
	f.label = &s
	f.tag = &s
	f.grpcPort = &n
	f.enrichContainer = &b
	f.dockerSocket = &s
	f.enrichLldp = &b
	f.lldpdSocket = &s
	f.lldpdVersionHint = &s
	f.enrichNic = &b
	f.uplinkCount = &n
	f.uplinkInterfaces = &s
	f.populateNsid = &b
	f.grpcListenNetwork = &s
	f.grpcListenAddress = &s
	f.grpcUnixSocketMode = &n
	f.grpcUnlinkStaleUDS = &b
	f.deserializers = &s
	f.promListen = &s
	f.promListenNetwork = &s
	f.promUnixSocketMode = &n
	f.promUnlinkStaleUDS = &b
	f.promPath = &s
	f.goMaxProcs = &n
	f.profileMode = &s
	f.v = &b
	f.conf = &b
	f.d = &n
	f.ioUring = &b
	f.ioUringRecvBatch = &n
	f.ioUringCqeBatch = &n
	f.debugPrometheus = &b
	f.enrichContainer = &b
	f.dockerSocket = &s
	f.enrichLldp = &b
	f.lldpdSocket = &s
	f.lldpdVersionHint = &s
	f.enrichNic = &b
	f.uplinkCount = &n
	f.uplinkInterfaces = &s
	f.populateNsid = &b
	f.enrichAsn = &b
	f.asnDbPath = &s
	f.asnRefreshInterval = &d
	f.ipmetaBootstrapPath = &s
	f.ipmetaCachePath = &s
	f.enrichLocality = &b
	f.localityRefreshInterval = &d
	f.localityEvents = &b
	f.eventsEnable = &b
	f.eventsDest = &s
	f.eventsFlushInterval = &d
	f.eventsFlushRows = &n
	f.eventsFlushBytes = &n
	f.linkMonitor = &b
	f.linkMonitorBaselineFile = &s
	f.linkMonitorSettle = &d
	f.linkMonitorLearnDeadline = &d
	f.linkMonitorResync = &d
	f.linkMonitorStatsInterval = &d
	f.linkMonitorStatsInclude = &s
	f.linkMonitorStatsExclude = &s
	f.linkMonitorNetstatFields = &s
	f.linkMonitorMaxSpeedExceptions = &s
	f.linkMonitorMetricsCoreInclude = &s
	f.linkMonitorMetricsCoreExclude = &s
	f.linkMonitorMetricsAll = &b
	f.linkMonitorCollectionMode = &s
	f.linkMonitorWatchInterval = &d
	f.linkMonitorSlowInterval = &d
	f.linkMonitorOnDemandTTL = &d
	f.linkMonitorOnDemandWait = &d
	f.linkMonitorErrorsWindow = &d
	f.linkMonitorFlapWindow = &d
	f.linkMonitorErrorsClasses = &s
	f.linkMonitorErrorsExclude = &s
	f.linkMonitorMetricsCategories = &s
	f.linkMonitorInterfacePaths = &b
	f.linkMonitorMetricsAllPath = &s
	f.linkMonitorIPPaths = &b
	f.linkMonitorIPMaxBytes = &n
	f.linkMonitorIPListen = &s
	// Redirect stdout so the call doesn't litter test output.
	r, w, _ := os.Pipe()
	orig := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = orig })
	done := make(chan struct{})
	var sink sync.WaitGroup
	sink.Add(1)
	go func() {
		defer sink.Done()
		_, _ = io.Copy(io.Discard, r)
		close(done)
	}()
	printFlags(f)
	_ = w.Close()
	<-done
}

// ───────────────────────────────────────────────────────────────────────
// buildConfig wraps every flag pointer into the protobuf config struct.
// Verify field-for-field mapping with non-default values.
// ───────────────────────────────────────────────────────────────────────

func TestBuildConfig(t *testing.T) {
	envHelperReset(t)
	nl := uint64(150)
	pf := 7 * time.Second
	pt := 3 * time.Second
	ml := uint64(99)
	nlk := uint(3)
	seq := uint(7777)
	psz := uint64(5000)
	psm := uint(2)
	wf := uint(11)
	cp := "/tmp/cap/"
	mod := uint64(13)
	mar := "protoText"
	cols := "hostname,tcpInfoRtt"
	dst := "udp:127.0.0.1:13000"
	dwf := uint(4)
	eventsDest := "file:/tmp/xtcp2-events.bin"
	efi := 900 * time.Millisecond
	efr := uint(64)
	efb := uint(65536)
	topic := "topic1"
	xp := "x.proto"
	ksu := "http://sr"
	pto := 200 * time.Millisecond
	label := "lbl"
	tag := "host=a"
	gp := uint(8888)
	grpcNetwork := "unix"
	grpcAddress := "/tmp/xtcp2-grpc.sock"
	promNetwork := "unix"
	promAddress := "/tmp/xtcp2-prom.sock"
	socketMode := uint(0o660)
	unlinkStale := true
	authMode := "hmac"
	rawToken := "raw-token"
	hmacKey := "hmac-key"
	authSkew := uint(3)
	authJitterMin := 10 * time.Millisecond
	authJitterMax := 40 * time.Millisecond
	adminMode := "raw"
	adminToken := "admin-token"
	adminHMAC := ""
	ttl := uint(3)
	hop := uint(9)
	pl := promAddress
	pp := "/metrics"
	gmp := uint(8)
	pm := ""
	v := false
	conf := false
	d := uint(11)
	iu := true
	iurb := uint(64)
	iucb := uint(128)
	ds := "info,cong"
	pjp := uint(30)
	sfi := 45 * time.Minute
	sfj := uint(25)
	sftj := uint(15)
	suma := uint(7)
	subc := 90 * time.Second
	ssd := "/var/lib/xtcp2/s3spill"
	ssmb := uint64(2 << 30)
	rf := 3 * time.Minute
	rbp := false
	rols := false
	uplinkCount := uint(2)
	uplinkInterfaces := "eth0,eth1"
	ipmetaBootstrap := "/share/xtcp2/ipmeta/bootstrap.lookup.parquet.zst"
	ipmetaCache := "/var/lib/xtcp2/ipmeta/current.lookup.parquet.zst"
	lmBaseline := "/var/lib/xtcp2/lm.json"
	lmInclude, lmExclude, lmNetstat := "^mlx", "^lo$", "^Tcp"
	lmExceptions := "eth8, eth9"
	lmCoreInclude, lmCoreExclude := "go_link_monitor_up_links", "go_link_monitor_build_info"
	lmMode := "on-demand"
	lmWatch, lmSlow, lmTTL := 20*time.Second, 40*time.Second, 5*time.Second
	lmDeadline := 11 * time.Minute
	lmWait, lmErrWindow, lmFlapWindow := 3*time.Second, 4*time.Minute, 5*time.Minute
	lmClasses, lmErrExclude, lmCategories, lmAllPath := "link,drop", "^eth9/.*", "link,rdma", "/all"
	lmIfacePaths, lmIPPaths, lmIPMax := false, true, uint(4096)
	lmIPListen := "127.0.0.1:9089"
	f := &mainFlags{
		nltimeout: &nl, pollFrequency: &pf, pollTimeout: &pt, maxLoops: &ml,
		netlinkers: &nlk, nlmsgSeq: &seq, packetSize: &psz, packetSizeMply: &psm,
		writeFiles: &wf, capturePath: &cp, modulus: &mod, marshal: &mar,
		columns:            &cols,
		envelopeFlushBytes: &wf, envelopeFlushRows: &wf,
		kafkaCompression:          &mar,
		s3Endpoint:                &mar,
		s3Bucket:                  &mar,
		s3Prefix:                  &mar,
		s3AccessKey:               &mar,
		s3SecretKey:               &mar,
		s3Region:                  &mar,
		s3SkipBucketProbe:         &iu,
		s3AllowInsecure:           &iu,
		s3CAFile:                  &mar,
		location:                  &mar,
		hostname:                  &mar,
		resolveContainerId:        &iu,
		s3ParquetFlushBytes:       &wf,
		pollJitterPct:             &pjp,
		s3FlushInterval:           &sfi,
		s3FlushJitterPct:          &sfj,
		s3FlushThresholdJitterPct: &sftj,
		s3UploadMaxAttempts:       &suma,
		s3UploadBackoffCap:        &subc,
		s3QueueDepth:              &wf,
		s3MaxBufferedBytes:        &nl,
		s3SpillDir:                &ssd,
		s3SpillMaxBytes:           &ssmb,
		tcpWriteTimeout:           &rf,
		tcpQueueDepth:             &wf,
		tcpMaxBufferedBytes:       &nl,
		reconcileFrequency:        &rf,
		reconcileBeforePoll:       &rbp,
		reportOwnListenerSockets:  &rols,
		maxDumpBytes:              &nl,
		maxRecordsPerNetns:        &nl,
		maxNetns:                  &wf,
		maxRecordsPerPoll:         &nl,
		ioUringSockstatBatchSize:  &wf,
		ioUringSockstatWorkers:    &wf,
		reconcileTimeout:          &rf,
		maxNetnsPerOwner:          &wf,
		maxNetnsAddsPerReconcile:  &wf,
		nsDiscovery:               &mar,
		pyroscopeUrl:              &mar,
		pyroscopeAppName:          &mar,
		pyroscopeSampleHz:         &wf,
		pyroscopeUploadSec:        &wf,
		dest:                      &dst, destWriteFiles: &dwf,
		topic: &topic, xtcpProtoFile: &xp, kafkaSchemaUrl: &ksu,
		produceTimeout: &pto, label: &label, tag: &tag, grpcPort: &gp,
		enrichContainer: &iu, dockerSocket: &xp, enrichLldp: &iu,
		lldpdSocket: &xp, lldpdVersionHint: &label, enrichNic: &iu,
		uplinkCount: &uplinkCount, uplinkInterfaces: &uplinkInterfaces, populateNsid: &iu,
		grpcListenNetwork: &grpcNetwork, grpcListenAddress: &grpcAddress,
		grpcUnixSocketMode: &socketMode, grpcUnlinkStaleUDS: &unlinkStale,
		listenerAuthMode: &authMode, listenerRawToken: &rawToken,
		listenerHMACKey: &hmacKey, listenerSignedSkew: &authSkew,
		listenerJitterMin: &authJitterMin, listenerJitterMax: &authJitterMax,
		listenerAdminMode: &adminMode, listenerAdminToken: &adminToken, listenerAdminHMAC: &adminHMAC,
		ipv4Ttl: &ttl, ipv6HopLimit: &hop,
		deserializers: &ds, promListen: &pl, promListenNetwork: &promNetwork,
		promUnixSocketMode: &socketMode, promUnlinkStaleUDS: &unlinkStale,
		promPath: &pp, goMaxProcs: &gmp,
		profileMode: &pm, v: &v, conf: &conf, d: &d,
		ioUring: &iu, ioUringRecvBatch: &iurb, ioUringCqeBatch: &iucb, debugPrometheus: &iu,
		enrichAsn: &iu, asnDbPath: &mar, asnRefreshInterval: &rf,
		ipmetaBootstrapPath: &ipmetaBootstrap, ipmetaCachePath: &ipmetaCache,
		enrichLocality: &iu, localityRefreshInterval: &rf, localityEvents: &iu,
		eventsEnable: &iu, eventsDest: &eventsDest, eventsFlushInterval: &efi,
		eventsFlushRows: &efr, eventsFlushBytes: &efb,
		linkMonitor: &iu, linkMonitorBaselineFile: &lmBaseline, linkMonitorSettle: &rf,
		linkMonitorLearnDeadline: &lmDeadline,
		linkMonitorResync:        &subc, linkMonitorStatsInterval: &pf, linkMonitorStatsInclude: &lmInclude,
		linkMonitorStatsExclude: &lmExclude, linkMonitorNetstatFields: &lmNetstat,
		linkMonitorMaxSpeedExceptions: &lmExceptions, linkMonitorMetricsCoreInclude: &lmCoreInclude,
		linkMonitorMetricsCoreExclude: &lmCoreExclude, linkMonitorMetricsAll: &iu,
		linkMonitorCollectionMode: &lmMode, linkMonitorWatchInterval: &lmWatch,
		linkMonitorSlowInterval: &lmSlow, linkMonitorOnDemandTTL: &lmTTL,
		linkMonitorOnDemandWait: &lmWait, linkMonitorErrorsWindow: &lmErrWindow,
		linkMonitorFlapWindow: &lmFlapWindow, linkMonitorErrorsClasses: &lmClasses,
		linkMonitorErrorsExclude: &lmErrExclude, linkMonitorMetricsCategories: &lmCategories,
		linkMonitorInterfacePaths: &lmIfacePaths, linkMonitorMetricsAllPath: &lmAllPath,
		linkMonitorIPPaths: &lmIPPaths, linkMonitorIPMaxBytes: &lmIPMax, linkMonitorIPListen: &lmIPListen,
	}
	des := getDeserializers(*f.deserializers)
	c := buildConfig(f, des)
	checks := []struct {
		field string
		got   any
		want  any
	}{
		{"NlTimeoutMilliseconds", c.NlTimeoutMilliseconds, uint64(150)},
		{"MaxLoops", c.MaxLoops, uint64(99)},
		{"Netlinkers", c.Netlinkers, uint32(3)},
		{"NlmsgSeq", c.NlmsgSeq, uint32(7777)},
		{"PacketSize", c.PacketSize, uint64(5000)},
		{"PacketSizeMply", c.PacketSizeMply, uint32(2)},
		{"WriteFiles", c.WriteFiles, uint32(11)},
		{"CapturePath", c.CapturePath, "/tmp/cap/"},
		{"Modulus", c.Modulus, uint64(13)},
		{"MarshalTo", c.MarshalTo, "protoText"},
		{"CsvColumns", c.CsvColumns, "hostname,tcpInfoRtt"},
		{"Dest", c.Dest, "udp:127.0.0.1:13000"},
		{"DestWriteFiles", c.DestWriteFiles, uint32(4)},
		{"Topic", c.Topic, "topic1"},
		{"XtcpProtoFile", c.XtcpProtoFile, "x.proto"},
		{"KafkaSchemaUrl", c.KafkaSchemaUrl, "http://sr"},
		{"DebugLevel", c.DebugLevel, uint32(11)},
		{"Label", c.Label, "lbl"},
		{"Tag", c.Tag, "host=a"},
		{"Location", c.Location, "protoText"},
		{"Hostname", c.Hostname, "protoText"},
		{"ResolveContainerId", c.ResolveContainerId, true},
		{"GrpcPort", c.GrpcPort, uint32(8888)},
		{"Ipv4Ttl", c.Ipv4Ttl, uint32(3)},
		{"Ipv6HopLimit", c.Ipv6HopLimit, uint32(9)},
		{"S3SkipBucketProbe", c.S3SkipBucketProbe, true},
		{"PollJitterPct", c.PollJitterPct, uint32(30)},
		{"S3FlushInterval", c.S3FlushInterval.AsDuration(), 45 * time.Minute},
		{"S3FlushJitterPct", c.S3FlushJitterPct, uint32(25)},
		{"S3FlushThresholdJitterPct", c.S3FlushThresholdJitterPct, uint32(15)},
		{"S3UploadMaxAttempts", c.S3UploadMaxAttempts, uint32(7)},
		{"S3UploadBackoffCap", c.S3UploadBackoffCap.AsDuration(), 90 * time.Second},
		{"S3QueueDepth", c.S3QueueDepth, uint32(11)},
		{"S3MaxBufferedBytes", c.S3MaxBufferedBytes, uint64(150)},
		{"S3SpillDir", c.S3SpillDir, "/var/lib/xtcp2/s3spill"},
		{"S3SpillMaxBytes", c.S3SpillMaxBytes, uint64(2 << 30)},
		{"ReconcileFrequency", c.ReconcileFrequency.AsDuration(), 3 * time.Minute},
		{"ReconcileBeforePoll", c.ReconcileBeforePoll, false},
		{"IpmetaBootstrapPath", c.IpmetaBootstrapPath, ipmetaBootstrap},
		{"IpmetaCachePath", c.IpmetaCachePath, ipmetaCache},
		{"EventsEnable", c.EventsEnable, true},
		{"EventsDest", c.EventsDest, eventsDest},
		{"EventsFlushIntervalMs", c.EventsFlushIntervalMs, uint32(900)},
		{"EventsFlushThresholdRows", c.EventsFlushThresholdRows, uint32(64)},
		{"EventsFlushThresholdBytes", c.EventsFlushThresholdBytes, uint32(65536)},
		{"LinkMonitor.Enable", c.LinkMonitor.GetEnable(), true},
		{"LinkMonitor.BaselineFile", c.LinkMonitor.GetBaselineFile(), lmBaseline},
		{"LinkMonitor.Settle", c.LinkMonitor.GetSettle().AsDuration(), 3 * time.Minute},
		{"LinkMonitor.LearnDeadline", c.LinkMonitor.GetLearnDeadline().AsDuration(), lmDeadline},
		{"LinkMonitor.Resync", c.LinkMonitor.GetResync().AsDuration(), 90 * time.Second},
		{"LinkMonitor.StatsInterval", c.LinkMonitor.GetStatsInterval().AsDuration(), 7 * time.Second},
		{"LinkMonitor.StatsInclude", c.LinkMonitor.GetStatsInclude(), lmInclude},
		{"LinkMonitor.StatsExclude", c.LinkMonitor.GetStatsExclude(), lmExclude},
		{"LinkMonitor.NetstatFields", c.LinkMonitor.GetNetstatFields(), lmNetstat},
		{"LinkMonitor.MaxSpeedExceptions", fmt.Sprint(c.LinkMonitor.GetMaxSpeedExceptions()), "[eth8 eth9]"},
		{"LinkMonitor.MetricsCoreInclude", c.LinkMonitor.GetMetricsCoreInclude(), lmCoreInclude},
		{"LinkMonitor.MetricsCoreExclude", c.LinkMonitor.GetMetricsCoreExclude(), lmCoreExclude},
		{"LinkMonitor.MetricsAll", c.LinkMonitor.GetMetricsAll(), true},
		{"LinkMonitor.CollectionMode", c.LinkMonitor.GetCollectionMode(), lmMode},
		{"LinkMonitor.WatchInterval", c.LinkMonitor.GetWatchInterval().AsDuration(), lmWatch},
		{"LinkMonitor.SlowInterval", c.LinkMonitor.GetSlowInterval().AsDuration(), lmSlow},
		{"LinkMonitor.OnDemandTtl", c.LinkMonitor.GetOnDemandTtl().AsDuration(), lmTTL},
		{"LinkMonitor.OnDemandWait", c.LinkMonitor.GetOnDemandWait().AsDuration(), lmWait},
		{"LinkMonitor.ErrorWindow", c.LinkMonitor.GetErrorWindow().AsDuration(), lmErrWindow},
		{"LinkMonitor.FlapWindow", c.LinkMonitor.GetFlapWindow().AsDuration(), lmFlapWindow},
		{"LinkMonitor.ErrorClasses", c.LinkMonitor.GetErrorClasses(), lmClasses},
		{"LinkMonitor.ErrorExclude", c.LinkMonitor.GetErrorExclude(), lmErrExclude},
		{"LinkMonitor.MetricsCategories", c.LinkMonitor.GetMetricsCategories(), lmCategories},
		{"LinkMonitor.MetricsInterfacePaths", c.LinkMonitor.GetMetricsInterfacePaths(), lmIfacePaths},
		{"LinkMonitor.MetricsAllPath", c.LinkMonitor.GetMetricsAllPath(), lmAllPath},
		{"LinkMonitor.IpPaths", c.LinkMonitor.GetIpPaths(), lmIPPaths},
		{"LinkMonitor.IpMaxBytes", c.LinkMonitor.GetIpMaxBytes(), uint32(lmIPMax)},
		{"LinkMonitor.IpListen", c.LinkMonitor.GetIpListen(), lmIPListen},
	}
	for _, ck := range checks {
		if ck.got != ck.want {
			t.Errorf("buildConfig: %s = %v, want %v", ck.field, ck.got, ck.want)
		}
	}
	if c.EnabledDeserializers == nil || !c.EnabledDeserializers.Enabled["info"] {
		t.Errorf("EnabledDeserializers should include info: %+v", c.EnabledDeserializers)
	}
	if c.GrpcListener == nil ||
		c.GrpcListener.Network != xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNIX ||
		c.GrpcListener.Address != grpcAddress ||
		c.GrpcListener.UnixSocketMode != uint32(socketMode) ||
		!c.GrpcListener.UnlinkStaleUnixSocket {
		t.Errorf("GrpcListener mismatch: %+v", c.GrpcListener)
	}
	if c.PrometheusListener == nil ||
		c.PrometheusListener.Network != xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNIX ||
		c.PrometheusListener.Address != promAddress ||
		c.PrometheusListener.UnixSocketMode != uint32(socketMode) ||
		!c.PrometheusListener.UnlinkStaleUnixSocket {
		t.Errorf("PrometheusListener mismatch: %+v", c.PrometheusListener)
	}
	if c.ListenerAuth == nil ||
		c.ListenerAuth.Mode != xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_HMAC_UTC_MINUTE ||
		c.ListenerAuth.RawToken != rawToken ||
		c.ListenerAuth.HmacSharedKey != hmacKey ||
		c.ListenerAuth.GetSignedTokenSkewMinutes() != uint32(authSkew) ||
		c.ListenerAuth.GetFailureJitterMin().AsDuration() != authJitterMin ||
		c.ListenerAuth.GetFailureJitterMax().AsDuration() != authJitterMax {
		t.Errorf("ListenerAuth mismatch: %+v", c.ListenerAuth)
	}
	if c.AdminListenerAuth == nil ||
		c.AdminListenerAuth.Mode != xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_RAW_TOKEN ||
		c.AdminListenerAuth.RawToken != adminToken ||
		c.AdminListenerAuth.HmacSharedKey != "" ||
		c.AdminListenerAuth.GetSignedTokenSkewMinutes() != uint32(authSkew) ||
		c.AdminListenerAuth.GetFailureJitterMax().AsDuration() != authJitterMax {
		t.Errorf("AdminListenerAuth mismatch: %+v", c.AdminListenerAuth)
	}
}

// validBaselineConfig returns an XtcpConfig that passes protovalidate, so
// TestConfigValidation_bounds can mutate one field per case and attribute any
// failure to that field. S3UploadMaxAttempts is set to a valid value because
// its constraint is gte:1 (0 would fail).
func validBaselineConfig() *xtcp_config.XtcpConfig {
	return &xtcp_config.XtcpConfig{
		NlTimeoutMilliseconds:  1000,
		PollFrequency:          durationpb.New(10 * time.Second),
		PollTimeout:            durationpb.New(5 * time.Second),
		Netlinkers:             4,
		NetlinkersDoneChanSize: 100,
		NlmsgSeq:               1,
		Modulus:                2,
		MarshalTo:              "protobufList",
		CapturePath:            "./",
		Topic:                  "xtcp",
		XtcpProtoFile:          "/x.proto",
		KafkaSchemaUrl:         "http://localhost:18081",
		Dest:                   "null",
		DebugLevel:             11,
		GrpcPort:               8889,
		IoUringRecvBatchSize:   64,
		IoUringCqeBatchSize:    128,
		S3UploadMaxAttempts:    10,
	}
}

// TestConfigValidation_bounds exercises the buf.validate constraints on the new
// jitter/backoff fields: positive (in-range), boundary (edge values), and
// negative (out-of-range) cases, plus the 0=derive corners for the durations.
func TestConfigValidation_bounds(t *testing.T) {
	if err := protovalidate.Validate(validBaselineConfig()); err != nil {
		t.Fatalf("baseline config should be valid, got: %v", err)
	}
	tests := []struct {
		name    string
		mutate  func(*xtcp_config.XtcpConfig)
		wantErr bool
	}{
		// poll_jitter_pct: lte 100
		{"positive poll_jitter_pct=20", func(c *xtcp_config.XtcpConfig) { c.PollJitterPct = 20 }, false},
		{"boundary poll_jitter_pct=0", func(c *xtcp_config.XtcpConfig) { c.PollJitterPct = 0 }, false},
		{"boundary poll_jitter_pct=100", func(c *xtcp_config.XtcpConfig) { c.PollJitterPct = 100 }, false},
		{"negative poll_jitter_pct=101", func(c *xtcp_config.XtcpConfig) { c.PollJitterPct = 101 }, true},
		// s3_flush_jitter_pct: lte 100
		{"boundary s3_flush_jitter_pct=100", func(c *xtcp_config.XtcpConfig) { c.S3FlushJitterPct = 100 }, false},
		{"negative s3_flush_jitter_pct=101", func(c *xtcp_config.XtcpConfig) { c.S3FlushJitterPct = 101 }, true},
		// s3_flush_threshold_jitter_pct: lte 100
		{"boundary s3_flush_threshold_jitter_pct=100", func(c *xtcp_config.XtcpConfig) { c.S3FlushThresholdJitterPct = 100 }, false},
		{"negative s3_flush_threshold_jitter_pct=101", func(c *xtcp_config.XtcpConfig) { c.S3FlushThresholdJitterPct = 101 }, true},
		// s3_upload_max_attempts: gte 1, lte 100
		{"boundary s3_upload_max_attempts=1", func(c *xtcp_config.XtcpConfig) { c.S3UploadMaxAttempts = 1 }, false},
		{"boundary s3_upload_max_attempts=100", func(c *xtcp_config.XtcpConfig) { c.S3UploadMaxAttempts = 100 }, false},
		{"negative s3_upload_max_attempts=0", func(c *xtcp_config.XtcpConfig) { c.S3UploadMaxAttempts = 0 }, true},
		{"negative s3_upload_max_attempts=101", func(c *xtcp_config.XtcpConfig) { c.S3UploadMaxAttempts = 101 }, true},
		// s3_queue_depth: lte 4096, 0 = default
		{"boundary s3_queue_depth=0", func(c *xtcp_config.XtcpConfig) { c.S3QueueDepth = 0 }, false},
		{"boundary s3_queue_depth=4096", func(c *xtcp_config.XtcpConfig) { c.S3QueueDepth = 4096 }, false},
		{"negative s3_queue_depth=4097", func(c *xtcp_config.XtcpConfig) { c.S3QueueDepth = 4097 }, true},
		// s3_max_buffered_bytes: any value, 0 = no byte bound
		{"positive s3_max_buffered_bytes=64MiB", func(c *xtcp_config.XtcpConfig) { c.S3MaxBufferedBytes = 64 << 20 }, false},
		// s3_spill_dir: max_len 4096, no control characters
		{"positive s3_spill_dir path", func(c *xtcp_config.XtcpConfig) { c.S3SpillDir = "/var/lib/xtcp2/s3spill" }, false},
		{"boundary s3_spill_dir 4096 chars", func(c *xtcp_config.XtcpConfig) { c.S3SpillDir = "/" + strings.Repeat("d", 4095) }, false},
		{"negative s3_spill_dir 4097 chars", func(c *xtcp_config.XtcpConfig) { c.S3SpillDir = "/" + strings.Repeat("d", 4096) }, true},
		{"negative s3_spill_dir newline", func(c *xtcp_config.XtcpConfig) { c.S3SpillDir = "/var/lib/x\ny" }, true},
		// operator strings: existing max_len, plus no control characters
		{"positive hostname utf8", func(c *xtcp_config.XtcpConfig) { c.Hostname = "café-01.example" }, false},
		{"boundary hostname 253 chars", func(c *xtcp_config.XtcpConfig) { c.Hostname = strings.Repeat("h", 253) }, false},
		{"negative hostname 254 chars", func(c *xtcp_config.XtcpConfig) { c.Hostname = strings.Repeat("h", 254) }, true},
		{"negative hostname ESC", func(c *xtcp_config.XtcpConfig) { c.Hostname = "h\x1b[2Jx" }, true},
		{"negative location newline", func(c *xtcp_config.XtcpConfig) { c.Location = "syd\n" }, true},
		{"negative location DEL", func(c *xtcp_config.XtcpConfig) { c.Location = "syd\x7f" }, true},
		{"positive label with spaces", func(c *xtcp_config.XtcpConfig) { c.Label = "edge pop 1" }, false},
		{"boundary label 40 chars", func(c *xtcp_config.XtcpConfig) { c.Label = strings.Repeat("l", 40) }, false},
		{"negative label NUL", func(c *xtcp_config.XtcpConfig) { c.Label = "a\x00b" }, true},
		{"negative tag C1 U+0085", func(c *xtcp_config.XtcpConfig) { c.Tag = "a\u0085b" }, true},
		{"corner tag U+00A0 (first non-C1)", func(c *xtcp_config.XtcpConfig) { c.Tag = "a\u00a0b" }, false},
		// durations: gte 0, with 0 = derive (valid)
		{"positive s3_flush_interval=45m", func(c *xtcp_config.XtcpConfig) { c.S3FlushInterval = durationpb.New(45 * time.Minute) }, false},
		{"corner s3_flush_interval=0 (derive)", func(c *xtcp_config.XtcpConfig) { c.S3FlushInterval = durationpb.New(0) }, false},
		{"negative s3_flush_interval<0", func(c *xtcp_config.XtcpConfig) { c.S3FlushInterval = durationpb.New(-time.Second) }, true},
		{"positive s3_upload_backoff_cap=90s", func(c *xtcp_config.XtcpConfig) { c.S3UploadBackoffCap = durationpb.New(90 * time.Second) }, false},
		{"negative s3_upload_backoff_cap<0", func(c *xtcp_config.XtcpConfig) { c.S3UploadBackoffCap = durationpb.New(-time.Second) }, true},
		// listener endpoint: mode is permission bits only and network enum must be defined.
		{"positive grpc_listener unix mode 0600", func(c *xtcp_config.XtcpConfig) {
			c.GrpcListener = &xtcp_config.ListenerEndpoint{
				Network:        xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNIX,
				Address:        "/run/xtcp2/grpc.sock",
				UnixSocketMode: 0o600,
			}
		}, false},
		{"boundary grpc_listener unix mode 0777", func(c *xtcp_config.XtcpConfig) {
			c.GrpcListener = &xtcp_config.ListenerEndpoint{
				Network:        xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNIX,
				Address:        "/run/xtcp2/grpc.sock",
				UnixSocketMode: 0o777,
			}
		}, false},
		{"negative grpc_listener unix mode 01000", func(c *xtcp_config.XtcpConfig) {
			c.GrpcListener = &xtcp_config.ListenerEndpoint{
				Network:        xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNIX,
				Address:        "/run/xtcp2/grpc.sock",
				UnixSocketMode: 0o1000,
			}
		}, true},
		{"negative grpc_listener undefined network", func(c *xtcp_config.XtcpConfig) {
			c.GrpcListener = &xtcp_config.ListenerEndpoint{
				Network: xtcp_config.ListenerNetwork(99),
				Address: "/run/xtcp2/grpc.sock",
			}
		}, true},
		// listener auth: schema only in this slice, but validate boundaries now.
		{"positive listener_auth disabled", func(c *xtcp_config.XtcpConfig) {
			c.ListenerAuth = &xtcp_config.ListenerAuth{Mode: xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_DISABLED}
		}, false},
		{"boundary listener_auth skew 5", func(c *xtcp_config.XtcpConfig) {
			c.ListenerAuth = &xtcp_config.ListenerAuth{SignedTokenSkewMinutes: proto.Uint32(5)}
		}, false},
		{"negative listener_auth skew 6", func(c *xtcp_config.XtcpConfig) {
			c.ListenerAuth = &xtcp_config.ListenerAuth{SignedTokenSkewMinutes: proto.Uint32(6)}
		}, true},
		{"corner listener_auth equal jitter bounds", func(c *xtcp_config.XtcpConfig) {
			c.ListenerAuth = &xtcp_config.ListenerAuth{
				FailureJitterMin: durationpb.New(50 * time.Millisecond),
				FailureJitterMax: durationpb.New(50 * time.Millisecond),
			}
		}, false},
		{"negative listener_auth jitter max below min", func(c *xtcp_config.XtcpConfig) {
			c.ListenerAuth = &xtcp_config.ListenerAuth{
				FailureJitterMin: durationpb.New(200 * time.Millisecond),
				FailureJitterMax: durationpb.New(20 * time.Millisecond),
			}
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := validBaselineConfig()
			tt.mutate(c)
			err := protovalidate.Validate(c)
			if tt.wantErr && err == nil {
				t.Errorf("expected a validation error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("unexpected validation error: %v", err)
			}
		})
	}
}

// startProfile returns a no-op closure for empty mode; cpu/mem modes
// would require disk artifacts so we only test the no-op path here.
func TestStartProfile_emptyMode(t *testing.T) {
	stop := startProfile("", 0)
	if stop == nil {
		t.Fatal("startProfile should always return a non-nil closure")
	}
	// Empty mode → noop Stop().
	stop()
}

// defineFlags must register every flag without panicking and produce
// the correct mainFlags shape (every pointer populated).
func TestDefineFlags(t *testing.T) {
	envHelperReset(t)
	f := defineFlags()
	// Spot-check a handful of pointers; if any are nil, the binary
	// would panic at parse time.
	if f.nltimeout == nil || f.pollFrequency == nil || f.dest == nil ||
		f.grpcPort == nil || f.d == nil || f.profileMode == nil {
		t.Fatalf("defineFlags returned an incomplete mainFlags: %+v", f)
	}
}

// ───────────────────────────────────────────────────────────────────────
// versionString + prepareConfig — split out of main() so the version /
// -conf short-circuits are testable.
// ───────────────────────────────────────────────────────────────────────

func TestVersionString(t *testing.T) {
	// commit/date/version are filled by -ldflags at build time; in the
	// test binary they're empty strings. The function should still
	// produce a sentence with the constant tokens.
	got := versionString()
	if !strings.Contains(got, "xtcp commit:") {
		t.Errorf("versionString missing prefix; got %q", got)
	}
}

func TestPrepareConfig_versionFlag(t *testing.T) {
	envHelperReset(t)
	f := defineFlags()
	tt := true
	f.v = &tt
	c, done := prepareConfig(f)
	if !done {
		t.Error("-v should produce done=true")
	}
	if c != nil {
		t.Error("-v should produce nil config")
	}
}

func TestPrepareConfig_confFlag(t *testing.T) {
	envHelperReset(t)
	f := defineFlags()
	tt := true
	f.conf = &tt
	c, done := prepareConfig(f)
	if !done {
		t.Error("-conf should produce done=true")
	}
	if c == nil {
		t.Error("-conf should still build the config")
	}
}

func TestPrepareConfig_runPath(t *testing.T) {
	envHelperReset(t)
	f := defineFlags()
	c, done := prepareConfig(f)
	if done {
		t.Error("no short-circuit flag → done=false")
	}
	if c == nil {
		t.Error("non-short-circuit path should produce a non-nil config")
	}
}

func TestDefaultDestFor(t *testing.T) {
	// lookup stub returns a recognizable default per scheme so we can assert
	// the single-library branch resolves through it.
	lookup := func(scheme string) string { return scheme + ":resolved" }

	tests := []struct {
		name string
		libs []string
		want string
	}{
		{"no library dests → stdout (min flavor)", nil, stdoutDestCst},
		{"empty slice → stdout", []string{}, stdoutDestCst},
		{"single library dest → its default", []string{"s3parquet"}, "s3parquet:resolved"},
		{"multiple library dests → kafka (full flavor)", []string{"kafka", "nats"}, destCst},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := defaultDestFor(tt.libs, lookup); got != tt.want {
				t.Errorf("defaultDestFor(%v) = %q, want %q", tt.libs, got, tt.want)
			}
		})
	}
}

// TestEnvOverrideEnrichmentAsnLocality covers the ASN + locality environment
// overrides handled by envOverrideEnrichment: valid values are applied, unset
// and unparseable values leave the config untouched.
//
// These used to be handled by envOverrideLabeling, whose name covered five of
// the twenty-four vars it applied. The funlen split moved all sixteen
// enrichment vars out, and this test re-points at the function that owns them
// now rather than at the one it was written against.
func TestEnvOverrideEnrichmentAsnLocality(t *testing.T) {
	tests := []struct {
		description string
		env         map[string]string
		want        func(c *xtcp_config.XtcpConfig) bool
	}{
		// positive
		{"ENRICH_ASN=true enables ASN enrichment", map[string]string{"ENRICH_ASN": "true"},
			func(c *xtcp_config.XtcpConfig) bool { return c.EnrichAsnEnable }},
		{"ASN_DB_PATH sets the artifact path verbatim", map[string]string{"ASN_DB_PATH": "/var/lib/xtcp/feeds.parquet"},
			func(c *xtcp_config.XtcpConfig) bool { return c.AsnDbPath == "/var/lib/xtcp/feeds.parquet" }},
		{"ASN_REFRESH_INTERVAL=30m parses as a duration", map[string]string{"ASN_REFRESH_INTERVAL": "30m"},
			func(c *xtcp_config.XtcpConfig) bool { return c.AsnRefreshInterval.AsDuration() == 30*time.Minute }},
		{"IPMETA_BOOTSTRAP_PATH sets the bootstrap artifact path verbatim", map[string]string{"IPMETA_BOOTSTRAP_PATH": "/share/xtcp2/ipmeta/bootstrap.lookup.parquet.zst"},
			func(c *xtcp_config.XtcpConfig) bool {
				return c.IpmetaBootstrapPath == "/share/xtcp2/ipmeta/bootstrap.lookup.parquet.zst"
			}},
		{"IPMETA_CACHE_PATH sets the writable cache artifact path verbatim", map[string]string{"IPMETA_CACHE_PATH": "/var/lib/xtcp2/ipmeta/current.lookup.parquet.zst"},
			func(c *xtcp_config.XtcpConfig) bool {
				return c.IpmetaCachePath == "/var/lib/xtcp2/ipmeta/current.lookup.parquet.zst"
			}},
		{"ENRICH_LOCALITY=1 enables locality enrichment", map[string]string{"ENRICH_LOCALITY": "1"},
			func(c *xtcp_config.XtcpConfig) bool { return c.EnrichLocalityEnable }},
		{"LOCALITY_REFRESH_INTERVAL=90s parses as a duration", map[string]string{"LOCALITY_REFRESH_INTERVAL": "90s"},
			func(c *xtcp_config.XtcpConfig) bool { return c.LocalityRefreshInterval.AsDuration() == 90*time.Second }},
		{"LOCALITY_EVENTS=true enables the rtnetlink listener", map[string]string{"LOCALITY_EVENTS": "true"},
			func(c *xtcp_config.XtcpConfig) bool { return c.LocalityEventsEnable && !c.EnrichLocalityEnable }},
		{"all five together", map[string]string{
			"ENRICH_ASN": "true", "ASN_DB_PATH": "/f.parquet", "ASN_REFRESH_INTERVAL": "1h",
			"IPMETA_BOOTSTRAP_PATH": "/bootstrap.zst", "IPMETA_CACHE_PATH": "/cache.zst",
			"ENRICH_LOCALITY": "true", "LOCALITY_REFRESH_INTERVAL": "2m"},
			func(c *xtcp_config.XtcpConfig) bool {
				return c.EnrichAsnEnable && c.AsnDbPath == "/f.parquet" && c.AsnRefreshInterval.AsDuration() == time.Hour &&
					c.IpmetaBootstrapPath == "/bootstrap.zst" && c.IpmetaCachePath == "/cache.zst" &&
					c.EnrichLocalityEnable && c.LocalityRefreshInterval.AsDuration() == 2*time.Minute
			}},
		// negative — unset leaves zero values
		{"nothing set -> all zero", map[string]string{},
			func(c *xtcp_config.XtcpConfig) bool {
				return !c.EnrichAsnEnable && c.AsnDbPath == "" && c.AsnRefreshInterval == nil &&
					c.IpmetaBootstrapPath == "" && c.IpmetaCachePath == "" &&
					!c.EnrichLocalityEnable && c.LocalityRefreshInterval == nil && !c.LocalityEventsEnable
			}},
		{"ENRICH_ASN=maybe (unparseable bool) is ignored", map[string]string{"ENRICH_ASN": "maybe"},
			func(c *xtcp_config.XtcpConfig) bool { return !c.EnrichAsnEnable }},
		{"ASN_REFRESH_INTERVAL=soon (unparseable duration) is ignored", map[string]string{"ASN_REFRESH_INTERVAL": "soon"},
			func(c *xtcp_config.XtcpConfig) bool { return c.AsnRefreshInterval == nil }},
		// boundary
		{"ENRICH_ASN=false explicitly false", map[string]string{"ENRICH_ASN": "false"},
			func(c *xtcp_config.XtcpConfig) bool { return !c.EnrichAsnEnable }},
		{"LOCALITY_EVENTS=0 explicitly false", map[string]string{"LOCALITY_EVENTS": "0"},
			func(c *xtcp_config.XtcpConfig) bool { return !c.LocalityEventsEnable }},
		{"ASN_REFRESH_INTERVAL=0 -> zero duration set (load once)", map[string]string{"ASN_REFRESH_INTERVAL": "0"},
			func(c *xtcp_config.XtcpConfig) bool {
				return c.AsnRefreshInterval != nil && c.AsnRefreshInterval.AsDuration() == 0
			}},
		// corner
		{"ASN_DB_PATH set to empty string is applied as empty", map[string]string{"ASN_DB_PATH": ""},
			func(c *xtcp_config.XtcpConfig) bool { return c.AsnDbPath == "" }},
		{"IPMETA_BOOTSTRAP_PATH set to empty string is applied as empty", map[string]string{"IPMETA_BOOTSTRAP_PATH": ""},
			func(c *xtcp_config.XtcpConfig) bool { return c.IpmetaBootstrapPath == "" }},
		{"IPMETA_CACHE_PATH set to empty string is applied as empty", map[string]string{"IPMETA_CACHE_PATH": ""},
			func(c *xtcp_config.XtcpConfig) bool { return c.IpmetaCachePath == "" }},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			for _, k := range []string{"ENRICH_ASN", "ASN_DB_PATH", "ASN_REFRESH_INTERVAL", "IPMETA_BOOTSTRAP_PATH", "IPMETA_CACHE_PATH", "ENRICH_LOCALITY", "LOCALITY_REFRESH_INTERVAL", "LOCALITY_EVENTS"} {
				if v, ok := tc.env[k]; ok {
					t.Setenv(k, v)
				} else {
					t.Setenv(k, "")
					_ = os.Unsetenv(k) // t.Setenv registered the restore; Unsetenv makes "absent" observable
				}
			}
			c := &xtcp_config.XtcpConfig{}
			envOverrideEnrichment(c, 0)
			if !tc.want(c) {
				t.Errorf("config after env override does not match expectation: %+v", c)
			}
		})
	}
}

func TestCheckNoPositional(t *testing.T) {
	tests := []struct {
		description string
		args        []string
		expected    string // "" for no error, else a substring of it
	}{
		{description: "positive: no arguments left", args: nil, expected: ""},
		{description: "positive: an empty list", args: []string{}, expected: ""},
		{
			description: "negative: a stray path",
			args:        []string{"/run/xtcp2-asn/current.lookup.parquet.zst"},
			expected:    `unexpected argument "/run/xtcp2-asn/current.lookup.parquet.zst"`,
		},
		{description: "boundary: several name the first", args: []string{"a", "b"}, expected: `unexpected argument "a"`},
		{description: "corner: an empty string", args: []string{""}, expected: `unexpected argument ""`},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			err := checkNoPositional(tc.args)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if tc.expected == "" {
				if err != nil {
					t.Fatalf("got %q, want nil", got)
				}
				return
			}
			if !strings.Contains(got, tc.expected) {
				t.Fatalf("got %q, want it to contain %q", got, tc.expected)
			}
		})
	}
}

// TestRunMainRejectsPositional drives the real flag set: the argv the old
// space-joined ExecStart produced for `-ipmetaBootstrapPath ""` must stop the
// daemon with exit 2 before it starts, not run with the cache path dropped.
// Every row leads with -v, so a daemon that skipped the check would return 0
// at the version short-circuit instead of starting.
func TestRunMainRejectsPositional(t *testing.T) {
	tests := []struct {
		description string
		argv        []string
		expected    int
	}{
		{
			description: "negative: an empty value lost to joining",
			argv:        []string{"xtcp2", "-v", "-ipmetaBootstrapPath", "-ipmetaCachePath", "/run/xtcp2-asn/current.lookup.parquet.zst"},
			expected:    2,
		},
		{
			description: "positive: the empty value quoted",
			argv:        []string{"xtcp2", "-v", "-ipmetaBootstrapPath", "", "-ipmetaCachePath", "/x"},
			expected:    0,
		},
		{description: "corner: a flag after the positional is dropped", argv: []string{"xtcp2", "-v", "stray", "-frequency", "1s"}, expected: 2},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			envHelperReset(t)
			prevArgs := os.Args
			os.Args = tc.argv
			t.Cleanup(func() { os.Args = prevArgs })
			stubListeners(t)
			captureLog(t, func() {
				if rc := runMain(t.Context()); rc != tc.expected {
					t.Errorf("rc = %d, want %d", rc, tc.expected)
				}
			})
		})
	}
}

// TestEnvOverrideReconcileLimits: the FP-5 gate and reconcile-limit env vars
// override their flags (0 included); unset or unparsable keeps the flag value.
func TestEnvOverrideReconcileLimits(t *testing.T) {
	type got struct {
		perPoll                     uint64
		batch, workers, owner, adds uint32
		timeout                     time.Duration
	}
	flagCfg := func() *xtcp_config.XtcpConfig {
		return &xtcp_config.XtcpConfig{
			MaxRecordsPerPoll:        maxRecordsPerPollCst,
			IoUringSockstatBatchSize: uint32(ioUringSockstatBatchSizeCst),
			IoUringSockstatWorkers:   uint32(ioUringSockstatWorkersCst),
			ReconcileTimeout:         durationpb.New(reconcileTimeoutCst),
			MaxNetnsPerOwner:         uint32(maxNetnsPerOwnerCst),
			MaxNetnsAddsPerReconcile: uint32(maxNetnsAddsPerReconcileCst),
		}
	}
	defaults := got{1 << 20, 64, 4, 64, 256, time.Second}
	tests := []struct {
		name        string
		category    string
		description string
		env         map[string]string
		expected    got
	}{
		{name: "defaults", category: "P", description: "no env keeps the flag defaults", expected: defaults},
		{name: "env_set", category: "P", description: "each env var overrides its flag",
			env: map[string]string{"MAX_RECORDS_PER_POLL": "200000", "IO_URING_SOCKSTAT_BATCH_SIZE": "128",
				"IO_URING_SOCKSTAT_WORKERS": "8", "MAX_NETNS_PER_OWNER": "10", "MAX_NETNS_ADDS_PER_RECONCILE": "32",
				"RECONCILE_TIMEOUT": "250ms"},
			expected: got{200000, 128, 8, 10, 32, 250 * time.Millisecond}},
		{name: "env_zero", category: "B", description: "0 turns the gate, quota, add rate and timeout off",
			env: map[string]string{"MAX_RECORDS_PER_POLL": "0", "MAX_NETNS_PER_OWNER": "0",
				"MAX_NETNS_ADDS_PER_RECONCILE": "0", "RECONCILE_TIMEOUT": "0s"},
			expected: got{0, 64, 4, 0, 0, 0}},
		{name: "env_invalid", category: "N", description: "unparsable values keep the flag defaults",
			env: map[string]string{"MAX_RECORDS_PER_POLL": "lots", "IO_URING_SOCKSTAT_BATCH_SIZE": "-1",
				"MAX_NETNS_PER_OWNER": "4294967296", "RECONCILE_TIMEOUT": "soon"},
			expected: defaults},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			c := flagCfg()
			envOverrideCaps(c, 0)
			g := got{c.MaxRecordsPerPoll, c.IoUringSockstatBatchSize, c.IoUringSockstatWorkers,
				c.MaxNetnsPerOwner, c.MaxNetnsAddsPerReconcile, c.ReconcileTimeout.AsDuration()}
			if g != tc.expected {
				t.Errorf("%s: got %+v, expected %+v", tc.description, g, tc.expected)
			}
		})
	}
}

// TestEnvOverrideCaps: MAX_DUMP_BYTES, MAX_RECORDS_PER_NETNS and MAX_NETNS
// override the flag values, 0 included (it turns a cap off); unset or
// unparsable leaves the flag value.
func TestEnvOverrideCaps(t *testing.T) {
	flagCfg := func() *xtcp_config.XtcpConfig {
		return &xtcp_config.XtcpConfig{
			MaxDumpBytes:       maxDumpBytesCst,
			MaxRecordsPerNetns: maxRecordsPerNetnsCst,
			MaxNetns:           uint32(maxNetnsCst),
		}
	}
	tests := []struct {
		name        string
		category    string
		description string
		env         map[string]string
		expected    [3]uint64
	}{
		{name: "flags_env_defaults", category: "P", description: "no env keeps the flag defaults",
			expected: [3]uint64{256 << 20, 1 << 18, 4096}},
		{name: "env_set", category: "P", description: "each env var overrides its cap",
			env:      map[string]string{"MAX_DUMP_BYTES": "1048576", "MAX_RECORDS_PER_NETNS": "1000", "MAX_NETNS": "16"},
			expected: [3]uint64{1 << 20, 1000, 16}},
		{name: "env_zero", category: "B", description: "0 turns every cap off",
			env:      map[string]string{"MAX_DUMP_BYTES": "0", "MAX_RECORDS_PER_NETNS": "0", "MAX_NETNS": "0"},
			expected: [3]uint64{0, 0, 0}},
		{name: "env_invalid", category: "N", description: "unparsable values leave the flag defaults",
			env:      map[string]string{"MAX_DUMP_BYTES": "lots", "MAX_RECORDS_PER_NETNS": "-1", "MAX_NETNS": "4294967296"},
			expected: [3]uint64{256 << 20, 1 << 18, 4096}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			c := flagCfg()
			envOverrideCaps(c, 0)
			got := [3]uint64{c.MaxDumpBytes, c.MaxRecordsPerNetns, uint64(c.MaxNetns)}
			if got != tc.expected {
				t.Errorf("%s: caps %v, expected %v", tc.description, got, tc.expected)
			}
		})
	}
}

// TestNsDiscoveryConfig: -nsDiscovery from flag, env and validation.
func TestNsDiscoveryConfig(t *testing.T) {
	ptr := func(s string) *string { return &s }
	tests := []struct {
		description   string
		flag          string
		env           *string // nil: NS_DISCOVERY unset
		expected      string
		expectedValid bool
	}{
		{description: "positive: the flag default is auto", flag: nsDiscoveryCst, expected: "auto", expectedValid: true},
		{description: "positive: the env var overrides the flag", flag: "auto", env: ptr("proc"), expected: "proc", expectedValid: true},
		{description: "positive: listns is accepted", flag: "listns", expected: "listns", expectedValid: true},
		{description: "positive: proc is accepted", flag: "proc", expected: "proc", expectedValid: true},
		{description: "negative: an unknown method from the flag fails validation", flag: "inotify", expected: "inotify", expectedValid: false},
		{description: "negative: an unknown method from the env fails validation", flag: "auto", env: ptr("netlink"), expected: "netlink", expectedValid: false},
		{description: "boundary: an empty flag value is valid and means auto", flag: "", expected: "", expectedValid: true},
		{description: "boundary: an empty env var keeps the flag value", flag: "proc", env: ptr(""), expected: "proc", expectedValid: true},
		{description: "boundary: a blank env var keeps the flag value", flag: "listns", env: ptr("   "), expected: "listns", expectedValid: true},
		{description: "corner: spaces around the env value are trimmed", flag: "auto", env: ptr(" listns\t"), expected: "listns", expectedValid: true},
		{description: "corner: the value is case-sensitive", flag: "LISTNS", expected: "LISTNS", expectedValid: false},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if tt.env != nil {
				t.Setenv("NS_DISCOVERY", *tt.env)
			}
			c := validBaselineConfig()
			c.NsDiscovery = tt.flag
			envOverrideCaps(c, 0)
			if c.NsDiscovery != tt.expected {
				t.Errorf("NsDiscovery = %q, expected %q", c.NsDiscovery, tt.expected)
			}
			// Only this field's rule is under test: other fields of the
			// baseline may carry violations of their own.
			err := protovalidate.Validate(c)
			valid := err == nil || !strings.Contains(err.Error(), "ns_discovery")
			if valid != tt.expectedValid {
				t.Errorf("Validate = %v, expected ns_discovery valid=%t", err, tt.expectedValid)
			}
		})
	}
}
