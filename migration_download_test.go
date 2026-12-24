package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadMigrationArchiveErrorStatus(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "<Error><Code>AccessDenied</Code></Error>", http.StatusForbidden)
	}))
	defer ts.Close()

	archive := filepath.Join(t.TempDir(), "user-migration-1.tar.gz")
	err := downloadMigrationArchive(ts.URL, archive)
	if err == nil || !strings.HasPrefix(err.Error(), "error downloading archive") {
		t.Errorf("Expected a download error, got: %v", err)
	}
	if _, err := os.Stat(archive); !os.IsNotExist(err) {
		t.Errorf("Expected no archive file, got: %v", err)
	}
}

// The handler ends the process on an error, so it runs in a child process.
func TestCreateUserMigrationOrgFailed(t *testing.T) {
	if dir := os.Getenv("GITBACKUP_TEST_ORG_MIGRATION_DIR"); dir != "" {
		setupRepositoryTests()
		defer teardownRepositoryTests()
		for path, body := range map[string]string{
			"/user/repos":               `[{"full_name": "test/r1", "name": "r1", "private": false, "fork": false}]`,
			"/user/migrations":          `{"id": 1, "state": "pending"}`,
			"/user/migrations/1":        `{"id": 1, "state": "exported"}`,
			"/user/memberships/orgs":    `[{"role": "admin", "organization": {"login": "org1"}}]`,
			"/orgs/org1/repos":          `[{"full_name": "org1/r2", "name": "r2", "ssh_url": "git@example.com:org1/r2", "private": false}]`,
			"/orgs/org1/migrations":     `{"id": 2, "state": "pending"}`,
			"/orgs/org1/migrations/2":   `{"id": 2, "state": "failed"}`,
			"/user/migrations/archives": "archive",
		} {
			mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, body)
			})
		}
		mux.HandleFunc("/user/migrations/1/archive", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, server.URL+"/user/migrations/archives", http.StatusFound)
		})
		handleGithubCreateUserMigration(GitHubClient, &appConfig{
			service:                        "github",
			githubRepoType:                 "all",
			backupDir:                      dir,
			githubWaitForMigrationComplete: true,
		})
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestCreateUserMigrationOrgFailed$")
	cmd.Env = append(os.Environ(), "GITBACKUP_TEST_ORG_MIGRATION_DIR="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Errorf("Expected an error exit, got none. Output:\n%s", out)
	}
	if !strings.Contains(string(out), "(org1): org migration failed") {
		t.Errorf("Expected the failed organization in the output, got:\n%s", out)
	}
}
