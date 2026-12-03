package manager

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/log/v2"
	"github.com/SergeyDarn/git-repos-manager/env"
	"github.com/SergeyDarn/git-repos-manager/git"
)

type cloneRepoTest struct {
	name     string
	repoName string
	repoURL  string
	want     cloneRepoWant
}

type cloneRepoWant struct {
	noDir         bool
	testGitStatus bool
}

func TestCloneRepo(t *testing.T) {
	tests := []cloneRepoTest{
		{"Not a git repo", "not_a_git_repo", "5.0.0", cloneRepoWant{
			noDir: true,
		}},
		{"Simple clone", "simple_clone", "https://github.com/SergeyDarn/test-module-js.git", cloneRepoWant{}},
		{"Git status", "git_status", "https://github.com/SergeyDarn/test-module-js.git", cloneRepoWant{
			testGitStatus: true,
		}},
	}

	env.Init()
	log.SetLevel(log.ErrorLevel)

	rootReposDir := getPathRootDir(getReposDir())
	os.RemoveAll(rootReposDir)

	t.Run("CloneRepos Group", func(t *testing.T) {
		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				t.Parallel()
				testCloneRepo(t, test)
			})
		}
	})

	os.RemoveAll(rootReposDir)
}

func getPathRootDir(path string) string {
	splitPath := strings.Split(path, string(os.PathSeparator))

	if len(splitPath) == 0 {
		return ""
	}

	return splitPath[0]
}

func testCloneRepo(t *testing.T, test cloneRepoTest) {
	repoDir := getRepoDir(test.repoName)

	var initialGitStatus string
	if test.want.testGitStatus {
		cloneRepoWithChanges(t, test, repoDir)

		initialGitStatus = git.Status(repoDir).String()
	}

	cloneRepo(test.repoName, test.repoURL)

	err, _ := checkRepoDirStatus(repoDir)
	if !test.want.noDir && err != nil {
		t.Fatalf("Expected repo to exist after cloning, but got error: %s", err.Error())
	}

	if test.want.noDir || !test.want.testGitStatus {
		return
	}

	gitStatus := git.Status(repoDir).String()

	if (initialGitStatus != "") && (gitStatus != initialGitStatus) {
		t.Fatalf("Expected repo %s that has git changes to preserve them after cloneRepo call", test.repoName)
	}
}

func cloneRepoWithChanges(t *testing.T, test cloneRepoTest, repoDir string) {
	testFile := "test.txt"

	cloneRepo(test.repoName, test.repoURL)

	err, _ := checkRepoDirStatus(repoDir)
	if err != nil {
		t.Fatal(err.Error())
	}

	_, err = os.Create(filepath.Join(repoDir, testFile))
	if err != nil {
		t.Fatal(err.Error())
	}
}
