package main

// On Darwin the service needs no child subreaper: termination and confirmation
// use the existing complete UID supervision of the job account.
func init() {
	prepareServiceBoundary = prepareDarwinServiceBoundary
}

func prepareDarwinServiceBoundary() error {
	return nil
}
