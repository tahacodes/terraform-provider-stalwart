resource "stalwart_role" "auditor" {
  description = "Read-only access for auditing"

  enabled_permissions = [
    "sysQueuedMessageQuery",
    "sysDmarcExternalReportQuery",
  ]
}
