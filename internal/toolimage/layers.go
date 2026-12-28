package toolimage

import (
	"slices"
	"strings"
)

// layerMaking are the Dockerfile instructions that can add a filesystem layer when the builder runs them: COPY and ADD
// copy files, RUN runs a command, WORKDIR creates its directory. The composition has no RUN or ADD; they are listed so
// that a later one is counted, never missed. USER, ENV, ENTRYPOINT and the like only change metadata.
var layerMaking = []string{"COPY", "ADD", "RUN", "WORKDIR"}

// layerCount is how many layers at most the instructions of one Dockerfile add to its base image. Each element of
// instructions is one whole instruction as the generator wrote it (a heredoc COPY is one element), so the count follows
// the generator and not the text of the file.
func layerCount(instructions []string) int {
	n := 0
	for _, in := range instructions {
		if f := strings.Fields(in); len(f) > 0 && slices.Contains(layerMaking, strings.ToUpper(f[0])) {
			n++
		}
	}
	return n
}
