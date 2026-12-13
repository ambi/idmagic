# クラウドへ接続せず、公開範囲と破壊からの保護を plan の境界で確かめる。
mock_provider "google" {
  mock_resource "google_service_account" {
    defaults = {
      name  = "projects/idmagic-plan-validation/serviceAccounts/ci@idmagic-plan-validation.iam.gserviceaccount.com"
      email = "ci@idmagic-plan-validation.iam.gserviceaccount.com"
    }
  }
}

run "single_host_safety" {
  command = plan
  variables {
    project_id  = "idmagic-plan-validation"
    public_host = "idmagic.example.com"
  }
  assert {
    condition     = google_compute_firewall.web.allow == toset([{ protocol = "tcp", ports = tolist(["80", "443"]) }])
    error_message = "Only HTTP and HTTPS may be publicly reachable."
  }
  assert {
    condition     = google_compute_firewall.iap.source_ranges == toset(["35.235.240.0/20"])
    error_message = "SSH must only be reachable through IAP."
  }
  assert {
    condition = google_compute_instance.main.metadata == tomap({
      enable-oslogin         = "TRUE"
      block-project-ssh-keys = "TRUE"
    })
    error_message = "VM metadata must enable OS Login and contain no host provisioning data."
  }
  assert {
    condition     = google_compute_instance.main.boot_disk[0].auto_delete == false && google_compute_instance.main.deletion_protection
    error_message = "Replacing a VM must not delete its persistent disk."
  }
  assert {
    condition     = google_storage_bucket.backup.public_access_prevention == "enforced" && !google_storage_bucket.backup.force_destroy
    error_message = "Backups must remain private and resist accidental destruction."
  }
  assert {
    condition     = google_artifact_registry_repository_iam_member.writer.role == "roles/artifactregistry.writer" && google_storage_bucket_iam_member.backup_writer.role == "roles/storage.objectCreator"
    error_message = "CI publishing and VM backup permissions must remain resource-scoped."
  }
}
