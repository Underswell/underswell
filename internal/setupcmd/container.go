package setupcmd

// containerProfile is the profile of the simple installation: uw-setup runs inside the application
// image, in a one-shot container of the person's own rootless daemon, and the secrets directory is
// a Docker volume mounted at the production profile's place. The account's name is not asked: the
// container has one user, and the daemon decides who that is on the machine. Everything else holds
// as for the other profiles: the three directories and every file must belong to the caller with
// modes 0700 and 0600, nothing existing is replaced, and the target is the pinned one. The canary
// and production profiles are not changed by it.
const containerProfile = "container"
