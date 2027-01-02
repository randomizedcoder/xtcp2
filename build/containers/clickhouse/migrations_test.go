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

// This file is the harness shared by the migration tests. Each migration has
// a file with its own fields and guards.
//
// Use only disposable containers on a private network. No published ports,
// host data mounts, or connections to a developer's Kafka or ClickHouse.

// migrationFields names the columns one migration adds. The harness strips
// them to build the old layout, stamps them on the records it sends, and
// counts them with the SQL condition.
type migrationFields struct {
	names []string
	cond  string
	stamp func(r *record.XtcpFlatRecord)
}

// guard is a run of a migration that must stop without touching the live
// Kafka table or its views. setup is applied first and recoverSQL last.
type guard struct {
	description string
	setup       string
	// raw runs the file as shipped, with its default topic, instead of the
	// test's topic.
	raw        bool
	expected   string
	recoverSQL string
}

var clickhouseVersions = []struct {
	description string
	image       string
	expected    string
}{
	{"legacy nested ProtobufList reader", "25.3-alpine", "25.3"},
	{"current top-level ProtobufList reader", "26.7.38.18-alpine", "26.7"},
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

// startCluster starts Redpanda and ClickHouse on a private network. label
// names the containers after the migration under test.
func startCluster(t *testing.T, label, version string) cluster {
	t.Helper()
	name := fmt.Sprintf("xtcp-%s-%d", label, time.Now().UnixNano())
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

// installSchema installs the ClickHouse format schema, without f's columns
// when old is true.
func (db cluster) installSchema(old bool, f migrationFields) {
	schema := db.file("format_schemas/xtcp_flat_record.proto")
	if old {
		schema = f.strip(`(?m)^\s*\w+ (\w+) +.*$`, schema)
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

// strip removes text with one of the names in place of the capture group.
func (f migrationFields) strip(pattern, text string) string {
	alts := strings.Join(f.names, "|")
	re := regexp.MustCompile(strings.Replace(pattern, `(\w+)`, "("+alts+")", 1))
	return re.ReplaceAllString(text, "")
}

// init installs the schema and runs the shipped DDL, without f's columns when
// old is true, reading topic.
func (db cluster) init(topic string, old bool, f migrationFields) {
	db.installSchema(old, f)
	db.must("", "exec", db.broker, "rpk", "topic", "create", topic, "-p", "1", "-r", "1")
	db.query("CREATE DATABASE xtcp ENGINE=Atomic")
	for _, suffix := range []string{"", "_kafka", "_mv", "_errors_mv"} {
		ddl := db.file("initdb.d/sql/xtcp_xtcp_flat_records" + suffix + ".sql")
		if old {
			ddl = f.strip(`(?m)^    (\w+) +.*$`, ddl)
		}
		db.query(strings.ReplaceAll(ddl, "= 'xtcp',", "= '"+topic+"',"))
	}
}

// send writes one envelope of epoch rows to topic, each stamped with f.
func (db cluster) send(topic string, f migrationFields, epochs ...uint32) {
	env := &record.Envelope{}
	for _, epoch := range epochs {
		row := &record.XtcpFlatRecord{SchemaVersion: epoch, TimestampNs: time.Now().UnixNano()}
		if epoch == 2 {
			f.stamp(row)
		}
		env.Row = append(env.Row, row)
	}
	var data bytes.Buffer
	if _, err := protodelim.MarshalTo(&data, env); err != nil {
		db.t.Fatal(err)
	}
	db.must(data.String(), "exec", "-i", db.broker, "rpk", "topic", "produce", topic, "-f", "%v")
}

// checkUpgrade installs fresh with f's columns, then upgrades a database
// that was created without them, running the migration a second time on a
// queued batch. It also checks that each guard stops the migration.
func (db cluster) checkUpgrade(f migrationFields, path string, guards []guard) {
	rows := fmt.Sprintf(
		"SELECT count(),countIf(schema_version=0),countIf(schema_version=1),countIf(%s) FROM xtcp.xtcp_flat_records", f.cond)
	db.init("fresh", false, f)
	db.send("fresh", f, 2)
	db.waitFor(rows, "1\t0\t0\t1")
	db.query("DROP DATABASE xtcp SYNC; SYSTEM DROP FORMAT SCHEMA CACHE FOR Protobuf")

	// Warm the server cache and commit a record with the old schema.
	db.init("upgrade", true, f)
	db.send("upgrade", f, 2)
	db.waitFor("SELECT count() FROM xtcp.xtcp_flat_records_v2", "1")
	db.installSchema(false, f)
	raw := db.file(path)
	migration := strings.ReplaceAll(raw, "= 'xtcp',", "= 'upgrade',")
	db.checkGuards(raw, migration, guards)
	db.query(migration)
	db.waitFor(rows, "1\t0\t0\t0")
	db.send("upgrade", f, 0, 1, 2)
	db.waitFor(rows, "4\t1\t1\t1")

	// Pause the test consumer to queue a mixed batch before the second swap.
	db.query("DETACH TABLE xtcp.xtcp_flat_records_kafka SYNC")
	db.send("upgrade", f, 0, 1, 2)
	db.query("ATTACH TABLE xtcp.xtcp_flat_records_kafka")
	db.query(migration)
	db.waitFor(rows, "7\t2\t2\t2")
	if got := db.query("SELECT count() FROM xtcp.xtcp_flat_records_errors"); got != "0" {
		db.t.Fatalf("unexpected parse errors: %s", got)
	}
	db.must("\x80", "exec", "-i", db.broker, "rpk", "topic", "produce", "upgrade", "-f", "%v")
	db.waitFor("SELECT count() FROM xtcp.xtcp_flat_records_errors", "1")
}

func (db cluster) checkGuards(raw, migration string, guards []guard) {
	const live = "SELECT uuid, arraySort(dependencies_table) FROM system.tables WHERE database='xtcp' AND name='xtcp_flat_records_kafka'"
	before := db.query(live)
	for _, tc := range guards {
		if tc.setup != "" {
			db.query(tc.setup)
		}
		sql := migration
		if tc.raw {
			sql = raw
		}
		out, err := docker(sql, "exec", "-i", db.server, "clickhouse-client", "--multiquery")
		if err == nil || !strings.Contains(out, tc.expected) {
			db.t.Fatalf("%s: expected %q, got %q", tc.description, tc.expected, out)
		}
		if db.query(live) != before {
			db.t.Fatalf("%s: live table or views changed", tc.description)
		}
		db.query(tc.recoverSQL)
	}
}
