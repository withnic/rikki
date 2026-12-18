package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/withnic/rikki/internal/shared/config"
	"github.com/withnic/rikki/internal/shared/fssafe"
)

const defaultCommandTimeout = 5 * time.Second

type Repository struct {
	StartDir string
	Timeout  time.Duration
}

func (r Repository) Platform() (osName, arch string) {
	return runtime.GOOS, runtime.GOARCH
}

func (r Repository) ProjectDBMode() (string, error) {
	root, err := fssafe.FindProjectRoot(r.StartDir)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	cfg, err := config.Read(root)
	return cfg.DBMode, err
}

func (r Repository) GoVersion(ctx context.Context) (string, error) {
	return r.ToolVersion(ctx, "go")
}

func (r Repository) ToolVersion(ctx context.Context, name string) (string, error) {
	switch name {
	case "go", "sqlc":
	default:
		return "", fmt.Errorf("command %q is not allowed", name)
	}

	timeout := r.Timeout
	if timeout == 0 {
		timeout = defaultCommandTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return "", err
	}

	cmd := exec.CommandContext(ctx, name, "version")
	cmd.WaitDelay = timeout
	if name == "go" {
		cmd.Env = append(cmd.Environ(), "GOTOOLCHAIN=local")
	}
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return "", fmt.Errorf("%s version: %w", name, err)
	}
	return string(output), nil
}
