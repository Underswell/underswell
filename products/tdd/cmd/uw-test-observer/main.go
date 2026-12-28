// Command uw-test-observer is the trusted driver of the language profiles: it runs a profile's steps, reads the
// runner's report and writes the run as a go test -json stream; see tdd.ObserverMain.
package main

import (
	"os"

	"underswell/products/tdd"
)

func main() {
	os.Exit(tdd.ObserverMain(os.Args[1:], tdd.ObserverHost{}, os.Stdout, os.Stderr))
}
