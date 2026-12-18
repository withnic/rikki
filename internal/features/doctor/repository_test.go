package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRepositoryRejectsOtherCommands(t *testing.T) {
	for _, name := range []string{"sh", "./go", "go version", "sqlc; echo unexpected", "GO"} {
		if _, err := (Repository{}).ToolVersion(context.Background(), name); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("ToolVersion(%q) error = %v, want allowlist rejection", name, err)
		}
	}
}

func TestRepositoryStopsBeforeExecutionWhenContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Repository{}).GoVersion(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("GoVersion error = %v, want context.Canceled", err)
	}
	if _, err := (Repository{Timeout: -time.Millisecond}).ToolVersion(context.Background(), "sqlc"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ToolVersion error = %v, want context.DeadlineExceeded", err)
	}
}
