package storage

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Probes: probes/NNN_name.sql, beside a migration that reads a whole table, does its per-row work
// once, read only; "-- per-row: EXPR" names its CHECK.
//
//go:embed probes/*.sql
var probeFiles embed.FS

// ProbeLimitMillis is 2/3 of the pool's 30 s statement timeout: a probe that reaches it is refused.
const ProbeLimitMillis = 20000

// ProbeResult is one probe's answer.
type ProbeResult struct {
	Version                 int64
	File                    string
	Rows, Offending, Millis int64
}

type probe struct {
	Version int64
	File    string // the migration's file name
	PerRow  string
	SQL     string // without its comment lines
}

// embeddedProbes reads every probe file, in version order.
func embeddedProbes() ([]probe, error) {
	names, err := fs.Glob(probeFiles, "probes/*.sql")
	if err != nil {
		return nil, err
	}
	var probes []probe
	for _, name := range names {
		b, err := probeFiles.ReadFile(name)
		if err != nil {
			return nil, err
		}
		p := probe{File: path.Base(name)}
		number, _, _ := strings.Cut(p.File, "_")
		if p.Version, err = strconv.ParseInt(number, 10, 64); err != nil {
			return nil, fmt.Errorf("probe file %s has no version", p.File)
		}
		var body []string
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			if expr, ok := strings.CutPrefix(line, "-- per-row: "); ok {
				p.PerRow = expr
			} else if !strings.HasPrefix(line, "--") {
				body = append(body, line)
			}
		}
		if p.SQL = strings.Join(body, "\n"); p.PerRow == "" || p.SQL == "" {
			return nil, fmt.Errorf("probe file %s has no per-row line or no statement", p.File)
		}
		probes = append(probes, p)
	}
	sort.Slice(probes, func(i, j int) bool { return probes[i].Version < probes[j].Version })
	return probes, nil
}

// Probe runs, as owner in one READ ONLY transaction that is rolled back, the probe of every
// migration after from up to to, in order. It writes nothing.
func Probe(ctx context.Context, owner Conn, from, to int64) ([]ProbeResult, error) {
	probes, err := embeddedProbes()
	if err != nil {
		return nil, err
	}
	cfg, err := connConfig(owner, SchemaName)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", owner, err)
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var results []ProbeResult
	for _, p := range probes {
		if p.Version <= from || p.Version > to {
			continue
		}
		r := ProbeResult{Version: p.Version, File: p.File}
		if err := tx.QueryRow(ctx, p.SQL).Scan(&r.Rows, &r.Offending, &r.Millis); err != nil {
			return results, fmt.Errorf("probe %s: %w", p.File, err)
		}
		results = append(results, r)
	}
	return results, nil
}
