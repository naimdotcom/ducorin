package git

import (
	"strings"
)

type Branch struct {
	Name     string `json:"name"`
	Current  bool   `json:"current"`
	Upstream string `json:"upstream"`
	Ahead    int    `json:"ahead"`
	Behind   int    `json:"behind"`
	Subject  string `json:"subject"`
	Date     string `json:"date"`
}

type RemoteBranch struct {
	Name string `json:"name"`
}

type BranchesResult struct {
	Current  string         `json:"current"`
	Detached bool           `json:"detached"`
	Local    []Branch       `json:"local"`
	Remote   []RemoteBranch `json:"remote"`
}

type CommandResult struct {
	Output string `json:"output"`
}

func (service *Service) Branches(project, repoName string) (BranchesResult, error) {
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return BranchesResult{}, err
	}

	localRaw, err := runGit(
		folder,
		readTimeout,
		true,
		"for-each-ref",
		"--sort=-committerdate",
		"--format=%(HEAD)%1f%(refname:short)%1f%(upstream:short)%1f%(upstream:track,nobracket)%1f%(contents:subject)%1f%(committerdate:iso-strict)%00",
		"refs/heads",
	)
	if err != nil {
		return BranchesResult{}, err
	}

	remoteRaw, err := runGit(
		folder,
		readTimeout,
		true,
		"for-each-ref",
		"--sort=refname",
		"--format=%(refname:short)%1f%(symref)%00",
		"refs/remotes",
	)
	if err != nil {
		return BranchesResult{}, err
	}

	result := BranchesResult{
		Local:  parseLocalBranches(localRaw),
		Remote: parseRemoteBranches(remoteRaw),
	}
	for _, branch := range result.Local {
		if branch.Current {
			result.Current = branch.Name
			return result, nil
		}
	}

	if headOut, err := runGit(folder, readTimeout, true, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		result.Current = strings.TrimSpace(string(headOut))
		return result, nil
	}
	if shaOut, err := runGit(folder, readTimeout, true, "rev-parse", "--short", "HEAD"); err == nil {
		result.Current = strings.TrimSpace(string(shaOut))
		result.Detached = true
	}
	return result, nil
}

func (service *Service) Checkout(project, repoName, branch string, create bool) (CommandResult, error) {
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return CommandResult{}, err
	}
	if err := validateBranchName(folder, branch); err != nil {
		return CommandResult{}, err
	}

	var args []string
	if create {
		args = []string{"switch", "-c", branch}
	} else if isRemoteOnlyBranch(folder, branch) {
		args = []string{"switch", "--track", branch}
	} else {
		args = []string{"switch", branch}
	}

	out, err := runGit(folder, writeTimeout, false, args...)
	if err != nil {
		return CommandResult{}, err
	}
	return CommandResult{Output: strings.TrimSpace(string(out))}, nil
}

func isRemoteOnlyBranch(folder, branch string) bool {
	if _, err := runGit(folder, readTimeout, true, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return false
	}
	_, err := runGit(folder, readTimeout, true, "show-ref", "--verify", "--quiet", "refs/remotes/"+branch)
	return err == nil
}
