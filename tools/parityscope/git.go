package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"
)

// gitTimeoutCst bounds each git call; a diff of a whole wave is well under a
// second.
const gitTimeoutCst = 2 * time.Minute

// repo is a checkout and the merge base a change is read against.
type repo struct {
	root      string
	mergeBase string
	tree      fs.FS
}

func openRepo(dir, base string) (repo, error) {
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return repo{}, err
	}
	root := strings.TrimSpace(top)
	mb, err := git(root, "merge-base", base, "HEAD")
	if err != nil {
		return repo{}, err
	}
	return repo{root: root, mergeBase: strings.TrimSpace(mb), tree: os.DirFS(root)}, nil
}

func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeoutCst)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// inputs reads the diff and wires the two versions' readers.
func (r repo) inputs() (inputs, error) {
	text, err := git(r.root, "diff", "-U0", "--no-color", "--no-ext-diff", "--no-renames",
		"--src-prefix=a/", "--dst-prefix=b/", r.mergeBase, "--")
	if err != nil {
		return inputs{}, err
	}
	diffs, err := parseDiff(text)
	if err != nil {
		return inputs{}, err
	}
	g, err := readGuest(r.tree)
	if err != nil {
		return inputs{}, err
	}
	return inputs{
		diffs:   diffs,
		oldFile: r.oldFile,
		newFile: r.newFile,
		oldGoip: r.oldGoip,
		newGoip: r.newGoip,
		guest:   g,
	}, nil
}

// oldFile is p at the merge base; empty when it did not exist there.
func (r repo) oldFile(p string) ([]byte, error) {
	listed, err := git(r.root, "ls-tree", "--name-only", r.mergeBase, "--", p)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(listed) == "" {
		return nil, nil
	}
	out, err := git(r.root, "show", r.mergeBase+":"+p)
	return []byte(out), err
}

// newFile is p in the working tree; empty when it is gone.
func (r repo) newFile(p string) ([]byte, error) {
	b, err := fs.ReadFile(r.tree, p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	return b, nil
}

func isGoipSource(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, testSuffixCst)
}

func (r repo) oldGoip() (map[string][]byte, error) {
	list, err := git(r.root, "ls-tree", "--name-only", r.mergeBase, goipPkgCst+"/")
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, p := range strings.Fields(list) {
		if !isGoipSource(p) {
			continue
		}
		b, err := r.oldFile(p)
		if err != nil {
			return nil, err
		}
		out[p] = b
	}
	return out, nil
}

func (r repo) newGoip() (map[string][]byte, error) {
	ents, err := fs.ReadDir(r.tree, goipPkgCst)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", goipPkgCst, err)
	}
	out := map[string][]byte{}
	for _, e := range ents {
		if e.IsDir() || !isGoipSource(e.Name()) {
			continue
		}
		p := path.Join(goipPkgCst, e.Name())
		b, err := fs.ReadFile(r.tree, p)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		out[p] = b
	}
	return out, nil
}
