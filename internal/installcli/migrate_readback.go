package installcli

import (
	"fmt"
	"strconv"
	"strings"
)

// migrationTable is the migrations' own table: uw-migrate adds one row to it for every step it
// applies, so its count is the one the read-back expects to change.
const migrationTable = "goose_db_version"

// readBack lists every mismatch after the migration: the version, the rows of every table that was
// there before (the migrations' own table M1's count plus one per step applied from the version the
// upgrade found), and the current model assignment. Nothing is rolled back by itself: the stop
// names the choice.
func (u *upgradeRun) readBack() error {
	var miss []string
	if n, err := readDBVersion(u.ctx, u.env); err != nil || n != schema {
		miss = append(miss, fmt.Sprintf("the version is %d, not %d", n, schema))
	}
	rows, err := sqlText(u.ctx, u.env, "read the rows", sqlRows)
	now := map[string]string{}
	for _, w := range strings.Fields(rows) {
		k, v, _ := strings.Cut(w, "=")
		now[k] = v
	}
	adds := map[string]bool{}
	for n := u.n + 1; n <= schema; n++ {
		for _, t := range addedRows[n] {
			adds[t] = true
		}
	}
	for _, w := range strings.Fields(u.known("rows")) {
		k, v, _ := strings.Cut(w, "=")
		word := "had"
		if had, aerr := strconv.Atoi(v); k == migrationTable && aerr == nil {
			v, word = strconv.Itoa(had+schema-u.n), "want"
		} else if aerr == nil && adds[k] { // the rows that the migrations added, and no other
			added, qerr := sqlText(u.ctx, u.env, "read the added rows", fmt.Sprintf(sqlAddedRows, k, u.n))
			more, cerr := strconv.Atoi(added)
			if qerr != nil || cerr != nil {
				miss = append(miss, k+": the added rows cannot be read")
			}
			v, word = strconv.Itoa(had+more), "want"
		}
		if err != nil || now[k] != v {
			miss = append(miss, fmt.Sprintf("%s has %s rows, %s %s", k, now[k], word, v))
		}
	}
	if a, err := sqlText(u.ctx, u.env, "read the model assignment", sqlAssignment); err != nil || a != u.known("assignment") {
		miss = append(miss, "the current model assignment is "+a+", was "+u.known("assignment"))
	}
	if len(miss) > 0 {
		return fmt.Errorf("read-back mismatch: %s", strings.Join(miss, "; "))
	}
	u.say("migrate: the database is at %d; every table's rows and the model assignment are as before", schema)
	return nil
}
