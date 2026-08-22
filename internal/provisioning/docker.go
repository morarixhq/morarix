package provisioning

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// DockerAvailable reports whether the `docker` CLI is on PATH.
func DockerAvailable() bool {
	_, err := exec.LookPath("docker")
	return err == nil
}

// DaemonPing checks whether the Docker daemon is actually reachable (not
// just that the CLI binary exists) via `docker info`.
func DaemonPing(ctx context.Context) error {
	if _, err := exec.LookPath("docker"); err != nil {
		return fmt.Errorf("docker CLI not found on PATH: %w", err)
	}
	cmd := exec.CommandContext(ctx, "docker", "info")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker daemon not reachable: %s", firstLine(stderr.String(), err))
	}
	return nil
}

// composeUp runs `docker compose -f <file> -p <project> up -d` and
// surfaces stderr on failure.
func composeUp(ctx context.Context, composeFile, project string) error {
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", composeFile, "-p", project, "up", "-d")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker compose up: %s", firstLine(stderr.String(), err))
	}
	return nil
}

// composeDown runs `docker compose -f <file> -p <project> down -v
// --remove-orphans`.
func composeDown(ctx context.Context, composeFile, project string) error {
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", composeFile, "-p", project, "down", "-v", "--remove-orphans")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker compose down: %s", firstLine(stderr.String(), err))
	}
	return nil
}

// ComposeLogs returns `docker compose -f <file> -p <project> logs
// [service]` output.
func ComposeLogs(ctx context.Context, composeFile, project, service string) (string, error) {
	args := []string{"compose", "-f", composeFile, "-p", project, "logs", "--no-color"}
	if service != "" {
		args = append(args, service)
	}
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker compose logs: %s", firstLine(stderr.String(), err))
	}
	return stdout.String(), nil
}

// ComposePS returns `docker compose -f <file> -p <project> ps` output.
func ComposePS(ctx context.Context, composeFile, project string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", composeFile, "-p", project, "ps")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker compose ps: %s", firstLine(stderr.String(), err))
	}
	return stdout.String(), nil
}

// composeRunningCount returns how many containers docker compose reports
// as currently running for the given project. Used by shared (reuse) mode
// to decide whether a previous run's containers are actually still up
// before trusting the on-disk run marker.
func composeRunningCount(ctx context.Context, composeFile, project string) (int, error) {
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", composeFile, "-p", project, "ps", "-q", "--status", "running")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("docker compose ps: %s", firstLine(stderr.String(), err))
	}
	return len(strings.Fields(stdout.String())), nil
}

func firstLine(stderr string, err error) string {
	if stderr == "" {
		return err.Error()
	}
	for i, c := range stderr {
		if c == '\n' {
			return stderr[:i]
		}
	}
	return stderr
}
