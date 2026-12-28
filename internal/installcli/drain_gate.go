package installcli

import (
	"fmt"
	"strconv"
	"strings"
)

// The PASS lines of items 2 and 3 as uw-drain-check writes them (internal/draincheck, write).
const (
	drainOpen   = "2 PASS open-attempts=0"
	drainJudged = "3 PASS pending-judgments=0"
)

// drainIdentity reports whether line is, whole, the writer's PASS line of item 1 for the manifest the gate sent.
// The number of tasks is the one field that is not the manifest's.
func drainIdentity(m drainManifest, line string) bool {
	head := fmt.Sprintf("1 PASS identity scope=%s reader=uw_reader old=%s new=%s cluster=%s:%d/%s daemon=%s old-unit=%s workflow=%s tasks=",
		m.Scope, m.OldDigest, m.NewDigest, m.Cluster.Host, m.Cluster.Port, m.Cluster.Database, m.Daemon, m.OldUnit, m.Workflow)
	tail := fmt.Sprintf(" q4=%s uid=%d", m.Q4, m.ExecutionUIDs[0])
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(line, head), tail))
	return err == nil && n >= 0 && line == head+strconv.Itoa(n)+tail
}

// gate prints the whole report and judges only this: the exit status is 0 or 1, one RESULT line and no other
// agrees with it, and items 1, 2 and 3 each have one line, their PASS line (item 1 that of manifest m). Items 4
// to 6 and the cleanup lines are not read: the check's RESULT covers them.
func (u *upgradeRun) gate(m drainManifest, res Result) error {
	var items [3][]string
	var results, missing []string
	for _, line := range strings.Split(strings.TrimSuffix(res.Stdout, newline), newline) {
		u.say("drain: %s", line)
		if f := strings.Fields(line); len(f) == 4 && f[0] == "1" && f[1] == "REFUSED" && f[2] == "ASSIGNMENT_MISSING" {
			missing = append(missing, f[3])
		}
		switch {
		case strings.HasPrefix(line, "1 "):
			items[0] = append(items[0], line)
		case strings.HasPrefix(line, "2 "):
			items[1] = append(items[1], line)
		case strings.HasPrefix(line, "3 "):
			items[2] = append(items[2], line)
		case strings.HasPrefix(line, "RESULT"):
			results = append(results, line)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("the current model assignment has no entry for %s: store a revision that has them (docs/install.md, Upgrade and roll back), then run the upgrade again", strings.Join(missing, ", "))
	}
	if res.Exit != 0 && res.Exit != 1 {
		return fmt.Errorf("the drain check ended abnormally (exit %d): %s", res.Exit, lastLine(res.Stderr))
	}
	passes := [3]bool{
		len(items[0]) == 1 && drainIdentity(m, items[0][0]),
		len(items[1]) == 1 && items[1][0] == drainOpen,
		len(items[2]) == 1 && items[2][0] == drainJudged,
	}
	var refused []string
	for i, ok := range passes {
		switch {
		case ok:
		case len(items[i]) == 0:
			refused = append(refused, fmt.Sprintf("item %d has no line", i+1))
		default:
			refused = append(refused, items[i]...)
		}
	}
	result := "RESULT PASS"
	if res.Exit == 1 {
		result = "RESULT REFUSED"
	}
	if len(refused) == 0 && strings.Join(results, newline) != result {
		refused = []string{fmt.Sprintf("no single RESULT line agrees with exit %d", res.Exit)}
	}
	if len(refused) == 0 {
		return nil
	}
	if tail := lastLine(res.Stderr); tail != "" {
		refused = append(refused, tail)
	}
	return fmt.Errorf("the drain check refused: %s", strings.Join(refused, "; "))
}
