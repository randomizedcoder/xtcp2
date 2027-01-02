//go:build clickhouse_integration

package clickhouse_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protodelim"

	record "github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
)

// Use only disposable containers on a private network. No published ports,
// host data mounts, or connections to a developer's Kafka or ClickHouse.
func TestPlatformMigration(t *testing.T) {
	for _, tc := range []struct {
		description string
		image       string
		expected    string
	}{
		{"legacy nested ProtobufList reader", "25.3-alpine", "25.3"},
		{"current top-level ProtobufList reader", "26.7.38.18-alpine", "26.7"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			db := startCluster(t, tc.image)
			db.waitFor("SELECT extract(version(), '^[0-9]+[.][0-9]+')", tc.expected)
			db.checkUpgrade()
		})
	}
}

type cluster struct {
	t              *testing.T
	server, broker string
	nested         bool
}

func docker(input string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (db cluster) must(input string, args ...string) string {
	db.t.Helper()
	out, err := docker(input, args...)
	if err != nil {
		db.t.Fatalf("docker %v failed: %v\n%s", args, err, out)
	}
	return out
}

func startCluster(t *testing.T, version string) cluster {
	t.Helper()
	name := fmt.Sprintf("xtcp-platform-%d", time.Now().UnixNano())
	db := cluster{t, name + "-ch", name + "-rp", strings.HasPrefix(version, "25.")}
	db.must("", "network", "create", "--internal", name)
	t.Cleanup(func() { db.must("", "network", "rm", name) })
	start := func(container string, args ...string) {
		base := []string{"run", "--rm", "-d", "--network", name, "--name", container, "--cpus=2"}
		db.must("", slices.Concat(base, args)...)
		t.Cleanup(func() { db.must("", "stop", "-t", "10", container) })
	}
	start(db.broker, "--memory=2g", "--network-alias", "redpanda-0",
		"docker.redpanda.com/redpandadata/redpanda:v24.3.8", "redpanda", "start",
		"--mode", "dev-container", "--smp", "1", "--memory", "768M", "--reserve-memory", "0M",
		"--overprovisioned", "--kafka-addr", "0.0.0.0:9092", "--advertise-kafka-addr", "redpanda-0:9092")
	start(db.server, "--memory=12g", "--ulimit", "nofile=262144:262144", "clickhouse/clickhouse-server:"+version)
	return db
}

func (db cluster) query(sql string) string {
	db.t.Helper()
	return db.must(sql, "exec", "-i", db.server, "clickhouse-client", "--multiquery")
}

func (db cluster) waitFor(sql, expected string) {
	db.t.Helper()
	end := time.Now().Add(100 * time.Second)
	for {
		out, err := docker(sql, "exec", "-i", db.server, "clickhouse-client", "--multiquery")
		if err == nil && out == expected {
			return
		}
		if time.Now().After(end) {
			db.t.Fatalf("%s: expected %q, got %q (%v)", sql, expected, out, err)
		}
		time.Sleep(time.Second)
	}
}

func (db cluster) file(path string) string {
	db.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		db.t.Fatal(err)
	}
	return string(data)
}

func (db cluster) installSchema(old bool) {
	schema := db.file("format_schemas/xtcp_flat_record.proto")
	if old {
		schema = regexp.MustCompile(`(?m)^\s*string (platform|kernel_version) +.*$`).ReplaceAllString(schema, "")
	}
	if db.nested {
		cmd := exec.CommandContext(db.t.Context(), "sed", "-f", "sql/migrations/protobuf-list-25.3.sed")
		cmd.Stdin = strings.NewReader(schema)
		out, err := cmd.Output()
		if err != nil {
			db.t.Fatal(err)
		}
		schema = string(out)
	}
	db.must(schema, "exec", "-i", db.server, "sh", "-c", "cat >/var/lib/clickhouse/format_schemas/xtcp_flat_record.proto")
}

func (db cluster) init(topic string, old bool) {
	db.installSchema(old)
	db.must("", "exec", db.broker, "rpk", "topic", "create", topic, "-p", "1", "-r", "1")
	db.query("CREATE DATABASE xtcp ENGINE=Atomic")
	for _, suffix := range []string{"", "_kafka", "_mv", "_errors_mv"} {
		ddl := db.file("initdb.d/sql/xtcp_xtcp_flat_records" + suffix + ".sql")
		if old {
			ddl = regexp.MustCompile("(?m)^    (platform|kernel_version) +.*$").ReplaceAllString(ddl, "")
		}
		db.query(strings.ReplaceAll(ddl, "= 'xtcp',", "= '"+topic+"',"))
	}
}

func (db cluster) send(topic string, epochs ...uint32) {
	env := &record.Envelope{}
	for _, epoch := range epochs {
		row := &record.XtcpFlatRecord{SchemaVersion: epoch, TimestampNs: time.Now().UnixNano()}
		if epoch == 2 {
			row.Platform, row.KernelVersion = "linux", "7.4-test"
		}
		env.Row = append(env.Row, row)
	}
	var data bytes.Buffer
	if _, err := protodelim.MarshalTo(&data, env); err != nil {
		db.t.Fatal(err)
	}
	db.must(data.String(), "exec", "-i", db.broker, "rpk", "topic", "produce", topic, "-f", "%v")
}

func (db cluster) checkUpgrade() {
	const rows = "SELECT count(),countIf(schema_version=0),countIf(schema_version=1),countIf(platform='linux' AND kernel_version='7.4-test') FROM xtcp.xtcp_flat_records"
	db.init("fresh", false)
	db.send("fresh", 2)
	db.waitFor(rows, "1\t0\t0\t1")
	db.query("DROP DATABASE xtcp SYNC; SYSTEM DROP FORMAT SCHEMA CACHE FOR Protobuf")

	// Warm the server cache and commit a record with the old schema.
	db.init("upgrade", true)
	db.send("upgrade", 2)
	db.waitFor("SELECT count() FROM xtcp.xtcp_flat_records_v2", "1")
	db.installSchema(false)
	raw := db.file("sql/migrations/platform-columns.sql")
	migration := strings.ReplaceAll(raw, "= 'xtcp',", "= 'upgrade',")
	db.checkGuards(raw, migration)
	db.query(migration)
	db.waitFor(rows, "1\t0\t0\t0")
	db.send("upgrade", 0, 1, 2)
	db.waitFor(rows, "4\t1\t1\t1")

	// Pause the test consumer to queue a mixed batch before the second swap.
	db.query("DETACH TABLE xtcp.xtcp_flat_records_kafka SYNC")
	db.send("upgrade", 0, 1, 2)
	db.query("ATTACH TABLE xtcp.xtcp_flat_records_kafka")
	db.query(migration)
	db.waitFor(rows, "7\t2\t2\t2")
	if got := db.query("SELECT count() FROM xtcp.xtcp_flat_records_errors"); got != "0" {
		db.t.Fatalf("unexpected parse errors: %s", got)
	}
	db.must("\x80", "exec", "-i", db.broker, "rpk", "topic", "produce", "upgrade", "-f", "%v")
	db.waitFor("SELECT count() FROM xtcp.xtcp_flat_records_errors", "1")
}

func (db cluster) checkGuards(raw, migration string) {
	const live = "SELECT uuid, arraySort(dependencies_table) FROM system.tables WHERE database='xtcp' AND name='xtcp_flat_records_kafka'"
	before := db.query(live)
	for _, tc := range []struct {
		description, setup, sql, expected, recoverSQL string
	}{
		{"missing prerequisite", "ALTER TABLE xtcp.xtcp_flat_records_v2 DROP COLUMN nsid_assigned", migration, "Apply nsid-assigned.sql",
			"ALTER TABLE xtcp.xtcp_flat_records_v2 ADD COLUMN nsid_assigned Bool AFTER nsid"},
		{"custom topic and consumer group", "", raw, "Kafka settings differ", "DROP TABLE xtcp.xtcp_flat_records_kafka_platform_swap SYNC"},
	} {
		if tc.setup != "" {
			db.query(tc.setup)
		}
		out, err := docker(tc.sql, "exec", "-i", db.server, "clickhouse-client", "--multiquery")
		if err == nil || !strings.Contains(out, tc.expected) {
			db.t.Fatalf("%s: expected %q, got %q", tc.description, tc.expected, out)
		}
		if db.query(live) != before {
			db.t.Fatalf("%s: live table or views changed", tc.description)
		}
		db.query(tc.recoverSQL)
	}
}
