resource "edge_durable_workflow" "onboarding" {
  name = "user-onboarding"

  spec = {
    worker     = { resource_uid = edge_module_worker.api.id }
    class_name = "OnboardingWorkflow"
  }
}
