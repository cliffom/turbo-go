package runner

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

// Export builds a normal executable in a fresh directory on the destination
// filesystem. The caller publishes it after rechecking the approved name.
func Export(ctx context.Context, dir string, env []string, folder *os.Root, publish func(string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tmp := ".tgo-" + rand.Text()
	if err := folder.Mkdir(tmp, 0700); err != nil {
		return err
	}
	defer func() { _ = folder.RemoveAll(tmp) }()
	staged := filepath.Join(tmp, "program")
	if err := Build(ctx, dir, filepath.Join(folder.Name(), staged), false, env...); err != nil {
		return err
	}
	info, err := folder.Lstat(staged)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&0100 == 0 {
		return errors.New("build did not produce an executable")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return publish(staged)
}
