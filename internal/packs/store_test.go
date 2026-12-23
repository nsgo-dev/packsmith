package packs

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStore(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "data", "packs")}
	if packs, skipped, err := s.List(); err != nil || len(packs)+len(skipped) != 0 {
		t.Fatalf("a store never used: got %v, %v, %v", packs, skipped, err)
	}
	b, err := s.Save(sample())
	if err != nil {
		t.Fatal(err)
	}
	p := sample()
	p.Name = "alpha"
	a, err := s.Save(p)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == "" || a.ID == b.ID {
		t.Fatalf("ids %q and %q", a.ID, b.ID)
	}
	expect := func(want ...Pack) {
		t.Helper()
		got, skipped, err := s.List()
		if err != nil || len(skipped) != 0 {
			t.Fatalf("got %v, %v", skipped, err)
		}
		if len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
	expect(a, b)

	a.Notes = "Changed."
	if again, err := s.Save(a); err != nil || !reflect.DeepEqual(again, a) {
		t.Fatalf("got %+v, %v", again, err)
	}
	if err := s.Rename(a.ID, "Beta"); err != nil {
		t.Fatal(err)
	}
	a.Name = "Beta"
	expect(a, b)
	if err := s.Rename(a.ID, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
	expect(a, b)

	if err := s.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	expect(b)
	if err := s.Delete(a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
	if err := s.Rename(a.ID, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestStoreSkipsDamagedFiles(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	good, err := s.Save(sample())
	if err != nil {
		t.Fatal(err)
	}
	const damaged, newer = "my-0000000000000000", "my-0000000000000001"
	for name, data := range map[string]string{
		damaged + Ext: `{"schema":1,"na`,
		newer + Ext:   `{"schema":2}`,
		".write-123":  `half`, // Left by a crash before the rename.
		"readme.txt":  `hello`,
	} {
		if err := os.WriteFile(filepath.Join(s.Dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	packs, skipped, err := s.List()
	if err != nil || !reflect.DeepEqual(packs, []Pack{good}) {
		t.Fatalf("got %+v, %v", packs, err)
	}
	if len(skipped) != 2 || skipped[0].ID != damaged || !errors.Is(skipped[0].Err, ErrDamaged) || skipped[1].ID != newer || !errors.Is(skipped[1].Err, ErrNewerVersion) {
		t.Fatalf("got %+v", skipped)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, damaged+Ext)); err != nil {
		t.Fatalf("the damaged file was touched: %v", err)
	}
	if err := s.Delete(damaged); err != nil {
		t.Fatalf("a damaged pack cannot be deleted: %v", err)
	}
}

// An id comes back from the UI and becomes a file name, so one that the store did not make must never reach the disk.
func TestStoreRefusesForeignIDs(t *testing.T) {
	dir := t.TempDir()
	s := Store{Dir: filepath.Join(dir, "packs")}
	outside := filepath.Join(dir, "x"+Ext)
	if err := WriteFile(outside, sample()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "../x", "x", "light", "my-", "my-0123456789ABCDEF", "my-0123456789abcdef\n"} {
		if err := s.Delete(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete %q: got %v", id, err)
		}
		if err := s.Rename(id, "x"); !errors.Is(err, ErrNotFound) {
			t.Errorf("rename %q: got %v", id, err)
		}
		if id == "" {
			continue
		}
		p := sample()
		p.ID = id
		if _, err := s.Save(p); !errors.Is(err, ErrInvalid) {
			t.Errorf("save %q: got %v", id, err)
		}
	}
	if _, err := ReadFile(outside); err != nil {
		t.Fatalf("a file outside the store was changed: %v", err)
	}
}

func TestStoreReportsUnreadableFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (Store{Dir: file}).List(); err == nil {
		t.Fatal("listed a file as a folder")
	}
	if _, err := (Store{Dir: file}).Save(sample()); err == nil {
		t.Fatal("saved into a file")
	}
}
