package main

// Windows contains step processes with owned Job Objects, not Linux subreaping,
// so the service needs no extra containment setup at startup.
func init() {
	prepareServiceBoundary = prepareWindowsServiceBoundary
}

func prepareWindowsServiceBoundary() error {
	return nil
}
