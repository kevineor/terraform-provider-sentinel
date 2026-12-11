package provider

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/kevineor/terraform-provider-sentinel/internal/sentinel"
)

// runs is shared by every function of the provider, so that test and
// test_report agree with each other as well as with themselves.
var runs = newRunCache()

// runCache runs `sentinel test` at most once per policy directory and Sentinel
// binary, for the lifetime of the provider process, and hands every caller the
// same report.
//
// Terraform records the result of each provider defined function call and fails
// the run with "function returned an inconsistent result" when a later call with
// the same arguments returns something else. A configuration can call the same
// function many times in one run: from several modules, from the preconditions
// of every instance of a resource, or from test and test_report alike. Running
// the CLI for each call started Sentinel side by side in the same directory,
// and concurrent runs there break each other: every run reads the manifests
// under .sentinel/test-modules and .sentinel/test-statics when it starts and
// rewrites them for every test case, so a run that starts during another's
// rewrite reads a truncated file and stops with a "Fatal:" error. One call then
// saw a report and another saw a failure, and the run was inconsistent.
//
// Caching per process is the right scope. Terraform evaluates every function
// call of a plan, or of an apply, through a single provider instance, so all of
// them see the same report. The apply runs in a new process and runs the CLI
// again, which is what lets Terraform catch policies that changed after the
// plan.
type runCache struct {
	mu      sync.Mutex
	entries map[runKey]*runEntry
}

type runKey struct {
	binary string
	dir    string
}

// runEntry is a run in flight or done. done is closed once report and err are
// set.
type runEntry struct {
	done   chan struct{}
	report *sentinel.Report
	err    error
}

func newRunCache() *runCache {
	return &runCache{entries: make(map[runKey]*runEntry)}
}

// Test returns the report of `sentinel test` in dir, running the CLI only if no
// earlier call already did. Concurrent calls for the same directory wait for a
// single run rather than starting their own.
//
// A failure to run the CLI at all is not cached: it is returned as an error,
// which Terraform does not record, so a later call may as well try again.
func (c *runCache) Test(ctx context.Context, dir string) (*sentinel.Report, error) {
	binary, err := sentinel.ResolveBinary()
	if err != nil {
		// Let the runner report it, so that a missing configuration is still
		// reported ahead of a missing binary.
		return (&sentinel.Runner{}).Test(ctx, dir)
	}

	key := runKey{binary: binary, dir: canonicalDir(dir)}

	c.mu.Lock()
	entry, ok := c.entries[key]
	if !ok {
		entry = &runEntry{done: make(chan struct{})}
		c.entries[key] = entry
	}
	c.mu.Unlock()

	if ok {
		select {
		case <-entry.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if entry.err == nil {
			return entry.report, nil
		}
		// The run this call waited on failed. Errors are not cached, so try
		// again rather than share an error that may not apply to this call.
		return c.Test(ctx, dir)
	}

	runner := &sentinel.Runner{Binary: binary}
	entry.report, entry.err = runner.Test(ctx, dir)
	if entry.err != nil {
		c.mu.Lock()
		delete(c.entries, key)
		c.mu.Unlock()
	}
	close(entry.done)

	return entry.report, entry.err
}

// canonicalDir names dir the same way however it is spelled, relative or
// absolute, through a symbolic link or not, so that every path to one policy
// directory shares one run. Two runs side by side in the same directory race on
// the manifests Sentinel rewrites under .sentinel.
func canonicalDir(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}
