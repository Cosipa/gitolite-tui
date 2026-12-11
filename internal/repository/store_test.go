package repository

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestSyncWithMissingRemoteDefaultBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(t *testing.T, args ...string) {
		t.Helper()
		if out, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	dir := t.TempDir()
	remote := filepath.Join(dir, "remote.git")
	work := filepath.Join(dir, "work")
	git(t, "init", "--bare", "--initial-branch=missing", remote)
	git(t, "init", "--initial-branch=main", work)
	commitAndPush := func(t *testing.T, subject string) {
		t.Helper()
		git(t, "-C", work, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
			"commit", "--allow-empty", "-m", subject)
		git(t, "-C", work, "push", remote, "main")
	}
	commitAndPush(t, "first commit")

	// Use a file URL so git honors --depth instead of optimizing a local clone.
	path := filepath.ToSlash(remote)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	cloneURL := (&url.URL{Scheme: "file", Path: path}).String()
	for _, name := range []string{"fresh", "existing empty cache"} {
		t.Run(name, func(t *testing.T) {
			store := Store{Root: t.TempDir(), Depth: 1}
			const repo = "team/project"
			if name == "existing empty cache" {
				git(t, "clone", "--bare", "--depth", "1", cloneURL, store.Path(repo))
				commits, err := store.Log(t.Context(), repo)
				if err != nil || len(commits) != 0 {
					t.Fatalf("legacy clone: want no commits, got %v, %v", commits, err)
				}
			}
			if err := store.Sync(t.Context(), repo, cloneURL); err != nil {
				t.Fatal(err)
			}
			commits, err := store.Log(t.Context(), repo)
			if err != nil {
				t.Fatal(err)
			}
			if len(commits) != 1 || commits[0].Subject != "first commit" {
				t.Fatalf("want the commit on main, got %+v", commits)
			}
		})
	}

	t.Run("existing populated cache picks up new push", func(t *testing.T) {
		store := Store{Root: t.TempDir(), Depth: 1}
		const repo = "team/project"
		if err := store.Sync(t.Context(), repo, cloneURL); err != nil {
			t.Fatal(err)
		}
		commitAndPush(t, "second commit")
		if err := store.Sync(t.Context(), repo, cloneURL); err != nil {
			t.Fatal(err)
		}
		commits, err := store.Log(t.Context(), repo)
		if err != nil || len(commits) != 1 || commits[0].Subject != "second commit" {
			t.Fatalf("after sync: want only the new tip, got %+v, %v", commits, err)
		}
	})
}

func TestBrowserCommandUsesCachedRepository(t *testing.T) {
	for _, browser := range []string{"tig", "serie"} {
		t.Run(browser, func(t *testing.T) {
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			name := browser
			if runtime.GOOS == "windows" {
				name += ".exe"
				t.Setenv("PATHEXT", ".EXE")
			}
			// Only command construction is tested; the placeholder is never run.
			if err := os.WriteFile(filepath.Join(bin, name), nil, 0o700); err != nil {
				t.Fatal(err)
			}

			store := Store{Root: filepath.Join(t.TempDir(), "repo cache")}
			const repo = "team/project"
			cache := store.Path(repo)
			if err := os.MkdirAll(cache, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(cache, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			command := store.TigCommand
			var wantArgs []string
			if browser == "serie" {
				command = store.SerieCommand
			} else {
				wantArgs = []string{"--all"}
			}
			cmd, err := command(repo)
			if err != nil {
				t.Fatal(err)
			}
			if cmd.Dir != cache {
				t.Errorf("working directory = %q, want %q", cmd.Dir, cache)
			}
			if got := cmd.Args[1:]; !slices.Equal(got, wantArgs) {
				t.Errorf("%s arguments = %q, want %q", browser, got, wantArgs)
			}
		})
	}
}
