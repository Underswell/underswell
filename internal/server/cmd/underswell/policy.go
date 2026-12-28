package main

import (
	"underswell/internal/server"
	"underswell/products"
)

// The owner's toolchain policy as this build embeds it goes to the server before anything runs. An installation's overlay
// only narrows it; this file is a composition root with main.go, so it may import the data package.
func init() { server.SetToolchainPolicy(products.ToolchainPolicy) }
