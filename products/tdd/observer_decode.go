package tdd

// observerDecodeFormat reads the runner's report with the profile decoder of a.Format, right after the runner step.
// Vitest maps report paths under r.Root, the directory the steps ran in (ReadVitestReportAt, with the runner's exit
// code); pytest reads its JUnit XML and the collected files under r.Root; TRX gets the .csproj files of the pre-run
// listing and reads every report of --reports-glob (observerTRXReports); Surefire reads every report the --reports-glob
// pattern matches under r.Root and fails the file of a class whose test file was not in the pre-run listing and that no
// one other test file of its module declares; libtest runs the test binaries the build step listed (observerLibtest).
func observerDecodeFormat(a ObserverArgs, sys ObserverSystem, r observerReport) ([]VitestFile, int, error) {
	switch a.Format {
	case "libtest":
		files, err := observerLibtest(a, sys, r)
		return files, 1, err
	case "surefire-java", "surefire-kotlin":
		files, err := observerSurefire(a, sys, r)
		return files, 1, err
	}
	var projects []string
	for _, f := range r.Tree {
		if observerCsproj(f) {
			projects = append(projects, f)
		}
	}
	if a.Format == "trx" && a.ReportsGlob != "" {
		files, err := observerTRXReports(a, sys, r)
		return files, 1, err
	}
	raw, err := sys.ReadFile(a.Report)
	if err != nil {
		return nil, 0, err
	}
	switch a.Format {
	case "vitest":
		files, err := ReadVitestReportAt(raw, r.Exit, r.Root+"/")
		if err == nil {
			err = observerSnapshotsOf(a, sys, raw)
		}
		return observerFileSuite(sys, files), 2, err
	case "pytest":
		files, err := PytestFiles(raw, r.Root)
		return files, 1, err
	}
	files, err := TRXFiles(raw, projects)
	return files, 1, err
}
