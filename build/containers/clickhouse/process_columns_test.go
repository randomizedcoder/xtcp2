//go:build clickhouse_integration

package clickhouse_test

import (
	"testing"

	record "github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
)

// processFields are the columns process-columns.sql adds. The values are a
// PID, a process name and a start time in nanoseconds since the epoch.
var processFields = migrationFields{
	names: []string{"proc_pid", "proc_name", "proc_start_time_ns"},
	cond:  "proc_pid=1234 AND proc_name='sshd' AND proc_start_time_ns=1700000000000000000",
	stamp: func(r *record.XtcpFlatRecord) {
		r.ProcPid, r.ProcName, r.ProcStartTimeNs = 1234, "sshd", 1700000000000000000
	},
}

var processGuards = []guard{
	{"missing prerequisite", "ALTER TABLE xtcp.xtcp_flat_records_v2 DROP COLUMN platform", false,
		"Apply platform-columns.sql",
		"ALTER TABLE xtcp.xtcp_flat_records_v2 ADD COLUMN platform LowCardinality(String) AFTER daemon_version"},
	{"custom topic and consumer group", "", true,
		"Kafka settings differ", "DROP TABLE xtcp.xtcp_flat_records_kafka_process_swap SYNC"},
}

func TestProcessMigration(t *testing.T) {
	for _, tc := range clickhouseVersions {
		t.Run(tc.description, func(t *testing.T) {
			db := startCluster(t, "process", tc.image)
			db.waitFor("SELECT extract(version(), '^[0-9]+[.][0-9]+')", tc.expected)
			db.checkUpgrade(processFields, "sql/migrations/process-columns.sql", processGuards)
		})
	}
}
