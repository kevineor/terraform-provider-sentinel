# A policy set that Terraform itself renders, gated on its own Sentinel tests.
#
#   terraform init
#   terraform apply
#
# Then break the generated policy through its input and apply again:
#
#   terraform apply -var 'allowed_types=["m5.large"]'
#
# The precondition refuses and lists the failing test.
#
# The point of this example is the ordering. Both the functions and the data
# source read the disk while Terraform builds the plan, and local_file writes
# during apply, so the obvious form fails on the first plan:
#
#   locals {
#     tests = provider::sentinel::test_report(local.policy_dir)  # no such directory
#   }
#
# terraform_data.written is what fixes it. See the comment on it below.

terraform {
  required_version = ">= 1.8.0"

  required_providers {
    sentinel = {
      source = "kevineor/sentinel"
    }
    local = {
      source = "hashicorp/local"
    }
  }
}

variable "allowed_types" {
  description = "Instance types the generated policy allows."
  type        = list(string)
  default     = ["t3.micro", "t3.small"]
}

variable "enforcement_level" {
  description = "Enforcement level written into the generated sentinel.hcl."
  type        = string
  default     = "hard-mandatory"
}

locals {
  policy_dir = "${path.module}/generated"

  # The policy and its sentinel.hcl come out of a template.
  rendered = {
    "restrict-instance-type.sentinel" = templatefile(
      "${path.module}/templates/restrict-instance-type.sentinel.tftpl",
      { allowed_types = var.allowed_types },
    )
    "sentinel.hcl" = templatefile(
      "${path.module}/templates/sentinel.hcl.tftpl",
      { enforcement_level = var.enforcement_level },
    )
  }

  # The test cases and their mocks are copied as they are.
  fixtures = fileset("${path.module}/static", "**")
}

resource "local_file" "rendered" {
  for_each = local.rendered

  filename = "${local.policy_dir}/${each.key}"
  content  = each.value
}

resource "local_file" "fixture" {
  for_each = local.fixtures

  filename = "${local.policy_dir}/${each.value}"
  content  = file("${path.module}/static/${each.value}")
}

# The directory has to reach the function as something Terraform cannot resolve
# at plan time, or the function runs before local_file has written anything.
#
# output is unknown until this resource is created, so Terraform defers the call
# to apply, where depends_on has already ordered the writes first.
# triggers_replace on the file checksums makes output unknown again whenever a
# rendered file changes, so editing a template re-runs the tests.
resource "terraform_data" "written" {
  triggers_replace = [
    for file in concat(values(local_file.rendered), values(local_file.fixture)) :
    file.content_sha256
  ]

  input = local.policy_dir

  depends_on = [local_file.rendered, local_file.fixture]
}

locals {
  tests = provider::sentinel::test_report(terraform_data.written.output)
}

# The data source reads the disk at plan time too. depends_on is enough here: it
# delays the read to apply on its own.
data "sentinel_policy_set" "generated" {
  path = local.policy_dir

  depends_on = [terraform_data.written]
}

# Stands in for the tfe_policy that would publish the generated policy set. Note
# that the generated files are already on disk when this refuses: the gate stops
# what publishes the policy set, not what rendered it.
resource "terraform_data" "policy_set" {
  input = data.sentinel_policy_set.generated.enforcement_levels

  lifecycle {
    precondition {
      condition = local.tests.passed
      error_message = join("\n", concat(
        ["The Sentinel tests of the generated policy set fail, so it is not published:"],
        local.tests.failures,
      ))
    }
  }
}

output "enforcement_levels" {
  description = "Enforcement level of each generated policy."
  value       = data.sentinel_policy_set.generated.enforcement_levels
}

output "test_summary" {
  description = "How the Sentinel test run on the generated policies went."
  value = {
    passed = local.tests.passed
    total  = local.tests.total
    failed = local.tests.failed_count
  }
}
