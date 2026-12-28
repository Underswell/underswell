package record

import (
	"os"
	"path/filepath"
)

// WriteAtomic flushes a staged file before replacing dir/name.
func WriteAtomic(dir, name string, data []byte, perm os.FileMode) error {
	return writeAtomic(dir, name, data, perm, (*os.File).Sync, publishAtomic)
}

// writeAtomic stages data in a file beside the target, flushes it with sync and
// hands it to publish. The staged file is removed on any failure.
func writeAtomic(dir, name string, data []byte, perm os.FileMode, sync func(*os.File) error, publish func(string, string) error) error {
	f, err := os.CreateTemp(dir, "."+name+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	err = stageAtomic(f, data, perm, sync)
	if err == nil {
		err = publish(tmp, filepath.Join(dir, name))
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

func stageAtomic(f *os.File, data []byte, perm os.FileMode, sync func(*os.File) error) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Chmod(perm)
	}
	if err == nil {
		err = sync(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// SyncDir fsyncs a directory, so a rename or a removal in it is durable.
func SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
