package main

import (
	"fmt"
	"io"
	"os"

	"underswell/internal/product"
	"underswell/internal/startcheck"
	"underswell/products/planner"
	"underswell/products/sounder"
	"underswell/products/tdd"
)

// init answers startcheck.KeysFlag, the binary's only argument, before main parses the options: it
// prints the model assignment keys of the set main runs and exits. They are the keys the start check
// wants an entry for; the host command's upgrade reads them from the new application image before
// anything stops.
func init() {
	if len(os.Args) != 2 || os.Args[1] != startcheck.KeysFlag {
		return
	}
	if err := printKeys(os.Stdout, append(append(tdd.Products(), planner.Product()), sounder.Product())); err != nil {
		fmt.Fprintln(os.Stderr, "underswell:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// printKeys prints the keys of set, one product/role a line, in the set's order.
func printKeys(w io.Writer, set product.Set) error {
	keys := set.AssignmentKeys()
	if err := product.CheckKeys(keys); err != nil {
		return err
	}
	for _, k := range keys {
		if _, err := fmt.Fprintln(w, k.Product+"/"+k.Role); err != nil {
			return err
		}
	}
	return nil
}
