package deploy

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/btschwartz12/autodeploy/model"
)

const (
	// settleTime gives freshly started containers or units a moment before
	// the first check.
	settleTime = 10 * time.Second
	// pollInterval is how often the health checks are retried until the
	// flow's deadline (flow_timeout).
	pollInterval = 3 * time.Second
)

// post verifies the deployment actually came up:
//   - systemd: the configured unit is active
//   - compose: every service in the project is running (not just "some line
//     contains Up", which a healthy cloudflared sidecar always satisfied)
//   - healthcheck_url answers with a 2xx
//
// Checks are retried until they pass or the flow's context expires.
func (d *Deployer) post(ctx context.Context, service *model.Service) error {
	d.logger.Infow("waiting before health checks", "service", service.Name, "duration", settleTime)
	select {
	case <-time.After(settleTime):
	case <-ctx.Done():
		return ctx.Err()
	}

	check := func() error {
		if service.HasSystemdService() {
			if err := runCommand(ctx, service, false, "systemctl", "is-active", "--quiet", service.SystemdService); err != nil {
				return fmt.Errorf("systemd unit %s is not active: %w", service.SystemdService, err)
			}
		}
		if service.ComposeService {
			if err := composeAllRunning(ctx, service); err != nil {
				return err
			}
		}
		if service.HealthcheckURL != "" {
			if err := checkHTTP(ctx, http.DefaultClient, service.HealthcheckURL); err != nil {
				return err
			}
		}
		return nil
	}

	var lastErr error
	for {
		if lastErr = check(); lastErr == nil {
			d.logger.Infow("health checks passed", "service", service.Name)
			return nil
		}
		d.logger.Infow("health check not passing yet", "service", service.Name, "error", lastErr)
		select {
		case <-time.After(pollInterval):
		case <-ctx.Done():
			return fmt.Errorf("unhealthy after deploy: %w", lastErr)
		}
	}
}

// composeAllRunning fails unless every service in the compose project in
// service.Path has a container in the "running" state.
func composeAllRunning(ctx context.Context, service *model.Service) error {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", "compose", "ps", "-a", "--format", "{{.Service}} {{.State}}")
	cmd.Dir = service.Path
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker compose ps failed: %w\n%s", err, stderr.String())
	}
	return parseComposeStates(stdout.String())
}

// parseComposeStates checks "docker compose ps --format '{{.Service}} {{.State}}'"
// output: at least one container, and all of them running.
func parseComposeStates(out string) error {
	var notRunning []string
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		n++
		if fields[1] != "running" {
			notRunning = append(notRunning, fields[0]+"="+fields[1])
		}
	}
	if n == 0 {
		return fmt.Errorf("no compose containers found")
	}
	if len(notRunning) > 0 {
		return fmt.Errorf("compose services not running: %s", strings.Join(notRunning, ", "))
	}
	return nil
}

// checkHTTP requests url and fails unless it answers with a 2xx status.
func checkHTTP(ctx context.Context, client *http.Client, url string) error {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("bad healthcheck_url %q: %w", url, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck %s failed: %w", url, err)
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("healthcheck %s returned %d", url, resp.StatusCode)
	}
	return nil
}
