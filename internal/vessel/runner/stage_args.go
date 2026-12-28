package runner

// jobHelper is the installed helper that runs as the job account.
const jobHelper = "/usr/local/libexec/uw-vessel-job"

// stageArgs is the argument list of sudo for the helper's fixed stage verb: it runs as the job account
// of the role and creates only incoming/ID, mode 0700. Nothing else of the job reaches the helper.
func stageArgs(job, incoming, id string) []string {
	return []string{"-n", "-u", job, "--", jobHelper, "stage", "-incoming", incoming, "-execution", id}
}
