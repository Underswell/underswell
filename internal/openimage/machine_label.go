package openimage

// LabelMachine is the id of the record of the machine that a project was added to by name, on every image of the
// project. LabelOn stays its user@host[:port]: what reads an older project goes on as before.
const LabelMachine = "uw.open.machine"

// NoMachine is the change of a commit that takes the machine's id off: the project is then one of the long form.
const NoMachine = "LABEL " + LabelMachine + `=""`

// KeyVolume is the name of the project's key volume, see KeepKey.
func (d Docker) KeyVolume(project string) string { return d.onVolume(project) }
