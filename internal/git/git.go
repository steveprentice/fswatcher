package git

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
)

type Repo struct {
	Root string
}

func Discover(path string) (*Repo, error) {
	out, err := exec.Command("git", "-C", path, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, nil
		}
		return nil, err
	}

	root := strings.TrimSpace(string(out))
	if root == "" {
		return nil, nil
	}
	root = canonical(root)

	return &Repo{Root: filepath.Clean(root)}, nil
}

func (r *Repo) IsInside(path string) bool {
	path = canonical(path)
	rel, err := filepath.Rel(r.Root, path)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
}

func (r *Repo) Relative(path string) (string, error) {
	path = canonical(path)
	rel, err := filepath.Rel(r.Root, path)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func (r *Repo) IsTracked(relPath string) (bool, error) {
	_, err := exec.Command("git", "-C", r.Root, "ls-files", "--error-unmatch", "--", relPath).Output()
	if err == nil {
		return true, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

func (r *Repo) IsUntracked(relPath string) (bool, error) {
	out, err := exec.Command("git", "-C", r.Root, "ls-files", "--others", "--exclude-standard", "--", relPath).Output()
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) != "", nil
}

func (r *Repo) Diff(relPath string) (string, error) {
	out, err := exec.Command("git", "-C", r.Root, "diff", "--no-color", "--no-ext-diff", "--", relPath).Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func canonical(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path
	}
	return resolved
}
