# Same gate as provider::sentinel::test, but the error message says what broke.
# The provider runs Sentinel once per directory for the plan, however often the
# function is called; the local keeps the call in one place when several
# resources check the same result.
locals {
  tests = provider::sentinel::test_report("${path.module}/policies")
}

resource "tfe_policy_set" "this" {
  name         = "example"
  organization = var.organization
  kind         = "sentinel"

  lifecycle {
    precondition {
      condition = local.tests.passed
      error_message = join("\n", concat(
        ["${local.tests.failed_count} of ${local.tests.total} Sentinel tests fail:"],
        local.tests.failures,
      ))
    }
  }
}
