//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// These tests invoke the shipped shell entry point, including its real Go build
// and native validator. They do not reimplement its mode or quoting logic.
func ciWorkspaceSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			snapshot[path] = "directory"
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			snapshot[path] = "symlink:" + target
			return err
		}
		data, err := os.ReadFile(path)
		snapshot[path] = fmt.Sprintf("%x", sha256.Sum256(data))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func ciScriptCommand(t *testing.T, ctx context.Context, workspace, runnerTemp string, overrides map[string]string) *exec.Cmd {
	t.Helper()
	root := findModuleRoot(t)
	cmd := exec.CommandContext(ctx, "bash", filepath.Join(root, "ci", "run-validation.sh"))
	cmd.Dir = workspace
	cmd.Env = append(os.Environ(),
		"OKF_SOURCE_DIR="+root,
		"OKF_WORKSPACE="+workspace,
		"OKF_WORKING_DIRECTORY=.",
		"OKF_PATH=docs",
		"OKF_PROFILE=",
		"OKF_MODE=all",
		"OKF_ENABLE_HIDDEN=false",
		"OKF_TIMEOUT=30s",
		"OKF_EXCLUDE_DIRS=",
		"RUNNER_TEMP="+runnerTemp,
		"TMPDIR="+runnerTemp,
		"GITHUB_OUTPUT="+filepath.Join(runnerTemp, "output"),
	)
	for name, value := range overrides {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	if err := os.WriteFile(filepath.Join(runnerTemp, "output"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func ciAssertCleanup(t *testing.T, runnerTemp string, exit int) {
	t.Helper()
	output, err := os.ReadFile(filepath.Join(runnerTemp, "output"))
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("exit-code=%d\n", exit); string(output) != want {
		t.Errorf("action output = %q, want %q", output, want)
	}
	leftovers, err := filepath.Glob(filepath.Join(runnerTemp, "okf-validation.*"))
	if err != nil || len(leftovers) != 0 {
		t.Errorf("private build directories were not cleaned up: %v (%v)", leftovers, err)
	}
}

func ciRunScript(t *testing.T, workspace string, overrides map[string]string, wantExit int, wantReport bool) graphCLIReport {
	t.Helper()
	before := ciWorkspaceSnapshot(t, workspace)
	runnerTemp := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := ciScriptCommand(t, ctx, workspace, runnerTemp, overrides)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if ctx.Err() != nil || (err != nil && !errors.As(err, &exitErr)) {
		t.Fatalf("runner failed to execute: %v (context: %v)\n%s", err, ctx.Err(), stderr.String())
	}
	if exit := cmd.ProcessState.ExitCode(); exit != wantExit {
		t.Fatalf("exit = %d, want %d\nstdout: %s\nstderr: %s", exit, wantExit, stdout.String(), stderr.String())
	}
	for stream, output := range map[string]string{"stdout": stdout.String(), "stderr": stderr.String()} {
		if strings.Contains(output, "::") || strings.Contains(output, "##[") {
			t.Errorf("%s contains an executable workflow-command delimiter: %s", stream, output)
		}
	}
	ciAssertCleanup(t, runnerTemp, wantExit)
	if after := ciWorkspaceSnapshot(t, workspace); !reflect.DeepEqual(before, after) {
		t.Errorf("the runner changed the caller workspace\nbefore: %v\nafter: %v", before, after)
	}
	var report graphCLIReport
	if !wantReport {
		if stdout.Len() != 0 {
			t.Errorf("setup failure wrote unexpected stdout: %s", stdout.String())
		}
		return report
	}
	decoder := json.NewDecoder(&stdout)
	if err := decoder.Decode(&report); err != nil {
		t.Fatalf("missing JSON report: %v\nstderr: %s", err, stderr.String())
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		t.Fatalf("report stdout contains additional output: %v", err)
	}
	if report.SchemaVersion != 1 || report.Status != map[int]string{0: "passed", 1: "violations", 2: "incomplete"}[wantExit] {
		t.Errorf("unexpected report contract: %+v", report)
	}
	return report
}

// Exercise the workflow's actual fixture and mutation scripts locally, so a
// second hand-maintained fixture cannot mask a broken CI acceptance scenario.
func ciWorkflowRunStep(t *testing.T, name, workspace string, env ...string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(findModuleRoot(t), ".github", "workflows", "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct {
				Name string `yaml:"name"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	for _, step := range workflow.Jobs["validate-action"].Steps {
		if step.Name == name && step.Run != "" {
			cmd := exec.Command("bash", "--noprofile", "--norc", "-euo", "pipefail", "-c", step.Run)
			cmd.Dir = workspace
			cmd.Env = append(os.Environ(), env...)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("workflow step %q: %v\n%s", name, err, output)
			}
			return
		}
	}
	t.Fatalf("workflow step %q was not found", name)
}

func TestCIValidationScript(t *testing.T) {
	t.Run("clean violating corrected and caller Go configuration", func(t *testing.T) {
		workspace := t.TempDir()
		ciWorkflowRunStep(t, "Create an isolated documentation fixture", workspace)
		graphCLIWrite(t, workspace, "go.work", "this is not a Go workspace\n")
		graphCLIWrite(t, workspace, "go.mod", "this is not the action's Go module\n")
		settings := map[string]string{
			"OKF_WORKING_DIRECTORY": ".action-fixture",
			"GOWORK":                filepath.Join(workspace, "go.work"),
			"GOFLAGS":               "-overlay=" + filepath.Join(workspace, "nonexistent.json"),
			"GOOS":                  "windows",
			"GOTMPDIR":              filepath.Join(workspace, "build-temp"),
		}
		if report := ciRunScript(t, workspace, settings, 0, true); !report.Complete || report.Mode != "all" {
			t.Errorf("clean report = %+v", report)
		}
		ciWorkflowRunStep(t, "Remove an obligatory relationship", workspace)
		report := ciRunScript(t, workspace, settings, 1, true)
		graphCLIRequireFinding(t, report, "", "requirement-source")
		ciWorkflowRunStep(t, "Verify the action propagated the failure", workspace,
			"CLEAN_EXIT=0", "VIOLATION_OUTCOME=failure", "VIOLATION_EXIT=1")
		ciRunScript(t, workspace, settings, 0, true)
		ciWorkflowRunStep(t, "Verify successful correction", workspace, "CORRECTED_EXIT=0")
	})
	t.Run("focused modes and hidden directories", func(t *testing.T) {
		workspace := graphCLIFixture(t)
		for _, mode := range []string{"documents", "profile", "graph"} {
			report := ciRunScript(t, workspace, map[string]string{"OKF_MODE": mode}, 0, true)
			if report.Mode != mode {
				t.Errorf("mode = %q, want %q", report.Mode, mode)
			}
		}
		graphCLIWrite(t, workspace, "docs/.hidden/bad.md", "# Missing frontmatter\n")
		ciRunScript(t, workspace, map[string]string{"OKF_ENABLE_HIDDEN": "true"}, 1, true)
	})
	t.Run("dependency and custom directory exclusions", func(t *testing.T) {
		workspace := graphCLIFixture(t)
		graphCLIWrite(t, workspace, "docs/node_modules/pkg/README.md", "# Third-party readme\n")
		graphCLIWrite(t, workspace, "docs/generated/README.md", "# Generated output\n")
		graphCLIWrite(t, workspace, "docs/cache-dir/README.md", "# Cached output\n")
		report := ciRunScript(t, workspace, map[string]string{"OKF_EXCLUDE_DIRS": "generated,cache-dir"}, 0, true)
		if !report.Complete || strings.Join(report.ExcludedDirectories, ",") != "docs/cache-dir,docs/generated,docs/node_modules" {
			t.Fatalf("CI exclusions not reflected in the report: %+v", report)
		}
		ciRunScript(t, workspace, map[string]string{"OKF_EXCLUDE_DIRS": "generated,"}, 2, false)
	})
	t.Run("required and optional profiles", func(t *testing.T) {
		workspace := t.TempDir()
		ciWorkflowRunStep(t, "Create an isolated documentation fixture", workspace)
		ciWorkflowRunStep(t, "Remove the optional profile", workspace)
		settings := map[string]string{"OKF_WORKING_DIRECTORY": ".action-fixture"}
		required := ciRunScript(t, workspace, settings, 2, true)
		if !required.ProfileRequired || required.ProfileLoaded {
			t.Errorf("CI must require the profile by default: %+v", required)
		}
		ciWorkflowRunStep(t, "Verify missing required profile fails", workspace, "PROFILE_OUTCOME=failure", "PROFILE_EXIT=2")
		settings["OKF_REQUIRE_PROFILE"] = "false"
		optional := ciRunScript(t, workspace, settings, 0, true)
		if optional.ProfileRequired || optional.ProfileLoaded || optional.TypeVocabularyChecked || len(optional.ChecksSkipped) == 0 {
			t.Errorf("optional profile report must disclose unchecked profile rules: %+v", optional)
		}
		ciWorkflowRunStep(t, "Remove the link target", workspace)
		dangling := ciRunScript(t, workspace, settings, 1, true)
		graphCLIRequireFinding(t, dangling, "dangling", "")
		ciWorkflowRunStep(t, "Verify profile-free graph enforcement", workspace, "OPTIONAL_EXIT=0", "DANGLING_OUTCOME=failure", "DANGLING_EXIT=1")
		settings["OKF_MODE"] = "documents"
		ciRunScript(t, workspace, settings, 0, true)
		settings["OKF_PROFILE"] = ".okf-profile.yaml"
		ciRunScript(t, workspace, settings, 2, true)
	})
	t.Run("literal shell characters remain data", func(t *testing.T) {
		workspace := t.TempDir()
		literal := "docs space $(touch SHELL_EXECUTED); literal"
		fixture := graphCLIFixture(t)
		if err := os.Rename(fixture, filepath.Join(workspace, literal)); err != nil {
			t.Fatal(err)
		}
		ciRunScript(t, workspace, map[string]string{
			"OKF_WORKING_DIRECTORY": literal,
			"OKF_PROFILE":           ".okf-profile.yaml",
		}, 0, true)
	})
	t.Run("document filenames cannot inject workflow commands", func(t *testing.T) {
		workspace := graphCLIFixture(t)
		for _, name := range []string{"docs/a\n::warning::FORGED.md", "docs/##[warning]FORGED.md"} {
			// Graph mode permits missing document metadata, but the shared parser
			// logs it to stderr. Both diagnostics and report paths are untrusted.
			graphCLIWrite(t, workspace, name, "---\ntype: anchor\n---\n# Topic\n")
		}
		report := ciRunScript(t, workspace, map[string]string{"OKF_MODE": "graph"}, 0, true)
		var modern, legacy bool
		for _, finding := range report.Findings {
			modern = modern || strings.Contains(finding.File, "::warning::")
			legacy = legacy || strings.Contains(finding.File, "##[warning]")
		}
		if !modern || !legacy {
			t.Errorf("JSON escaping changed decoded report filenames: %+v", report.Findings)
		}
	})
	t.Run("hostile values and directory escapes", func(t *testing.T) {
		workspace := graphCLIFixture(t)
		outside := t.TempDir()
		graphCLIWrite(t, outside, "outside.yaml", graphCLIProfile)
		if err := os.Symlink(outside, filepath.Join(workspace, "escape")); err != nil {
			t.Fatal(err)
		}
		cases := []struct {
			name   string
			values map[string]string
			report bool
		}{
			{"mode expression", map[string]string{"OKF_MODE": "all; touch SHELL_EXECUTED"}, false},
			{"boolean expression", map[string]string{"OKF_ENABLE_HIDDEN": "true; touch SHELL_EXECUTED"}, false},
			{"profile requirement expression", map[string]string{"OKF_REQUIRE_PROFILE": "false; touch SHELL_EXECUTED"}, false},
			{"empty profile requirement", map[string]string{"OKF_REQUIRE_PROFILE": ""}, false},
			{"empty mode", map[string]string{"OKF_MODE": ""}, false},
			{"outside working directory", map[string]string{"OKF_WORKING_DIRECTORY": outside}, false},
			{"symlink working directory", map[string]string{"OKF_WORKING_DIRECTORY": "escape"}, false},
			{"outside profile", map[string]string{"OKF_PROFILE": filepath.Join(outside, "outside.yaml")}, false},
			{"symlink profile parent", map[string]string{"OKF_PROFILE": "escape/outside.yaml"}, false},
			{"path expression", map[string]string{"OKF_PATH": "docs; touch SHELL_EXECUTED"}, true},
			{"profile expression", map[string]string{"OKF_PROFILE": ".okf-profile.yaml; touch SHELL_EXECUTED"}, true},
			{"outside scope", map[string]string{"OKF_PATH": outside}, true},
			{"timeout expression", map[string]string{"OKF_TIMEOUT": "1s; touch SHELL_EXECUTED"}, false},
			{"native timeout", map[string]string{"OKF_TIMEOUT": "1ns"}, true},
			{"workspace cache", map[string]string{"GOCACHE": filepath.Join(workspace, "build-cache")}, false},
			{"workspace temp", map[string]string{"RUNNER_TEMP": workspace}, false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) { ciRunScript(t, workspace, tc.values, 2, tc.report) })
		}
	})
	t.Run("failed build cleans up and returns incomplete", func(t *testing.T) {
		workspace := graphCLIFixture(t)
		badSource := t.TempDir()
		graphCLIWrite(t, badSource, "go.mod", "not a Go module\n")
		graphCLIWrite(t, badSource, "cmd/okf-mcp/main.go", "package main\n")
		ciRunScript(t, workspace, map[string]string{"OKF_SOURCE_DIR": badSource}, 2, false)
	})
}

func TestCIValidationScriptCancellation(t *testing.T) {
	workspace := graphCLIFixture(t)
	runnerTemp := t.TempDir()
	toolDir := t.TempDir()
	// A controlled compiler process makes cancellation deterministic. Success and
	// violation tests above always build and run the real pinned validator source.
	goStub := `#!/usr/bin/env bash
case "$1" in
  env) printf '%s\n' "$OKF_TEST_CACHE" ;;
  build)
    sleep 60 &
    child=$!
    trap 'wait "$child" 2>/dev/null || true; exit 2' HUP INT TERM
    printf '%s\n' "$child" > "$OKF_CHILD_PID"
    printf 'ready\n' > "$OKF_TEST_READY"
    wait "$child"
    ;;
  *) exit 3 ;;
esac
`
	if err := os.WriteFile(filepath.Join(toolDir, "go"), []byte(goStub), 0o755); err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(runnerTemp, "ready")
	childPIDFile := filepath.Join(runnerTemp, "child-pid")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := ciScriptCommand(t, ctx, workspace, runnerTemp, map[string]string{
		"PATH":           toolDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"OKF_TEST_CACHE": toolDir,
		"OKF_TEST_READY": ready,
		"OKF_CHILD_PID":  childPIDFile,
	})
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("build exited before interruption: %v\n%s", err, output.String())
		case <-ctx.Done():
			_ = <-done
			t.Fatalf("build did not start: %s", output.String())
		case <-time.After(10 * time.Millisecond):
		}
	}
	childPIDBytes, err := os.ReadFile(childPIDFile)
	if err != nil {
		t.Fatal(err)
	}
	childPID, err := strconv.Atoi(strings.TrimSpace(string(childPIDBytes)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(childPID, syscall.SIGKILL) })
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = <-done
	if ctx.Err() != nil || cmd.ProcessState.ExitCode() != 2 {
		t.Fatalf("interruption did not return incomplete promptly: %v, exit=%d\n%s", ctx.Err(), cmd.ProcessState.ExitCode(), output.String())
	}
	if err := syscall.Kill(childPID, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("compiler descendant %d survived runner interruption: %v", childPID, err)
	}
	ciAssertCleanup(t, runnerTemp, 2)
	if strings.Contains(output.String(), "::") {
		t.Errorf("runner emitted a workflow command: %s", output.String())
	}
}
