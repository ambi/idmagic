mock_provider "google" {
  mock_data "google_project" {
    defaults = { number = "123456789012" }
  }
  mock_resource "google_compute_network" {
    defaults = { id = "projects/idmagic-testing/global/networks/idmagic-gke" }
  }
  mock_resource "google_compute_subnetwork" {
    defaults = { id = "projects/idmagic-testing/regions/asia-northeast1/subnetworks/idmagic-gke" }
  }
  mock_resource "google_service_account" {
    defaults = { email = "idmagic-gke-nodes@idmagic-testing.iam.gserviceaccount.com" }
  }
  mock_resource "google_sql_database_instance" {
    defaults = { private_ip_address = "10.187.16.12" }
  }
}

variables {
  project_id              = "idmagic-testing"
  image_project_id        = "idmagic-images-testing"
  secret_project_id       = "idmagic-secrets-testing"
  public_host             = "validation.example.org"
  runtime_database_secret = { name = "database-url", version = "1" }
  keyset_secret           = { name = "keyset", version = "2" }
  ddl_secret              = { name = "schema-password", version = "3" }
  ddl_user                = "idmagic_schema"
}

run "gke_boundaries" {
  command = plan

  assert {
    condition     = google_container_cluster.main.enable_autopilot && google_container_cluster.main.private_cluster_config[0].enable_private_nodes && !google_container_cluster.main.control_plane_endpoints_config[0].ip_endpoints_config[0].enabled
    error_message = "The Autopilot cluster must use private nodes and its IAM-authenticated DNS endpoint."
  }
  assert {
    condition     = google_container_cluster.main.secret_sync_config[0].enabled && google_container_cluster.main.workload_identity_config[0].workload_pool == "idmagic-testing.svc.id.goog"
    error_message = "GKE must synchronize secrets through Workload Identity Federation."
  }
  assert {
    condition     = google_sql_database_instance.main.settings[0].availability_type == "REGIONAL" && !google_sql_database_instance.main.settings[0].ip_configuration[0].ipv4_enabled && google_sql_database_instance.main.settings[0].ip_configuration[0].ssl_mode == "ENCRYPTED_ONLY"
    error_message = "The GKE database must be regional and accept encrypted private connections only."
  }
  assert {
    condition     = google_secret_manager_secret_iam_member.runtime_database.member == "principal://iam.googleapis.com/projects/123456789012/locations/global/workloadIdentityPools/idmagic-testing.svc.id.goog/subject/ns/idmagic/sa/idmagic-runtime-sync" && google_secret_manager_secret_iam_member.runtime_database.secret_id == "database-url" && google_secret_manager_secret_iam_member.schema_password.secret_id == var.ddl_secret.name && google_secret_manager_secret_iam_member.runtime_database.member != google_secret_manager_secret_iam_member.schema_password.member
    error_message = "The schema secret must be granted separately from runtime secrets."
  }
  assert {
    condition     = output.overlay_inputs.database_ip == "10.187.16.12" && output.overlay_inputs.ddl_secret == "projects/idmagic-secrets-testing/secrets/schema-password/versions/3"
    error_message = "The release manifest inputs must contain references and the private database IP."
  }
}
