//go:build clickhouse_integration

package clickhouse_test

import (
	"testing"

	record "github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
)

// platformFields are the columns platform-columns.sql adds.
var platformFields = migrationFields{
	names: []string{"platform", "kernel_version"},
	cond:  "platform='linux' AND kernel_version='7.4-test'",
	stamp: func(r *record.XtcpFlatRecord) { r.Platform, r.KernelVersion = "linux", "7.4-test" },
}

var platformGuards = []guard{
	{"missing prerequisite", "ALTER TABLE xtcp.xtcp_flat_records_v2 DROP COLUMN nsid_assigned", false,
		"Apply nsid-assigned.sql",
		"ALTER TABLE xtcp.xtcp_flat_records_v2 ADD COLUMN nsid_assigned Bool AFTER nsid"},
	{"custom topic and consumer group", "", true,
		"Kafka settings differ", "DROP TABLE xtcp.xtcp_flat_records_kafka_platform_swap SYNC"},
}

func TestPlatformMigration(t *testing.T) {
	for _, tc := range clickhouseVersions {
		t.Run(tc.description, func(t *testing.T) {
			db := startCluster(t, "platform", tc.image)
			db.waitFor("SELECT extract(version(), '^[0-9]+[.][0-9]+')", tc.expected)
			db.checkUpgrade(platformFields, "sql/migrations/platform-columns.sql", platformGuards)
		})
	}
}
