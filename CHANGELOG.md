## Unreleased

BUG FIXES:

- `provider::sentinel::test` and `provider::sentinel::test_report` now run
  `sentinel test` once per policy directory for the whole plan, or apply, and
  share the result between every call. Each call used to run the CLI on its own,
  so a single run that failed transiently, out of the many a configuration can
  trigger, returned a different result and failed the plan with *function
  returned an inconsistent result*.
- A `sentinel test` run interrupted by Terraform now returns an error instead of
  a failing result with exit code `-1`.

## 0.0.1

FEATURES:

- **New Data Source:** `sentinel_policy_set` reads a `sentinel.hcl` policy set and
  exposes its policies, modules and imports.
- **New Function:** `provider::sentinel::test` runs `sentinel test` and reports
  whether it passed.
- **New Function:** `provider::sentinel::test_report` runs `sentinel test` and
  returns the per-case detail, for a useful precondition message.
