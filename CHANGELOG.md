## Unreleased

DOCUMENTATION:

- Document how to use the provider against a policy set Terraform renders itself,
  `templatefile` into `local_file`: both the functions and the data source read
  the disk at plan time, so the write has to be ordered ahead of them.
- **New Example:** `examples/local-templated` runs that pattern end to end.

## 0.0.1

FEATURES:

- **New Data Source:** `sentinel_policy_set` reads a `sentinel.hcl` policy set and
  exposes its policies, modules and imports.
- **New Function:** `provider::sentinel::test` runs `sentinel test` and reports
  whether it passed.
- **New Function:** `provider::sentinel::test_report` runs `sentinel test` and
  returns the per-case detail, for a useful precondition message.
