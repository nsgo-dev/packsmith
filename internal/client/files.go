package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

var (
	// ErrNewerSchema means a newer version of this app wrote the data here, which this one must not touch.
	ErrNewerSchema = errors.New("written by a newer version of this app")
	// errDamaged means a file can be read but makes no sense.
	errDamaged = errors.New("damaged file")
)

// schema is the version of the files this build writes.
const schema = 1

func (c *Client) stepped() {
	if c.step != nil {
		c.step()
	}
}

// move renames from to to, which must not exist.
func (c *Client) move(from, to string) error {
	if exists(to) {
		return fmt.Errorf("move %s: %w: %s", from, fs.ErrExist, to)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	c.stepped()
	return rename(from, to)
}

// rename waits a moment for programs that have a file open, as Windows then refuses to rename it.
func rename(from, to string) error {
	for try := 0; ; try++ {
		err := os.Rename(from, to)
		if err == nil || !busy(err) || try == 20 {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (c *Client) removeAll(path string) error {
	c.stepped()
	return os.RemoveAll(path)
}

// writeJSON replaces path in one step, so a crash leaves the old file or the new one.
func (c *Client) writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	c.stepped()
	f, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	c.stepped()
	return rename(f.Name(), path)
}

// readJSON reads a file of this app. A file that is not one gives errDamaged.
func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var head struct{ Schema int }
	if err := json.Unmarshal(data, &head); err != nil || head.Schema < 1 {
		return fmt.Errorf("%w: %s", errDamaged, path)
	}
	if head.Schema > schema {
		return fmt.Errorf("%w: %s", ErrNewerSchema, path)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: %s: %w", errDamaged, path, err)
	}
	return nil
}

// copyFile copies a file and its time, creating the directories above to, and returns its size.
func (c *Client) copyFile(from, to string) (int64, error) {
	in, err := os.Open(from)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return 0, err
	}
	c.stepped()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	return n, errors.Join(err, out.Close(), os.Chtimes(to, info.ModTime(), info.ModTime()))
}

// sameFile reports whether both files can be read and hold the same bytes.
func sameFile(a, b string) bool {
	x, err := os.Open(a)
	if err != nil {
		return false
	}
	defer x.Close()
	y, err := os.Open(b)
	if err != nil {
		return false
	}
	defer y.Close()
	xi, xerr := x.Stat()
	yi, yerr := y.Stat()
	if xerr != nil || yerr != nil || xi.Size() != yi.Size() {
		return false
	}
	p, q := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		n, xerr := io.ReadFull(x, p)
		m, yerr := io.ReadFull(y, q)
		if !bytes.Equal(p[:n], q[:m]) {
			return false
		}
		if xerr != nil || yerr != nil {
			return ended(xerr) && ended(yerr)
		}
	}
}

func ended(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// names maps what dir holds from lower case, the way the game compares names, to the real name. A missing dir holds nothing.
func names(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range entries {
		out[strings.ToLower(e.Name())] = e.Name()
	}
	return out, nil
}

// size is the bytes dir holds. What cannot be read counts as nothing.
func size(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// within reports whether the slash path rel is somewhere below dir.
func within(rel, dir string) bool { return strings.HasPrefix(rel, dir+"/") }

// local reports whether rel stays inside the directory it is joined to.
func local(rel string) bool {
	return filepath.IsLocal(filepath.FromSlash(rel)) && path.Clean(rel) == rel
}
