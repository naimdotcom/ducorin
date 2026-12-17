package git

import "strings"

func (service *Service) Sync(project, repoName, action string) (CommandResult, error) {
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return CommandResult{}, err
	}

	var args []string
	switch action {
	case "fetch":
		args = []string{"fetch", "--all", "--prune"}
	case "pull":
		args = []string{"pull", "--ff-only"}
	case "push":
		args = pushArgs(folder)
	default:
		return CommandResult{}, ErrInvalidAction
	}

	out, err := runGit(folder, networkTimeout, false, args...)
	if err != nil {
		return CommandResult{}, err
	}
	return CommandResult{Output: strings.TrimSpace(string(out))}, nil
}

func pushArgs(folder string) []string {
	if _, err := runGit(folder, readTimeout, true, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err == nil {
		return []string{"push"}
	}
	if branchOut, err := runGit(folder, readTimeout, true, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		if branch := strings.TrimSpace(string(branchOut)); branch != "" {
			return []string{"push", "--set-upstream", "origin", branch}
		}
	}
	return []string{"push"}
}
