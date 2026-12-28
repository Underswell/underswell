// Command uw-vitest-observer is the trusted driver of the approved command observer-angular: it
// runs Vitest and writes its result as a go test -json stream; see tdd.VitestObserverMain.
package main

import (
	"os"

	"underswell/products/tdd"
)

func main() {
	os.Exit(tdd.VitestObserverMain(os.Args[1:], tdd.VitestHost{}, os.Stdout, os.Stderr))
}
