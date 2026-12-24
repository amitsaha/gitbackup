package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
)

func runGit(t *testing.T, args ...string) {
	t.Helper()
	args = append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestHandleGitRepositoryCloneFailedRepository(t *testing.T) {
	setupRepositoryTests()
	defer teardownRepositoryTests()

	originalFS, originalHTTPSClone, originalIgnorePrivate := appFS, useHTTPSClone, ignorePrivate
	appFS = afero.NewOsFs()
	defer func() {
		appFS, useHTTPSClone, ignorePrivate = originalFS, originalHTTPSClone, originalIgnorePrivate
	}()

	remotes := t.TempDir()
	good := filepath.Join(remotes, "good")
	runGit(t, "init", "-q", good)
	runGit(t, "-C", good, "commit", "-q", "--allow-empty", "-m", "first")
	runGit(t, "init", "-q", "--bare", filepath.Join(remotes, "empty"))

	repos := []string{"good", "empty"}
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"login": "test"}`)
	})
	mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "[")
		for i, name := range repos {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			fmt.Fprintf(w, `{"full_name": "test/%s", "name": "%s", "ssh_url": "%s", "private": false, "fork": false}`,
				name, name, filepath.ToSlash(filepath.Join(remotes, name)))
		}
		fmt.Fprint(w, "]")
	})

	for _, bare := range []bool{false, true} {
		t.Run(fmt.Sprintf("bare=%v", bare), func(t *testing.T) {
			c := &appConfig{service: "github", githubRepoType: "all", backupDir: t.TempDir(), bare: bare}

			// The second run updates the clones. A repository without commits is not a failure.
			repos = []string{"good", "empty"}
			for _, run := range []string{"clone", "update"} {
				if err := handleGitRepositoryClone(GitHubClient, c); err != nil {
					t.Fatalf("%s: expected no error, got %v", run, err)
				}
			}

			// A new repository cannot be cloned
			repos = []string{"good", "empty", "missing"}
			err := handleGitRepositoryClone(GitHubClient, c)
			if err == nil || err.Error() != "1 of 3 repositories could not be backed up" {
				t.Errorf("clone: expected an error for one repository, got %v", err)
			}

			// An existing clone cannot be updated
			moved := good + ".moved"
			if err := os.Rename(good, moved); err != nil {
				t.Fatal(err)
			}
			defer os.Rename(moved, good)
			repos = []string{"good", "empty"}
			err = handleGitRepositoryClone(GitHubClient, c)
			if err == nil || err.Error() != "1 of 2 repositories could not be backed up" {
				t.Errorf("update: expected an error for one repository, got %v", err)
			}
		})
	}
}
