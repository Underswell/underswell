package opendiscover

// instruction is what every turn of the agent is told: one short text that only shrinks.
const instruction = `Get the project at /project running; invent local data. What stands in the way you
solve; what only the user can decide or give, ask in /uw/ask.txt and end your turn. Never use a server in "outside";
keep secrets under /uw/secrets, never in the project. Underswell repeats /uw/project.json in a new container; only that counts:
{"what":"","user":"dev or root","env":{},"services":[{"cmd":"starts it","port":5432,"ready":"asks it for data"}],"setup":["machine, kept"],
 "install":["in /project; leave there what it brings"],"build":["if any; right also over an earlier build of other code: else first remove what that left, never what install brought"],"start":[{"cmd":"","port":8080,"ready":""}],"checks":["fails unless the app works"],
 "test_all":["runs all of them"],"test_one":"with {name}; builds what it runs, new {file} too","example":["file","a passing test's name, best with spaces, verbatim"],"report":"JUnit XML path that both write","output":["built folders"],
 "outside":["live servers of the settings"],"changed":["file: why"],"later":["left out: its command"],"data":["database folder, uploads"]}
The main application first; name the rest in "later". No service runs the project's own code; what does is a start. "data" outlives your changes: start brings an older one up to date and never resets it.
Per kind: "test_one":{"folder/ or .ext":"cmd"}.
`

// OnMachine is said besides, only for a project of --on. system is what uname said there, "" on Windows.
func OnMachine(name, system string) string {
	machine, folder := "Windows machine `ssh win`", "C:\\uw\\"+name
	switch system {
	case "Darwin":
		machine, folder = "macOS machine `ssh machine`", "~/uw/"+name
	case "Linux":
		machine, folder = "Linux machine `ssh machine`", "~/uw/"+name
	}
	return "The project runs on the " + machine + ", not in this container: use the folder " + folder +
		", change nothing else of the user's there, and make every command in project.json begin from a fresh copy that `install` brings with scp, and let start end what an earlier start left running.\n"
}

const readPrompt = `This turn has no network: only read the project.
Write /uw/project.json with what you see and, in "outside", every live server that the application itself uses by its settings (its database, mail, payments); never where code, tools or packages come from.
`
