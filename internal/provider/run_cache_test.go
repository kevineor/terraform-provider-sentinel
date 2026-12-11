package provider

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kevineor/terraform-provider-sentinel/internal/sentinel"
	"github.com/kevineor/terraform-provider-sentinel/internal/sentineltest"
)

// TestFunctionsRunTheCLIOncePerDirectory pins what keeps a run consistent:
// Terraform fails the run when two calls with the same arguments return
// different results, so every call has to share a single Sentinel run instead
// of each taking its own chance at a transient failure.
func TestFunctionsRunTheCLIOncePerDirectory(t *testing.T) {
	dir := sentineltest.PolicyDir(t)
	cli := sentineltest.NewCLI(t, sentineltest.FailingReport, "", 1)
	t.Setenv(sentinel.BinaryEnvVar, cli.Binary)

	first := runTestReport(t, dir)
	second := runTestReport(t, dir)
	if _, funcErr := runFunction(t, NewTestFunction(), dir, types.BoolUnknown()); funcErr != nil {
		t.Fatalf("Run: %s", funcErr)
	}
	// The same directory spelled differently is the same run.
	third := runTestReport(t, filepath.Join(dir, "."))

	if got := cli.Invocations(t); got != 1 {
		t.Errorf("the CLI ran %d times, want 1", got)
	}
	if diff := cmp.Diff(first, second); diff != "" {
		t.Errorf("second call differs (-first +second):\n%s", diff)
	}
	if diff := cmp.Diff(first, third); diff != "" {
		t.Errorf("third call differs (-first +third):\n%s", diff)
	}
}

// TestFunctionsShareAConcurrentRun covers Terraform evaluating several calls at
// once, for instance the preconditions of every instance of a resource: they
// must wait for one run rather than start Sentinel side by side in the same
// directory.
func TestFunctionsShareAConcurrentRun(t *testing.T) {
	dir := sentineltest.PolicyDir(t)
	cli := sentineltest.NewCLI(t, sentineltest.FailingReport, "", 1)
	t.Setenv(sentinel.BinaryEnvVar, cli.Binary)

	const calls = 16
	results := make([]reportTestModel, calls)

	var wg sync.WaitGroup
	for i := range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = runTestReport(t, dir)
		}()
	}
	wg.Wait()

	if got := cli.Invocations(t); got != 1 {
		t.Errorf("the CLI ran %d times, want 1", got)
	}
	for i := 1; i < calls; i++ {
		if diff := cmp.Diff(results[0], results[i]); diff != "" {
			t.Errorf("call %d differs (-first +call):\n%s", i, diff)
		}
	}
}

// TestRunCacheDoesNotCacheErrors checks that a failure to run the CLI at all is
// retried: an error is not a result Terraform holds the provider to.
func TestRunCacheDoesNotCacheErrors(t *testing.T) {
	dir := t.TempDir()
	cli := sentineltest.NewCLI(t, sentineltest.PassingReport, "", 0)
	t.Setenv(sentinel.BinaryEnvVar, cli.Binary)

	cache := newRunCache()
	ctx := context.Background()

	if _, err := cache.Test(ctx, dir); err == nil {
		t.Fatal("Test succeeded without a sentinel.hcl, want an error")
	}

	sentineltest.WriteFile(t, filepath.Join(dir, sentineltest.ConfigFileName), `policy "a" {
  source = "./a.sentinel"
}
`)

	report, err := cache.Test(ctx, dir)
	if err != nil {
		t.Fatalf("Test after adding sentinel.hcl: %s", err)
	}
	if !report.Passed {
		t.Errorf("Passed = false, want true")
	}
}

// TestRunCacheKeysOnTheBinary checks that pointing SENTINEL_BINARY elsewhere is
// not answered from a run of another binary.
func TestRunCacheKeysOnTheBinary(t *testing.T) {
	dir := sentineltest.PolicyDir(t)
	passing := sentineltest.NewCLI(t, sentineltest.PassingReport, "", 0)
	failing := sentineltest.NewCLI(t, sentineltest.FailingReport, "", 1)

	cache := newRunCache()
	ctx := context.Background()

	t.Setenv(sentinel.BinaryEnvVar, passing.Binary)
	first, err := cache.Test(ctx, dir)
	if err != nil {
		t.Fatalf("Test: %s", err)
	}

	t.Setenv(sentinel.BinaryEnvVar, failing.Binary)
	second, err := cache.Test(ctx, dir)
	if err != nil {
		t.Fatalf("Test: %s", err)
	}

	if !first.Passed || second.Passed {
		t.Errorf("Passed = %t then %t, want true then false", first.Passed, second.Passed)
	}
}

// TestRunCacheSharesARunAcrossSymlinks checks that a directory reached through a
// symbolic link shares the run of its target, since two Sentinel runs in one
// directory break each other.
func TestRunCacheSharesARunAcrossSymlinks(t *testing.T) {
	dir := sentineltest.PolicyDir(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skipf("cannot create a symbolic link: %s", err)
	}

	cli := sentineltest.NewCLI(t, sentineltest.PassingReport, "", 0)
	t.Setenv(sentinel.BinaryEnvVar, cli.Binary)

	cache := newRunCache()
	for _, path := range []string{dir, link} {
		if _, err := cache.Test(context.Background(), path); err != nil {
			t.Fatalf("Test(%q): %s", path, err)
		}
	}

	if got := cli.Invocations(t); got != 1 {
		t.Errorf("the CLI ran %d times, want 1", got)
	}
}
