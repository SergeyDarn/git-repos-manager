// Package git provides all git-related logic
package git

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	imageColor "image/color"

	"charm.land/lipgloss/v2"
	"charm.land/log/v2"

	"github.com/SergeyDarn/git-repos-manager/env"
	"github.com/SergeyDarn/go-utils/color"
	errc "github.com/SergeyDarn/go-utils/errorcolor"
	logc "github.com/SergeyDarn/go-utils/logcolor"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
)

const (
	gitURLSeparator = "#"
	gitNormalURL    = "http"
	tagRegexp       = `\d(\..*)+`
)

var (
	repoColor   = lipgloss.Color("#f98b6c")
	urlColor    = lipgloss.Color("#4a26fd")
	tagColor    = lipgloss.Color("#ef4fa6")
	hashColor   = lipgloss.Color("#1e88e5")
	branchColor = lipgloss.Color("#03dac6")
)

func Clone(
	repoName string,
	repoURL string,
	repoDirPath string,
) {
	repoLog := color.Colorf("repo=%s", repoColor, repoName)
	urlLog := color.Colorf("url=%s", urlColor, repoURL)
	log.Debugf("cloning %s %s", repoLog, urlLog)

	cleanRepoURL, commitHash, branch, tag := parseGitURL(repoURL)
	reference := branch
	if tag != "" {
		reference = tag
	}

	options := &git.CloneOptions{
		URL:           cleanRepoURL,
		ReferenceName: reference,
	}

	auth := getGitAuth(repoURL)
	if auth != nil {
		options.Auth = auth
	}

	repo, err := git.PlainClone(repoDirPath, false, options)
	errc.Handlef(err, "error while clonning %s", repoLog)

	if commitHash != "" {
		CheckoutToCommit(repo, repoName, commitHash)
	}

	headName := GetHeadShortName(repo, commitHash != "", tag != "")
	headColor := getGitColor(commitHash != "", tag != "")

	headLog := color.Colorf("head=%s", headColor, headName)
	sucoloressLog := color.Success("cloning successful")
	log.Debugf("%s %s %s", sucoloressLog, repoLog, headLog)
	fmt.Println()
}

func Status(dirPath string) git.Status {
	repo, err := git.PlainOpen(dirPath)
	errc.Handlef(err, "error while trying to open directory in git (GitDirStatus): %s", dirPath)

	workTree, err := repo.Worktree()
	errc.Handlef(err, "error while getting workTree (GitDirStatus) for %s", dirPath)

	status, err := workTree.Status()
	errc.Handlef(err, "Error while trying to get git status for %s", dirPath)

	return status
}

func Pull(dirPath string) {
	repo, err := git.PlainOpen(dirPath)
	if err != nil {
		logc.ErrorDescf(err, "error while trying to open directory in git (GitPull): %s", dirPath)
		return
	}

	head, err := repo.Head()
	if err != nil {
		logc.ErrorDescf(err, "error while getting repo head (GitPull) for %s", dirPath)
		return
	}

	if !head.Name().IsBranch() {
		logc.Warnf("%s is not on any branch. skipping git pull", dirPath)
		return
	}

	workTree, err := repo.Worktree()
	if err != nil {
		logc.ErrorDescf(err, "error while getting workTree (GitPull) for %s", dirPath)
		return
	}

	status, err := workTree.Status()
	errc.Handlef(err, "Error while trying to get git status for %s", dirPath)
	if status.String() != "" {
		logc.Warnf("%s has unsaved changes. skipping git pull", dirPath)
		return
	}

	remotes, err := repo.Remotes()
	if err != nil {
		logc.ErrorDescf(err, "error while getting remotes (GitPull) for %s", dirPath)
		return
	}

	remoteURL := remotes[0].Config().URLs[0]
	branchName := head.Name().Short()

	authOptions := &git.PullOptions{
		ReferenceName: plumbing.NewBranchReferenceName(branchName),
	}
	auth := getGitAuth(remoteURL)
	if auth != nil {
		authOptions.Auth = auth
	}

	err = workTree.Pull(authOptions)
	isUptodateErr := errors.Is(err, git.NoErrAlreadyUpToDate)

	if err != nil && !isUptodateErr {
		logc.ErrorDescf(err, "git pull error for %s", dirPath)
	} else {
		logc.Successf("successfull git pull for %s", dirPath)
	}
}

func CheckoutToCommit(
	repo *git.Repository,
	repoName string,
	commitHash string,
) {
	if commitHash == "" {
		return
	}

	workTree, err := repo.Worktree()
	errc.Handlef(err, "error while getting repo %s worktree before checkout", repoName)

	err = workTree.Checkout(&git.CheckoutOptions{
		Hash: plumbing.NewHash(commitHash),
	})

	repoLog := "repo=" + repoName
	commitLog := "commitHash=" + commitHash
	errc.Handlef(err, "error while trying to checkout repo=%s commitHash=%s", repoLog, commitLog)

	repoColorLog := color.Color(repoLog, repoColor)
	commitColorLog := color.Color(commitLog, hashColor)
	log.Debugf("sucessful checkout for %s to %s", repoColorLog, commitColorLog)
}

func IsGitURL(url string) bool {
	return strings.Contains(url, "git")
}

func GetHeadShortName(repo *git.Repository, isCommit bool, isTag bool) string {
	head, err := repo.Head()
	errc.Handle(err, "error while getting repo head (GetHeadShortName)")

	if isCommit {
		return head.Hash().String()
	}

	if isTag {
		headTag := GetHeadTag(repo)
		if headTag == nil {
			errc.Panicf("couldn't find tag for head %s (GetHeadShortName)", head.String())
		}

		return headTag.Name().Short()
	}

	return head.Name().Short()
}

func GetHeadTag(repo *git.Repository) *plumbing.Reference {
	head, err := repo.Head()
	errc.Handle(err, "error while getting repo head (GetHeadTag)")

	tags, err := repo.Tags()
	errc.Handle(err, "error while getting repo tags (GetHeadTag)")

	var headTag *plumbing.Reference

	tags.ForEach(func(tag *plumbing.Reference) error {
		tagHash, err := repo.ResolveRevision(plumbing.Revision(tag.Name()))
		errc.Handle(err, "error while resolving revision (GetHeadTag)")

		if *tagHash == head.Hash() {
			headTag = tag
		}

		return nil
	})

	return headTag
}

// Returns cleanUrl, commitHash, branch, tag
func parseGitURL(gitURL string) (
	string,
	string,
	plumbing.ReferenceName,
	plumbing.ReferenceName,
) {
	if !IsGitURL(gitURL) {
		return "", "", "", ""
	}

	splitURL := strings.Split(gitURL, gitURLSeparator)
	cleanURL := splitURL[0]
	hasReference := len(splitURL) > 1

	if !hasReference {
		return cleanURL, "", "", ""
	}

	if (splitURL[1] == "") || (len(splitURL) > 2) {
		errc.Panicf("cannot properly parse url %s. aborting", gitURL)
	}

	baseReference := splitURL[1]
	commitHash, branch, tag := prepareGitReference(baseReference)

	return cleanURL, commitHash, branch, tag
}

// Returns commitHash, branch, tag
func prepareGitReference(baseReference string) (
	string,
	plumbing.ReferenceName,
	plumbing.ReferenceName,
) {
	var commitHash string
	var branch plumbing.ReferenceName
	var tag plumbing.ReferenceName

	tagRegexp, _ := regexp.Compile(tagRegexp)

	if tagRegexp.MatchString(baseReference) {
		tag = plumbing.NewTagReferenceName(baseReference)
	} else if plumbing.IsHash(baseReference) {
		commitHash = baseReference
	} else {
		branch = plumbing.NewBranchReferenceName(baseReference)
	}

	baseLog := "parsed from git url "

	if commitHash != "" {
		commitLog := color.Colorf("commitHash=%s", hashColor, commitHash)
		log.Debug(baseLog + commitLog)
	}

	if branch != "" {
		branchLog := color.Colorf("branch=%s", branchColor, branch.Short())
		log.Debug(baseLog + branchLog)
	}

	if tag != "" {
		tagLog := color.Colorf("tag=%s", tagColor, tag.Short())
		log.Debug(baseLog + tagLog + " ")
	}

	return commitHash, branch, tag
}

func getGitAuth(repoURL string) *ssh.PublicKeys {
	if strings.Contains(repoURL, gitNormalURL) {
		return nil
	}

	sshKeyPath := env.GetSSHKeyPath()
	sshKeyPassword := env.GetSSHKeyPassword()

	auth, err := ssh.NewPublicKeysFromFile("git", sshKeyPath, sshKeyPassword)
	errc.Handle(err, "error while creating ssh git auth")

	return auth
}

func getGitColor(isHash bool, isTag bool) imageColor.Color {
	if isHash {
		return hashColor
	}

	if isTag {
		return tagColor
	}

	return branchColor
}
