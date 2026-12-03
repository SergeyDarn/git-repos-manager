package manager

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/SergeyDarn/git-repos-manager/env"
	"github.com/SergeyDarn/git-repos-manager/git"
	"github.com/SergeyDarn/go-utils/color"
	errc "github.com/SergeyDarn/go-utils/errorcolor"
	"github.com/SergeyDarn/go-utils/json"
	logc "github.com/SergeyDarn/go-utils/logcolor"

	"charm.land/log/v2"
)

type JSONConfig struct {
	Repositories map[string]string
}

var reposDirPermissions os.FileMode = 0o777

func getReposDir() string {
	return env.GetReposDir()
}

func ReadConfigJSON() JSONConfig {
	configFile := env.GetConfigFile()
	return json.Read[JSONConfig](configFile)
}

func CreateReposDir() {
	err := os.MkdirAll(getReposDir(), reposDirPermissions)
	errc.HandleDesc(err, "error when creating repos folder")
}

func RemoveReposDir() {
	err := os.RemoveAll(getReposDir())
	errc.HandleDesc(err, "error while trying to delete repos folder")
	log.Debug(color.Redf("repos folder deleted before cloning"))
}

func CloneRepos(repos map[string]string, parallelCloning bool) {
	log.Infof("cloning repos into %s", getReposDir())
	fmt.Println()

	start := time.Now()

	if !parallelCloning {
		for name, url := range repos {
			cloneRepo(name, url)
		}
	} else {
		var waitGroup sync.WaitGroup

		for name, url := range repos {
			waitGroup.Add(1)

			go func() {
				cloneRepo(name, url)
				defer waitGroup.Done()
			}()
		}

		waitGroup.Wait()
	}

	log.Infof(
		color.Success("cloning of %d repos took %s"),
		len(repos),
		time.Since(start),
	)
}

func cloneRepo(name string, url string) {
	if !git.IsGitURL(url) {
		return
	}

	repoDir := getRepoDir(name)
	err, isRepoNotCloned := checkRepoDirStatus(repoDir)

	if isRepoNotCloned {
		git.Clone(name, url, repoDir)
		return
	}

	errc.HandleDescf(err, "error while reading repo %s folder", name)

	gitStatus := git.Status(repoDir)
	if gitStatus.String() != "" {
		log.Warnf(
			color.Warn(
				"\nthere are unsaved changes for repo \"%s\" - skipping it\n"+
					"\n%s",
			),
			name,
			gitStatus.String(),
		)
		return
	}

	err = os.RemoveAll(repoDir)
	errc.HandleDescf(err, "error while trying to delete repo folder for %s", name)

	git.Clone(name, url, repoDir)
}

func PullRepos() {
	repos, err := os.ReadDir(getReposDir())
	errc.HandleDesc(err, "error reading repos folder")

	for _, repo := range repos {
		git.Pull(
			getRepoDir(repo.Name()),
		)
	}
}

func ShowReposStatus() {
	repos, err := os.ReadDir(getReposDir())
	errc.HandleDesc(err, "error reading repos folder")
	reposWithChanges := []string{}

	for _, repo := range repos {
		gitStatus := git.Status(
			getRepoDir(repo.Name()),
		)

		if gitStatus.String() != "" {
			reposWithChanges = append(reposWithChanges, repo.Name())
		}
	}

	if len(reposWithChanges) == 0 {
		logc.Success("you have no unsaved repos")
		return
	}

	log.Infof(
		color.Warn("\nunsaved repos (%d):\n\n%s"),
		len(reposWithChanges),
		strings.Join(reposWithChanges, "\n"),
	)
}

func checkRepoDirStatus(repoDir string) (error, bool) {
	_, err := os.Stat(repoDir)
	return err, os.IsNotExist(err)
}

func getRepoDir(repoName string) string {
	return filepath.Join(getReposDir(), repoName)
}
