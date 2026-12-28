package record

// quarantineMove moves one path into the quarantine directory through
// publishAtomic, which returns only after the move is flushed to the volume.
func quarantineMove(src, dst string) error {
	return publishAtomic(src, dst)
}

// quarantineFinish has nothing left to flush: every move already confirmed
// persistence before returning.
func quarantineFinish(dir, root string) error {
	return nil
}
