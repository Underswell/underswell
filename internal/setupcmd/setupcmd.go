// Package setupcmd is uw-setup: the owner's setup command with three subcommands, run by the
// operator as the underswell account.
//
//	uw-setup secrets   --profile canary|production
//	uw-setup provision --profile canary|production
//	uw-setup migrate   --profile canary|production
//
// secrets creates the five role password files and the TOTP key from crypto/rand, each with
// O_EXCL and O_NOFOLLOW at 0600, in the profile's secrets directory. provision reads the
// superuser's pg_password and the five role files and runs storage.ProvisionFresh, which refuses
// anything that exists and sends only SCRAM verifiers. migrate signs in as uw_owner and runs
// storage.MigrateFresh. No secret is read from or written to argv, the environment, stdout,
// stderr or a log; the only target is 127.0.0.1:5434, database underswell.
//
// A third profile, container, is the simple installation's (container.go).
package setupcmd

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"

	"underswell/internal/storage"
)

// IO is the command's two output streams.
type IO struct{ Stdout, Stderr io.Writer }

// Target is the cluster the command connects to: pinned by Installed, never by a flag.
type Target struct {
	Host     string
	Port     int
	Database string
}

// Store is what uw-setup needs of storage: the strict provision and the fresh migration only.
type Store interface {
	ProvisionFresh(ctx context.Context, admin storage.Conn, pw storage.Passwords) error
	MigrateFresh(ctx context.Context, owner storage.Conn) (int64, error)
}

// Env is everything the command takes from its process; Installed is the real one.
type Env struct {
	User   string    // the account running the command
	UID    int       // its numeric id: the owner every directory and file must have
	Home   string    // the account's home; the profile directories are under .config/underswell
	Target Target    // the cluster
	Rand   io.Reader // the source of every secret byte
	Store  Store

	beforeCreate func(path string) // the package's own checks only: runs just before a secret file is created
}

// The pinned values of the installed binary (REC block 6's paths).
const (
	account      = "underswell"
	home         = "/srv/underswell"
	superuser    = "underswell" // POSTGRES_USER of docs/deployment/compose.production.yaml
	installHost  = "127.0.0.1"
	installPort  = 5434
	installDB    = "underswell"
	secretLength = 32
)

// Installed is the environment of the installed binary. The account comes from the user database
// by the process's uid, never from the environment.
func Installed() Env {
	name := ""
	if u, err := user.LookupId(fmt.Sprint(os.Getuid())); err == nil {
		name = u.Username
	}
	return Env{
		User:   name,
		UID:    os.Getuid(),
		Home:   home,
		Target: Target{Host: installHost, Port: installPort, Database: installDB},
		Rand:   rand.Reader,
		Store:  storageStore{},
	}
}

// profiles maps each profile to its secrets directory under <home>/.config/underswell (P3's
// render: secrets/ for the canary, secrets-production/ for production).
var profiles = map[string]string{"canary": "secrets", "production": "secrets-production", containerProfile: "secrets-production"}

// The six files of uw-setup secrets, in creation order; the last is the raw TOTP key.
var roleFiles = []string{"pg_owner_password", "pg_engine_password", "pg_ledger_password", "pg_reader_password", "pg_auth_password"}

const totpFile = "totp_key"

// superuserFile is written by REC block 6 (or P1); uw-setup only reads it.
const superuserFile = "pg_password"

const usage = "usage: uw-setup secrets|provision|migrate --profile canary|production\n" +
	"  run as underswell; the target is 127.0.0.1:5434, database underswell; no secret is ever an argument\n"

// Run is the whole command; it returns the exit code: 0 done, 1 refused or failed, 2 a usage error.
func Run(ctx context.Context, args []string, std IO, env Env) int {
	sub, profile, ok := parse(args)
	if !ok {
		// A usage error never echoes the arguments: one of them may be a secret.
		fmt.Fprint(std.Stderr, usage)
		return 2
	}
	refuse := func(format string, a ...any) int {
		fmt.Fprintf(std.Stderr, "uw-setup: refused: "+format+"\n", a...)
		return 1
	}
	if profile != containerProfile && env.User != account {
		return refuse("it runs only as %s, not as %s", account, env.User)
	}
	dir, err := profileDir(env, profile)
	if err != nil {
		return refuse("%v", err)
	}
	switch sub {
	case "secrets":
		return secrets(std, env, dir)
	case "provision":
		return provision(ctx, std, env, dir)
	default:
		return migrate(ctx, std, env, dir)
	}
}

func parse(args []string) (sub, profile string, ok bool) {
	if len(args) == 0 {
		return "", "", false
	}
	sub = args[0]
	if sub != "secrets" && sub != "provision" && sub != "migrate" {
		return "", "", false
	}
	fs := flag.NewFlagSet("uw-setup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&profile, "profile", "", "")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
		return "", "", false
	}
	if _, known := profiles[profile]; !known {
		return "", "", false
	}
	return sub, profile, true
}

// profileDir checks, as REC block 6 does, that <home>/.config, <home>/.config/underswell and the
// profile's directory each exist, are directories and not symlinks, are owned by the caller and
// have mode 0700. It creates nothing.
func profileDir(env Env, profile string) (string, error) {
	base := filepath.Join(env.Home, ".config")
	dir := filepath.Join(base, "underswell", profiles[profile])
	for _, p := range []string{base, filepath.Join(base, "underswell"), dir} {
		info, err := os.Lstat(p)
		switch {
		case err != nil:
			return "", fmt.Errorf("%s cannot be checked: %w", p, errors.Unwrap(err))
		case info.Mode()&os.ModeSymlink != 0 || !info.IsDir():
			return "", fmt.Errorf("%s is not a directory (a symlink is refused)", p)
		case owner(info) != env.UID:
			return "", fmt.Errorf("%s is not owned by the caller", p)
		case info.Mode().Perm() != 0o700:
			return "", fmt.Errorf("%s has mode %04o, want 0700", p, info.Mode().Perm())
		}
	}
	return dir, nil
}

func owner(info os.FileInfo) int {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid)
	}
	return -1
}

// secrets creates the six files. Every path is checked first, so an existing file or symlink is
// refused before anything is created; O_EXCL refuses one that appears later. The files this run
// created before a refusal are reported and kept.
func secrets(std IO, env Env, dir string) int {
	names := append(append([]string{}, roleFiles...), totpFile)
	for _, name := range names {
		path := filepath.Join(dir, name)
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(std.Stderr, "uw-setup: refused: %s already exists; nothing was created\n", path)
			return 1
		}
	}
	var created []string
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := createSecret(env, path, name == totpFile); err != nil {
			fmt.Fprintf(std.Stderr, "uw-setup: refused: %s: %v\n", path, err)
			for _, c := range created {
				fmt.Fprintf(std.Stderr, "KEPT: %s (created by this run; never removed)\n", c)
			}
			return 1
		}
		created = append(created, path)
		fmt.Fprintf(std.Stdout, "CREATED: %s, mode 0600\n", path)
	}
	return 0
}

// createSecret writes secretLength random bytes to a new file at 0600: raw for the TOTP key (as
// auth.LoadKeyFile requires), else as hex with one newline (as REC block 6 writes pg_password).
// The bytes go only to the file; the buffers are cleared.
func createSecret(env Env, path string, raw bool) (err error) {
	random := make([]byte, secretLength)
	defer clear(random)
	if _, err := io.ReadFull(env.Rand, random); err != nil {
		return errors.New("the random source failed")
	}
	content := random
	if !raw {
		content = []byte(hex.EncodeToString(random) + "\n")
		defer clear(content)
	}
	if env.beforeCreate != nil {
		env.beforeCreate(path)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("it appeared after the check; O_EXCL refused it")
		}
		return fmt.Errorf("create: %w", errors.Unwrap(err))
	}
	defer func() {
		if cerr := f.Close(); err == nil && cerr != nil {
			err = errors.New("close failed")
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		return errors.New("chmod 0600 failed")
	}
	if _, err := f.Write(content); err != nil {
		return errors.New("write failed")
	}
	if err := f.Sync(); err != nil {
		return errors.New("sync failed")
	}
	return nil
}

// readSecret reads one profile file: a regular file, not a symlink, owned by the caller, mode
// 0600, opened with O_NOFOLLOW; one trailing line ending is removed and the rest must not be empty.
func readSecret(env Env, dir, name string) (string, error) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	switch {
	case err != nil:
		return "", fmt.Errorf("%s cannot be read: %w", path, errors.Unwrap(err))
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("%s is not a regular file (a symlink is refused)", path)
	case owner(info) != env.UID:
		return "", fmt.Errorf("%s is not owned by the caller", path)
	case info.Mode().Perm() != 0o600:
		return "", fmt.Errorf("%s has mode %04o, want 0600", path, info.Mode().Perm())
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return "", fmt.Errorf("%s cannot be opened", path)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return "", fmt.Errorf("%s cannot be read", path)
	}
	value := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	clear(b)
	if value == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return value, nil
}

func provision(ctx context.Context, std IO, env Env, dir string) int {
	values := map[string]string{}
	for _, name := range append([]string{superuserFile}, roleFiles...) {
		v, err := readSecret(env, dir, name)
		if err != nil {
			fmt.Fprintf(std.Stderr, "uw-setup: refused: %v; nothing was changed\n", err)
			return 1
		}
		values[name] = v
	}
	admin := conn(env, superuser, values[superuserFile])
	pw := storage.Passwords{
		Owner: values["pg_owner_password"], Engine: values["pg_engine_password"], Ledger: values["pg_ledger_password"],
		Reader: values["pg_reader_password"], Auth: values["pg_auth_password"],
	}
	if err := env.Store.ProvisionFresh(ctx, admin, pw); err != nil {
		fmt.Fprintf(std.Stderr, "uw-setup: refused: %s\n", scrub(err, values))
		return 1
	}
	fmt.Fprintln(std.Stdout, "PROVISIONED: 5 roles, schema uw; nothing existed before")
	return 0
}

func migrate(ctx context.Context, std IO, env Env, dir string) int {
	password, err := readSecret(env, dir, "pg_owner_password")
	if err != nil {
		fmt.Fprintf(std.Stderr, "uw-setup: refused: %v; nothing was changed\n", err)
		return 1
	}
	version, err := env.Store.MigrateFresh(ctx, conn(env, storage.RoleOwner, password))
	if err != nil {
		fmt.Fprintf(std.Stderr, "uw-setup: refused: %s\n", scrub(err, map[string]string{"pg_owner_password": password}))
		return 1
	}
	fmt.Fprintf(std.Stdout, "MIGRATED: 0 -> %d\n", version)
	return 0
}

func conn(env Env, user, password string) storage.Conn {
	return storage.Conn{Host: env.Target.Host, Port: env.Target.Port, Database: env.Target.Database, User: user, Password: password}
}

// scrub is the error's text, unless it holds one of the secrets read: then only a fixed sentence.
func scrub(err error, secrets map[string]string) string {
	text := err.Error()
	for _, s := range secrets {
		if strings.Contains(text, s) {
			return "the database refused the request (its message held a secret and is not printed)"
		}
	}
	return text
}

// storageStore is the Store of the installed binary: the storage package's strict functions.
type storageStore struct{}

func (storageStore) ProvisionFresh(ctx context.Context, admin storage.Conn, pw storage.Passwords) error {
	return storage.ProvisionFresh(ctx, admin, pw)
}

// MigrateFresh is uw-setup migrate: as owner, it refuses unless the version table
// uw.goose_db_version is absent (read from the catalog without creating it), applies every embedded
// migration with storage.Migrate, reads the version back and requires it to equal
// storage.EmbeddedVersion. It returns the version reached. It lives here, not in internal/storage,
// so the server binary's packages hold no call to Migrate.
func (storageStore) MigrateFresh(ctx context.Context, owner storage.Conn) (int64, error) {
	want, err := storage.EmbeddedVersion()
	if err != nil {
		return 0, err
	}
	exists, err := storage.HasVersionTable(ctx, owner)
	if err != nil {
		return 0, err
	}
	if exists {
		return 0, fmt.Errorf("%w: table %s.goose_db_version already exists; nothing was applied", storage.ErrNotFresh, storage.SchemaName)
	}
	if err := storage.Migrate(ctx, owner); err != nil {
		return 0, err
	}
	got, err := storage.MigrationVersion(ctx, owner)
	if err != nil {
		return 0, err
	}
	if got != want {
		return got, fmt.Errorf("the database is at version %d after the migration, want %d", got, want)
	}
	return got, nil
}
