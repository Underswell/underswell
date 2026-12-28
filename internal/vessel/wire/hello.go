package wire

import "time"

// Tool is one configured tool as the runner found it: its path and its version line.
type Tool struct{ Name, Path, VersionLine string }

// Hello is sent after start and every reconnect (POST /vessel/v1/hello).
type Hello struct {
	Protocol                                                         int
	RunnerVersion, BuildCommit, BinarySHA256, OS, Arch, Kernel, Name string
	Tools                                                            []Tool
	FreeDiskBytes                                                    int64
}

// Outstanding is the execution the runner holds unsettled on the server, with its claim id.
type Outstanding struct{ ExecutionID, ClaimID string }

// HelloReply names the runner and the server instance; Outstanding is nil when nothing is held.
type HelloReply struct {
	Protocol                   int
	RunnerID, ServerInstanceID string
	ServerTime, TokenExpiry    time.Time
	Outstanding                *Outstanding
}

// Claim asks for work (POST /vessel/v1/claim). The same ClaimID is repeated until an execution or a 204.
type Claim struct {
	Protocol                       int
	ClaimID                        string
	WaitSeconds, MaxTimeoutSeconds int
}
