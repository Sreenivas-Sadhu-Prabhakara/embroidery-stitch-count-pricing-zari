package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/embroidery-stitch-count-pricing-zari/internal/zari"
)

func TestOpeningAMissingFileLeavesNothingBehind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("the data file was created before anything was saved")
	}
	store.Read(func(r *zari.Register) {
		if len(r.Entries) != 0 || len(r.Karigars) != 0 || len(r.Defaults) != 0 {
			t.Error("a fresh register is not empty")
		}
	})
}

func TestRegisterSurvivesARoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	now := time.Date(2026, 5, 20, 10, 0, 0, 0, time.UTC)

	if err := store.Write(func(r *zari.Register) error {
		r.Unit = zari.Unit{Name: "Noor Zari Works", Place: "Bareilly"}
		if err := r.PutKarigar(zari.Karigar{Code: "KR-1", Name: "Rafiq Ansari"}); err != nil {
			return err
		}
		if _, err := r.Append(zari.Entry{Kind: zari.KindJob, KarigarCode: "KR-1", OnDate: "2026-05-01",
			JobID: "JOB-7", Basis: zari.BasisStitch1000, RatePaise: 12_000}, now); err != nil {
			return err
		}
		if _, err := r.Append(zari.Entry{Kind: zari.KindIssue, KarigarCode: "KR-1", OnDate: "2026-05-01",
			JobID: "JOB-7", Material: "gold zari", IssuedMg: 12_000,
			AllowanceKind: zari.AllowancePercent, AllowanceBp: 200,
			AllowanceBasis: "panel norm, set 2026-04-01"}, now); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("write: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	// The file holds karigars' names and what they are owed.
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the data file is mode %o, want 600", mode)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	reopened.Read(func(r *zari.Register) {
		if r.Unit.Name != "Noor Zari Works" {
			t.Errorf("the unit name came back as %q", r.Unit.Name)
		}
		if len(r.Entries) != 2 {
			t.Fatalf("%d lines came back, want 2", len(r.Entries))
		}
		issue, ok := r.Issue(2)
		if !ok {
			t.Fatal("the issue line did not come back")
		}
		if issue.IssuedMg != 12_000 || issue.AllowanceBp != 200 {
			t.Errorf("the issue came back as %+v", issue)
		}
		if issue.AllowanceBasis == "" {
			t.Error("the basis of the allowance was lost")
		}
	})
}

// TestAFractionalWeightInTheFileIsRefused — weights are whole milligrams and
// amounts whole paise. A hand-edited decimal is refused at the door rather
// than rounded into somebody's wages.
func TestAFractionalWeightInTheFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"weight": `{"entries":[{"seq":1,"kind":"issue","issuedMg":12000.5}]}`,
		"amount": `{"entries":[{"seq":1,"kind":"work","amountPaise":100.25}]}`,
		"broken": `{"entries":[`,
	}
	for name, content := range cases {
		path := filepath.Join(dir, name+".json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("writing the fixture: %v", err)
		}
		_, err := OpenStore(path)
		if err == nil {
			t.Errorf("a file with a %s like that was accepted", name)
			continue
		}
		if !strings.Contains(err.Error(), path) {
			t.Errorf("the error does not name the file: %v", err)
		}
	}
}

func TestARefusedWriteSavesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	want := errors.New("no")
	if err := store.Write(func(r *zari.Register) error {
		r.Unit = zari.Unit{Name: "half a change"}
		return want
	}); !errors.Is(err, want) {
		t.Fatalf("write returned %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("a refused write created the data file")
	}
}

func TestAnEmptyFileIsAnEmptyRegister(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("writing the fixture: %v", err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	store.Read(func(r *zari.Register) {
		if len(r.Entries) != 0 {
			t.Error("an empty file produced entries")
		}
	})
}
