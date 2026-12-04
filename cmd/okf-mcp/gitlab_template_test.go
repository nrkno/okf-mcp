//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// Read the shipped template and substitute declared inputs using its RE2
// constraints. This checks the local script boundary, not GitLab CI Lint or the
// hosted pipeline compiler. Git transport and the fetched entry point remain
// controlled boundaries; shared-runner tests use the real compiler/validator.
func gitlabBootstrap(t *testing.T, overrides map[string]string) (string, map[string]string, error) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(findModuleRoot(t), "templates", "validate-docs.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		Spec struct {
			Inputs map[string]struct {
				Type    string   `yaml:"type"`
				Default *string  `yaml:"default"`
				Regex   string   `yaml:"regex"`
				Options []string `yaml:"options"`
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
	if len(job.Script) != 1 {
		t.Fatal("the template must execute a single bootstrap script")
	}
	for name := range job.Variables {
		if strings.HasPrefix(name, "OKF_") {
			t.Fatalf("%s must not be an overridable job variable", name)
		}
	}
	values := make(map[string]string, len(header.Spec.Inputs))
	for name, input := range header.Spec.Inputs {
		if input.Type != "string" {
			t.Fatalf("%s must be a declared string input", name)
		}
		value := ""
		if input.Default != nil {
			value = *input.Default
		} else if name == "source-ref" {
			value = strings.Repeat("a", 40)
		} else {
			t.Fatalf("unexpected mandatory input: %s", name)
		}
		if override, ok := overrides[name]; ok {
			value = override
		}
		if input.Regex != "" && !regexp.MustCompile(input.Regex).MatchString(value) {
			return "", nil, fmt.Errorf("input %s does not match its declared regex", name)
		}
		if len(input.Options) != 0 && !slices.Contains(input.Options, value) {
			return "", nil, fmt.Errorf("input %s is not one of its declared options", name)
		}
		values[name] = value
	}
	for name := range overrides {
		if _, ok := values[name]; !ok {
			t.Fatalf("override has no declared input: %s", name)
		}
	}
	// Input text must be confined to prefixed lines in a quoted here-document;
	// plain shell interpolation would make quotes and command substitutions code.
	preamble, dataBlock, ok := strings.Cut(job.Script[0], "bind_inputs <<'OKF_VALIDATION_INPUTS'\n")
	if !ok {
		t.Fatal("missing literal input binding")
	}
	dataBlock, postamble, ok := strings.Cut(dataBlock, "\nOKF_VALIDATION_INPUTS\n")
	if !ok || strings.Contains(preamble+postamble, "$[[") {
		t.Fatal("inputs must appear only inside the quoted data block")
	}
	inputRef := regexp.MustCompile(`^value:\$\[\[ inputs\.([a-z-]+) \]\]$`)
	for _, line := range strings.Split(dataBlock, "\n") {
		match := inputRef.FindStringSubmatch(line)
		if len(match) != 2 {
			t.Fatalf("input data line is not prefixed: %q", line)
		}
		if _, ok := values[match[1]]; !ok {
			t.Fatalf("input data line uses an undeclared input: %s", match[1])
		}
	}
	inputRef = regexp.MustCompile(`\$\[\[ inputs\.([a-z-]+) \]\]`)
	script := inputRef.ReplaceAllStringFunc(job.Script[0], func(expression string) string {
		return values[inputRef.FindStringSubmatch(expression)[1]]
	})
	return script, values, nil
}

const gitlabGitStub = `#!/usr/bin/env bash
set -eu
source_dir=$2
shift 2
case "$1" in
  init) printf '%s' "$source_dir" > "$OKF_TEST_SOURCE" ;;
  remote) test "$4" = https://github.com/nrkno/okf-mcp.git ;;
  fetch)
    printf '%s' "$6" > "$OKF_TEST_FETCH_REF"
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
printf '%s\0' "$OKF_WORKING_DIRECTORY" "$OKF_PATH" "$OKF_PROFILE" "$OKF_MODE" "$OKF_ENABLE_HIDDEN" "$OKF_TIMEOUT" "$OKF_REQUIRE_PROFILE" "$OKF_EXCLUDE_DIRS" > "$OKF_TEST_INPUTS"
printf '{"bootstrap_test":true}\n'
exit "$OKF_TEST_EXIT"
RUNNER
    fi
    ;;
  rev-parse)
    if test "$OKF_TEST_CASE" = wrong-commit; then
      printf '%040d\n' 0
    else
      printf '%s\n' "$OKF_TEST_REVISION"
    fi
    ;;
  *) exit 43 ;;
esac
`

func TestGitLabTemplateBootstrap(t *testing.T) {
	for _, tc := range []struct {
		name string
		exit int
	}{
		{"clean", 0}, {"optional-profile", 0}, {"violations", 1}, {"incomplete", 2},
		{"fetch-failure", 2}, {"wrong-commit", 2}, {"missing-runner", 2},
		{"literal-inputs", 0}, {"delimiter-input", 0}, {"invalid-inherited-ref", 0}, {"cancel", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configured := map[string]string{"source-ref": strings.Repeat("b", 40)}
			if tc.name == "optional-profile" {
				configured["require-profile"] = "false"
			}
			if tc.name == "literal-inputs" {
				configured["working-directory"] = " subdirectory 'single' \"double\" \\\t "
				configured["path"] = "docs $(touch SHELL_EXECUTED); `touch BACKTICKS_EXECUTED` $HOME ${HOME} \\\t "
				configured["profile"] = "profile 'quoted' \"literal\" $(touch PROFILE_EXECUTED).yaml"
				configured["mode"] = "graph"
				configured["enable-hidden"] = "true"
				configured["timeout"] = "2m"
				configured["exclude-dirs"] = "generated,$(touch EXCLUDE_EXECUTED)"
			}
			if tc.name == "delimiter-input" {
				configured["path"] = "OKF_VALIDATION_INPUTS"
				configured["profile"] = "value:OKF_VALIDATION_INPUTS"
			}
			script, inputs, err := gitlabBootstrap(t, configured)
			if err != nil {
				t.Fatal(err)
			}
			workspace, control, tools := t.TempDir(), t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(tools, "git"), []byte(gitlabGitStub), 0o755); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "bash", "-c", script)
			cmd.Dir = workspace
			// These simulate the environment GitLab supplies after applying its
			// variable precedence. Every configured value must overwrite them.
			cmd.Env = append(os.Environ(),
				"CI_PROJECT_DIR="+workspace,
				"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"),
				"OKF_TEST_CASE="+tc.name,
				"OKF_TEST_EXIT="+strconv.Itoa(tc.exit),
				"OKF_TEST_SOURCE="+filepath.Join(control, "source"),
				"OKF_TEST_FETCH_REF="+filepath.Join(control, "fetch-ref"),
				"OKF_TEST_REVISION="+strings.Repeat("b", 40),
				"OKF_TEST_INPUTS="+filepath.Join(control, "inputs"),
				"OKF_TEST_READY="+filepath.Join(control, "ready"),
				"OKF_SOURCE_REF="+strings.Repeat("c", 40),
				"OKF_WORKING_DIRECTORY=overridden-directory",
				"OKF_PATH=overridden-path",
				"OKF_PROFILE=overridden-profile.yaml",
				"OKF_MODE=profile",
				"OKF_ENABLE_HIDDEN=true",
				"OKF_TIMEOUT=1ns",
				"OKF_EXCLUDE_DIRS=docs",
				"OKF_REQUIRE_PROFILE=false",
			)
			if tc.name == "invalid-inherited-ref" {
				cmd.Env = append(cmd.Env, "OKF_SOURCE_REF=$(touch SHELL_EXECUTED)")
			}
			if tc.name == "optional-profile" {
				cmd.Env = append(cmd.Env, "OKF_REQUIRE_PROFILE=true")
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
			err = <-done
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
			if fetched, err := os.ReadFile(filepath.Join(control, "fetch-ref")); err != nil || string(fetched) != configured["source-ref"] {
				t.Errorf("fetch did not use the declared source commit: %q (%v)", fetched, err)
			}
			if tc.name != "fetch-failure" && tc.name != "wrong-commit" && tc.name != "missing-runner" && tc.name != "cancel" {
				received, err := os.ReadFile(filepath.Join(control, "inputs"))
				want := strings.Join([]string{inputs["working-directory"], inputs["path"], inputs["profile"], inputs["mode"], inputs["enable-hidden"], inputs["timeout"], inputs["require-profile"], inputs["exclude-dirs"], ""}, "\x00")
				if err != nil || string(received) != want {
					t.Errorf("declared input values changed in transit: got %q, want %q (%v)", received, want, err)
				}
			}
		})
	}
}

func TestGitLabTemplateRejectsInputDataBreakout(t *testing.T) {
	// GitLab uses RE2 for input regex validation before interpolation. Exercise
	// the declared constraints for every value embedded in the data block.
	for _, name := range []string{"source-ref", "working-directory", "path", "profile", "require-profile", "mode", "enable-hidden", "timeout", "exclude-dirs"} {
		for _, value := range []string{"line\nbreak", "carriage\rreturn", "zero\x00byte", "\nOKF_VALIDATION_INPUTS\ntouch SHELL_EXECUTED\n"} {
			t.Run(name+"/"+strconv.Quote(value), func(t *testing.T) {
				if _, _, err := gitlabBootstrap(t, map[string]string{name: value}); err == nil {
					t.Fatal("input constraints accepted a value that can break the literal data boundary")
				}
			})
		}
	}
}
