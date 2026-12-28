package sandbox

import (
	"errors"

	"underswell/internal/sourcedriver"
)

// TreeReadSpec is one tree read's binding: the single-use target-read container run in tree mode. Paths
// nil lists the base commit's files; else it reads those files.
type TreeReadSpec struct {
	ReadID        string
	Instance      string
	Image         string
	ProjectVolume string
	Base          string
	Paths         []string
}

// ContainerName is the read container's name, uw-read-<uuid>, the one a target read's has.
func (s TreeReadSpec) ContainerName() string { return "uw-read-" + s.ReadID }

func (s TreeReadSpec) treeArgs() []string {
	if s.Paths == nil {
		return []string{"--tree=" + sourcedriver.TreeModeList, "--base=" + s.Base}
	}
	a := []string{"--tree=" + sourcedriver.TreeModeRead, "--base=" + s.Base}
	for _, p := range s.Paths {
		a = append(a, "--path="+p)
	}
	return a
}

// TreeReadArgs are the container's arguments: those of a target read in every flag, with the reader's own arguments the
// tree mode's two or more. The reader's validation of them runs here, so the engine never builds an argv the reader
// would refuse.
func TreeReadArgs(s TreeReadSpec, check MountChecker) ([]string, error) {
	base, err := TargetReadArgs(TargetReadSpec{ReadID: s.ReadID, Instance: s.Instance, Image: s.Image, ProjectVolume: s.ProjectVolume,
		TargetRef: "refs/heads/main", Base: s.Base}, check)
	if err != nil {
		return nil, err
	}
	if _, err := sourcedriver.ParseTreeArgs(s.treeArgs()); err != nil {
		return nil, errors.New("tree read: " + err.Error())
	}
	return append(base[:len(base)-2:len(base)-2], s.treeArgs()...), nil
}
