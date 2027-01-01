package engine

// The check of a model's name runs on a turn of Bosun, whose code is not in this repository. Built from here, the
// server holds no such check and its page says so.

// DeskAgent is named by the server's start; here it does nothing.
type DeskAgent struct {
	Engine          *Engine
	Instance, Image string
}
