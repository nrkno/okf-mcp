//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// The bootstrap is exercised from the shipped template. Git transport and the
// fetched entry point are controlled boundaries here; shared-runner tests use
// the real compiler and validator. These tests are not a GitLab pipeline run.
func gitlabBootstrap(t *testing.T) (string, []string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(findModuleRoot(t), "templates", "validate-docs.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		Spec struct {
			Inputs map[string]struct {
				Type    string  `yaml:"type"`
				Default *string `yaml:"default"`
			} `yaml:"inputs"`
		} `yaml:"spec"`
	}
	var body map[string]struct {
		Variables map[string]yaml.Node `yaml:"variables"`
		Script    []string             `yaml:"script"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&header); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(&body); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		t.Fatalf("unexpected trailing template document: %v", err)
	}
	if len(body) != 1 {
		t.Fatal("the template must add one job without global pipeline configuration")
	}
	job := body["$[[ inputs.job-name ]]"]
	if len(job.Script) != 1 || strings.Contains(job.Script[0], "$[[") {
		t.Fatal("inputs must reach the script as environment data, not shell source")
	}
	inputRef := regexp.MustCompile(`^\$\[\[ inputs\.([a-z-]+) \]\]$`)
	var env []string
	for name, node := range job.Variables {
		if !strings.HasPrefix(name, "OKF_") {
			continue
		}
		var variable struct {
			Value  string `yaml:"value"`
			Expand *bool  `yaml:"expand"`
		}
		if err := node.Decode(&variable); err != nil {
			t.Fatal(err)
		}
		match := inputRef.FindStringSubmatch(variable.Value)
		if len(match) != 2 || variable.Expand == nil || *variable.Expand {
			t.Fatalf("%s must use a nonexpanding input value", name)
		}
		input, ok := header.Spec.Inputs[match[1]]
		if !ok || input.Type != "string" {
			t.Fatalf("%s has no declared string input", name)
		}
		value := strings.Repeat("a", 40)
		if input.Default != nil {
			value = *input.Default
		} else if match[1] != "source-ref" {
			t.Fatalf("unexpected mandatory input: %s", match[1])
		}
		env = append(env, name+"="+value)
	}
	return job.Script[0], env
}

const gitlabGitStub = `#!/usr/bin/env bash
set -eu
source_dir=$2
shift 2
case "$1" in
  init) printf '%s' "$source_dir" > "$OKF_TEST_SOURCE" ;;
  remote) test "$4" = https://github.com/nrkno/okf-mcp.git ;;
  fetch)
    case "$OKF_TEST_CASE" in
      fetch-failure) exit 42 ;;
      cancel)
        sleep 60 &
        descendant=$!
        trap 'kill "$descendant" 2>/dev/null || true; wait "$descendant" 2>/dev/null || true; exit 143' TERM
        printf '%s %s' "$$" "$descendant" > "$OKF_TEST_READY"
        wait "$descendant"
        ;;
    esac
    ;;
  checkout)
    if test "$OKF_TEST_CASE" != missing-runner; then
      mkdir -p "$source_dir/ci"
      cat > "$source_dir/ci/run-validation.sh" <<'RUNNER'
printf '%s\0' "$OKF_WORKING_DIRECTORY" "$OKF_PATH" "$OKF_PROFILE" "$OKF_MODE" "$OKF_ENABLE_HIDDEN" "$OKF_TIMEOUT" "$OKF_REQUIRE_PROFILE" > "$OKF_TEST_INPUTS"
printf '{"bootstrap_test":true}\n'
exit "$OKF_TEST_EXIT"
RUNNER
    fi
    ;;
  rev-parse)
    if test "$OKF_TEST_CASE" = wrong-commit; then
      printf '%040d\n' 0
    else
      printf '%s\n' "$OKF_SOURCE_REF"
    fi
    ;;
  *) exit 43 ;;
esac
`

func TestGitLabTemplateBootstrap(t *testing.T) {
	script, defaults := gitlabBootstrap(t)
	for _, tc := range []struct {
		name string
		exit int
	}{
		{"clean", 0}, {"optional-profile", 0}, {"violations", 1}, {"incomplete", 2},
		{"fetch-failure", 2}, {"wrong-commit", 2}, {"missing-runner", 2},
		{"invalid-ref", 2}, {"cancel", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace, control, tools := t.TempDir(), t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(tools, "git"), []byte(gitlabGitStub), 0o755); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "bash", "-c", script)
			cmd.Dir = workspace
			cmd.Env = append(os.Environ(), defaults...)
			cmd.Env = append(cmd.Env,
				"CI_PROJECT_DIR="+workspace,
				"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"),
				"OKF_TEST_CASE="+tc.name,
				"OKF_TEST_EXIT="+strconv.Itoa(tc.exit),
				"OKF_TEST_SOURCE="+filepath.Join(control, "source"),
				"OKF_TEST_INPUTS="+filepath.Join(control, "inputs"),
				"OKF_TEST_READY="+filepath.Join(control, "ready"),
				"OKF_WORKING_DIRECTORY=subdirectory space",
				"OKF_PATH=docs $(touch SHELL_EXECUTED); literal",
				"OKF_PROFILE=profile\nwith-newline.yaml",
			)
			if tc.name == "invalid-ref" {
				cmd.Env = append(cmd.Env, "OKF_SOURCE_REF=$(touch SHELL_EXECUTED)")
			}
			if tc.name == "optional-profile" {
				cmd.Env = append(cmd.Env, "OKF_REQUIRE_PROFILE=false")
			}
			var output bytes.Buffer
			cmd.Stdout, cmd.Stderr = &output, &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			var descendants []int
			if tc.name == "cancel" {
				for {
					data, err := os.ReadFile(filepath.Join(control, "ready"))
					if err == nil && len(strings.Fields(string(data))) == 2 {
						for _, value := range strings.Fields(string(data)) {
							pid, err := strconv.Atoi(value)
							if err != nil {
								t.Fatal(err)
							}
							descendants = append(descendants, pid)
							defer func() { _ = syscall.Kill(pid, syscall.SIGKILL) }()
						}
						break
					}
					select {
					case err := <-done:
						t.Fatalf("bootstrap exited before cancellation: %v\n%s", err, output.String())
					case <-ctx.Done():
						_ = <-done
						t.Fatalf("bootstrap did not reach fetch: %s", output.String())
					case <-time.After(10 * time.Millisecond):
					}
				}
				if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			err := <-done
			var exitErr *exec.ExitError
			if ctx.Err() != nil || (err != nil && !errors.As(err, &exitErr)) || cmd.ProcessState.ExitCode() != tc.exit {
				t.Fatalf("exit=%d, want=%d, err=%v, context=%v\n%s", cmd.ProcessState.ExitCode(), tc.exit, err, ctx.Err(), output.String())
			}
			for _, pid := range descendants {
				if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
					t.Errorf("bootstrap descendant %d survived cancellation: %v", pid, err)
				}
			}
			if source, err := os.ReadFile(filepath.Join(control, "source")); err == nil {
				if _, err := os.Stat(string(source)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("source checkout was not removed: %s (%v)", source, err)
					_ = os.RemoveAll(string(source))
				}
			}
			if entries, err := os.ReadDir(workspace); err != nil || len(entries) != 0 {
				t.Errorf("bootstrap modified the caller workspace: %v (%v)", entries, err)
			}
			if tc.name == "clean" || tc.name == "optional-profile" || tc.name == "violations" || tc.name == "incomplete" {
				inputs, err := os.ReadFile(filepath.Join(control, "inputs"))
				want := "subdirectory space\x00docs $(touch SHELL_EXECUTED); literal\x00profile\nwith-newline.yaml\x00all\x00false\x0030s\x00true\x00"
				if tc.name == "optional-profile" {
					want = strings.TrimSuffix(want, "true\x00") + "false\x00"
				}
				if err != nil || string(inputs) != want {
					t.Errorf("input values changed in transit: %q (%v)", inputs, err)
				}
			}
		})
	}
}
