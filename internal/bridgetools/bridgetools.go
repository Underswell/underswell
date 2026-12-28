// Package bridgetools is the closed inventory of the MCP bridge ("Socket and MCP bridge"): the four
// worktree tools of the agent and the size caps. Both sides of the bridge import it: the tool
// server in the sandbox serves exactly this inventory, the shim in the identity container refuses
// any name outside it, and the engine expects the first stream event of every run to list exactly
// these tools.
package bridgetools

import "slices"

const (
	// ServerName is the name of the one MCP server the CLI is given.
	ServerName = "bridge"
	// ToolPrefix is what the CLI puts before an MCP tool's name.
	ToolPrefix = "mcp__" + ServerName + "__"

	// MaxRequest and MaxResult are the old bridge's caps: 64 KiB for a request line, 256 KiB for a
	// result line.
	MaxRequest = 64 * 1024
	MaxResult  = 256 * 1024
)

// Tool is one entry of the inventory.
type Tool struct {
	Name        string
	Description string
	InputSchema map[string]any
}

func object(required []string, props map[string]string) map[string]any {
	if required == nil {
		required = []string{} // JSON Schema wants an array, never null
	}
	p := map[string]any{}
	for name, desc := range props {
		p[name] = map[string]any{"type": "string", "description": desc}
	}
	return map[string]any{"type": "object", "properties": p, "required": required, "additionalProperties": false}
}

// withWholeNumbers adds optional whole-number properties to a schema made by object.
func withWholeNumbers(schema map[string]any, props map[string]string) map[string]any {
	p := schema["properties"].(map[string]any)
	for name, desc := range props {
		p[name] = map[string]any{"type": "integer", "minimum": 0, "description": desc}
	}
	return schema
}

// Inventory returns the tools, in a fixed order. No tool runs a command: commands are the product's
// tools, which the engine runs itself.
func Inventory() []Tool {
	return []Tool{
		{"list_dir", "List the entries of a directory of the repository. Path is relative to the repository root; empty means the root.",
			object(nil, map[string]string{"path": "directory, relative to the repository root"})},
		{"read_file", "Read a text file of the repository. A file above 48 KiB is read by lines: give offset (the first line is 1) and limit.",
			withWholeNumbers(object([]string{"path"}, map[string]string{"path": "file, relative to the repository root"}),
				map[string]string{"offset": "the first line to read, from 1", "limit": "how many lines; 0 or absent reads to the end"})},
		{"write_file", "Write a text file of the repository, creating missing directories. Replaces the whole file.",
			object([]string{"path", "content"}, map[string]string{"path": "file, relative to the repository root", "content": "the complete new content of the file"})},
		{"replace_text", "Replace text in a file of the repository, in place: old must occur exactly once and becomes new. Any file up to 4 MiB.",
			object([]string{"path", "old", "new"}, map[string]string{"path": "file, relative to the repository root", "old": "the exact text, found once in the file", "new": "the text that takes its place"})},
		{"commit", "Commit every change of the repository with a message, on top of the base commit.",
			object([]string{"message"}, map[string]string{"message": "the commit message"})},
	}
}

// OpenInventory is the list of an open attempt (product.Product.Open): the file tools on the project's
// own folder, any file, run, and the commit of a task's changes. A closed attempt never sees it.
func OpenInventory() []Tool {
	path := map[string]string{"path": "relative to the project folder /project, or absolute"}
	flag := func(text string) map[string]any { return map[string]any{"type": "boolean", "description": text} }
	run := withWholeNumbers(object(nil, map[string]string{"command": "a command for sh -c, run in /project"}),
		map[string]string{"number": "the number of a run that answered still running: wait on it or read on"})
	run["properties"].(map[string]any)["stop"] = flag("with number: end that run and what it started")
	run["properties"].(map[string]any)["as_root"] = flag("run the command as root; without it, as the ordinary user dev, who owns /project and may use sudo")
	return []Tool{
		{"list_dir", "List the entries of a directory.", object(nil, path)},
		{"read_file", "Read a file. A long file comes in parts: the answer says the offset to go on with. A binary file is only said to be one.",
			withWholeNumbers(object([]string{"path"}, path),
				map[string]string{"offset": "the first line to read, from 1", "limit": "how many lines; 0 or absent reads as many as fit"})},
		{"write_file", "Write a file, creating missing directories. Replaces the whole file.",
			object([]string{"path", "content"}, map[string]string{"path": path["path"], "content": "the complete new content of the file"})},
		{"replace_text", "Replace text in a file, in place: old must occur exactly once and becomes new.",
			object([]string{"path", "old", "new"}, map[string]string{"path": path["path"], "old": "the exact text, found once in the file", "new": "the text that takes its place"})},
		{"run", "Run a shell command in the project's container, with network. Answers with the exit code, the seconds and the output, which is also kept in a file you can read (its newest part, when it is very long). " +
			"A command that is not over after 45 seconds answers \"still running\" with a number: call run with that number to wait, or with number and stop to end it. " +
			"Start a server with & and ask it with a later command.", run},
		{"commit", "For a task only: commit every change you made to the project's files. The answer lists the files; delete your own generated files first.",
			object([]string{"message"}, map[string]string{"message": "the commit message"})},
	}
}

// InventoryFor is the inventory of a closed or an open attempt.
func InventoryFor(open bool) []Tool {
	if open {
		return OpenInventory()
	}
	return Inventory()
}

// Names are the tool names of the inventory.
func Names() []string { return NamesFor(false) }

// NamesFor are the tool names of a closed or an open attempt.
func NamesFor(open bool) []string {
	var names []string
	for _, t := range InventoryFor(open) {
		names = append(names, t.Name)
	}
	return names
}

// Has reports whether name is exactly a tool of the inventory.
func Has(name string) bool { return slices.Contains(Names(), name) }

// HasFor is Has on the list of a closed or an open attempt.
func HasFor(open bool, name string) bool { return slices.Contains(NamesFor(open), name) }

// ExpectedInitTools are the tool names the CLI must list in its init event: the
// inventory under the bridge prefix, sorted.
func ExpectedInitTools() []string { return ExpectedInitToolsFor(false) }

// ExpectedInitToolsFor is ExpectedInitTools of a closed or an open attempt.
func ExpectedInitToolsFor(open bool) []string {
	var names []string
	for _, n := range NamesFor(open) {
		names = append(names, ToolPrefix+n)
	}
	slices.Sort(names)
	return names
}
