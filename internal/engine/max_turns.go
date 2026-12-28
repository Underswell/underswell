package engine

// MaxTurnsCap is the most turns an attempt may run: the identity launch refuses more (args.go, maxTurns). The server
// refuses a larger --max-turns at its start.
func MaxTurnsCap() int { return maxTurns }
