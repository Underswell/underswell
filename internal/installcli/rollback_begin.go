package installcli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// beginRollback finds what goes back: the open upgrade, whose journal the rollback takes over, or else
// the last upgrade of release.json, one level only. It runs R1 and R2, which change nothing, then opens
// the rollback's journal with the upgrade's facts. An open rollback is resumed as it is once it changed
// something (else asAsked).
func beginRollback(ctx context.Context, std IO, env Env, c Command) (*upgradeRun, error) {
	j, open, err := LoadJournal(env.StateDir)
	if err != nil {
		return nil, err
	}
	r, _, err := LoadRelease(env.StateDir)
	if err != nil {
		return nil, err
	}
	upgrade, newer, older, facts := j.ID, j.To, j.From, j.Facts
	switch {
	case open && j.Kind == "rollback":
		upgrade, newer, older = j.Facts["upgrade"], j.From, j.To
	case open:
	case r.LastUpgrade == nil || r.LastUpgrade.State != "upgraded" || r.Previous == nil:
		return nil, errors.New("no upgrade to roll back: a rollback goes back one level, after an upgrade")
	default:
		var closed Journal
		path := filepath.Join(env.StateDir, "upgrades", r.LastUpgrade.ID, "journal.json")
		if _, err := loadStrict(path, "the upgrade's journal", &closed); err != nil {
			return nil, err
		}
		upgrade, newer, older, facts = closed.ID, r.Current.Version, r.Previous.Version, closed.Facts
	}
	u, err := newUpgradeRun(ctx, std, env, newer)
	if err != nil {
		return nil, err
	}
	p, err := readPlaced(releaseDir(env, older))
	if err != nil {
		return nil, err
	}
	// A resumed rollback is asked again while it has not stopped anything: tasks may have come in since.
	if !(open && j.Kind == "rollback" && slices.Contains(rollbackPhases, j.Done)) {
		if err := refuseStoredOpenTasks(ctx, env, older, p); err != nil {
			return nil, err
		}
		if p.Text["SHALLOW"] != "yes" {
			if err := u.refuseCutVolumes(older, p); err != nil {
				return nil, err
			}
		}
	}
	// A release before the open mode cannot read the record of an open project.
	if reg, found, err := LoadRegistration(env.StateDir); err != nil {
		return nil, err
	} else if found && reg.Open != "" && p.Text["OPEN"] != "yes" {
		closed, err := closedAside(env, reg.Name)
		if err != nil {
			return nil, err
		}
		next := "stay on this release: there is no closed project here to go back to"
		if closed != "" {
			next = "make the closed project the active one first (underswell project open " + closed + "), or stay on this release"
		}
		return nil, fmt.Errorf("release %s %s, and %s is the active one; nothing was changed and nothing is lost: %s",
			older, p.refusal("OPEN", "knows no open project"), reg.Name, next)
	}
	if err := u.recoverProfiles(&p); err != nil {
		return nil, err
	}
	if u.to, err = p.side(); err != nil {
		return nil, err
	}
	u.legacy = p.Profiles
	if open && j.Kind == "rollback" {
		u.j, u.id = &j, j.ID
		u.say("resume: %s", j.openLine())
		// Only while no phase is done: an older command keeps the word it does not know and goes on past the stop.
		if j.Facts["unchanged"] == "yes" && j.Done == "" {
			return u, u.asAsked(c.Flag)
		}
		return u, nil
	}
	// An upgrade cut before the end of its backup recorded no refs and changed no repository: decided here, once,
	// and kept in this rollback's journal. An unknown or missing phase is not such a cut.
	phase := slices.Index(upgradePhases, j.Done)
	early := open && facts["heads-sha256"] == "" && phase >= 0 && phase < slices.Index(upgradePhases, "backed-up")
	_, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return nil, err
	}
	if facts["heads-sha256"] == "" && !early && facts["bundle"] != "" {
		return nil, fmt.Errorf("the journal of the upgrade %s names a bundle of the repository but not the hash of its refs "+
			"(heads-sha256): they cannot be compared; next: fix forward", upgrade)
	}
	if facts["heads-sha256"] == "" && !early && (!open || registered) {
		return nil, fmt.Errorf("the upgrade %s recorded no project: a rollback of an upgrade made without a registered project "+
			"is not supported; next: fix forward", upgrade)
	}
	if err := u.checkBackup(upgrade, facts); err != nil {
		return nil, err
	}
	if early {
		u.say("rollback: the repository is not compared: the upgrade %s stopped before it recorded the refs", upgrade)
	} else if err := u.landed(upgrade, facts, c.Flag); err != nil {
		return nil, err
	}
	u.id = fmt.Sprintf("%s-to-%s-%s", newer, older, env.Now().UTC().Format("20060102T150405Z"))
	u.j = &Journal{Kind: "rollback", ID: u.id, From: newer, To: older, Facts: maps.Clone(facts)}
	if u.j.Facts == nil {
		u.j.Facts = map[string]string{}
	}
	u.j.Facts["upgrade"], u.j.Facts["mode"] = upgrade, mode(c.Flag)
	u.j.Facts["unchanged"] = "yes"  // until the first real change
	delete(u.j.Facts, "no-compare") // only this decision, never a word that the upgrade's journal holds
	if early {
		u.j.Facts["no-compare"] = "yes"
	}
	if !open {
		return u, OpenJournal(env.StateDir, u.j)
	}
	if err := u.j.Check(); err != nil {
		return nil, err
	}
	if err := writeWhole(filepath.Join(env.StateDir, "upgrades", upgrade), "taken-over.json", j); err != nil {
		return nil, err
	}
	u.say("rollback: takes over %s", j.openLine())
	return u, writeWhole(env.StateDir, journalName, u.j)
}

func mode(flag string) string {
	if flag == "" {
		return "drained"
	}
	return flag[2:]
}

// asAsked compares again and takes the new mode: work may have landed since.
func (u *upgradeRun) asAsked(flag string) error {
	if u.known("no-compare") != "yes" {
		if err := u.landed(u.known("upgrade"), u.j.Facts, flag); err != nil {
			return fmt.Errorf("%w; the open rollback stays as it was", err)
		}
	}
	return u.fact("mode", mode(flag))
}

// refuseCutVolumes refuses a rollback to a release that does not know Git's shallow file while the volume of a
// project has one: that release would refuse the volume.
func (u *upgradeRun) refuseCutVolumes(older string, p placed) error {
	var projects []Registration
	if reg, found, err := LoadRegistration(u.env.StateDir); err != nil {
		return err
	} else if found {
		projects = append(projects, reg)
	}
	// The open mode's projects that are not the active one keep their volumes too.
	records, err := os.ReadDir(openRecordDir(u.env))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, record := range records {
		name, isRecord := strings.CutSuffix(record.Name(), ".json")
		if !isRecord {
			continue
		}
		rec, _, err := loadOpenRecord(u.env, name)
		if err != nil {
			return err
		}
		if rec.Project != nil && !slices.ContainsFunc(projects, func(r Registration) bool { return r.Name == rec.Project.Name }) {
			projects = append(projects, *rec.Project)
		}
	}
	for _, project := range projects {
		// Asked first: a run would make a missing volume.
		res, err := u.env.Runner.Run(u.ctx, recipe{project: project}.inspect())
		if err != nil {
			return err
		}
		if present, err := inspectPresence("volume", project.Volume(), res); err != nil {
			return err
		} else if !present {
			continue
		}
		list, err := readShallow(u.ctx, u.env.Runner, recipe{project: project, image: u.env.Images.App})
		if err != nil {
			return err
		}
		if len(list) != 0 {
			why := fmt.Sprintf("does not know the cut history of project %s and would refuse its volume %s", project.Name, project.Volume())
			return fmt.Errorf("release %s %s; nothing was changed: stay on this release and fix forward",
				older, p.refusal("SHALLOW for project "+project.Name, why))
		}
	}
	return nil
}
