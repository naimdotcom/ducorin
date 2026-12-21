package git

import "strings"

func (service *Service) Stash(project, repoName, action, message string) (CommandResult, error) {
	folder, err := service.resolveRepo(project, repoName)
	if err != nil {
		return CommandResult{}, err
	}

	var args []string
	switch action {
	case "push":
		args = []string{"stash", "push", "--include-untracked"}
		if trimmed := strings.TrimSpace(message); trimmed != "" {
			args = append(args, "-m", trimmed)
		}
	case "pop":
		args = []string{"stash", "pop"}
	default:
		return CommandResult{}, ErrInvalidAction
	}

	out, err := runGitWithoutPaths(folder, writeTimeout, false, args...)
	if err != nil {
		return CommandResult{}, err
	}
	return CommandResult{Output: strings.TrimSpace(string(out))}, nil
}
