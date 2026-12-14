mock_provider "google" {
  mock_resource "google_compute_network" {
    defaults = { id = "projects/idmagic-testing/global/networks/idmagic-run" }
  }
  mock_resource "google_sql_database_instance" {
    defaults = { private_ip_address = "10.186.16.2" }
  }
}

override_resource {
  target = google_compute_global_address.edge
  values = { address = "192.0.2.1" }
}

variables {
  project_id              = "idmagic-testing"
  secret_project_id       = "idmagic-secrets-testing"
  public_host             = "idmagic.example.com"
  backend_image           = "asia-northeast1-docker.pkg.dev/example/idmagic/idmagic@sha256:1111111111111111111111111111111111111111111111111111111111111111"
  frontend_image          = "asia-northeast1-docker.pkg.dev/example/idmagic/idmagic-frontend@sha256:2222222222222222222222222222222222222222222222222222222222222222"
  schema_image            = "asia-northeast1-docker.pkg.dev/example/idmagic/schema@sha256:3333333333333333333333333333333333333333333333333333333333333333"
  runtime_database_secret = { name = "database-url", version = "1" }
  keyset_secret           = { name = "keyset", version = "2" }
  ddl_secret              = { name = "schema-password", version = "3" }
  ddl_user                = "idmagic_schema"
}

run "cloud_run_boundaries" {
  command = plan

  assert {
    condition     = google_cloud_run_v2_service.web.ingress == "INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER" && google_cloud_run_v2_service.web.default_uri_disabled
    error_message = "The public hostname must reach Cloud Run through the load balancer."
  }
  assert {
    condition     = one([for container in google_cloud_run_v2_service.web.template[0].containers : container.ports[0].container_port if container.name == "frontend"]) == 8080 && alltrue([for container in google_cloud_run_v2_service.web.template[0].containers : length(container.ports) == 0 if container.name == "api"])
    error_message = "Only the frontend container may handle ingress."
  }
  assert {
    condition     = google_cloud_run_v2_worker_pool.main.scaling[0].manual_instance_count == 1 && google_cloud_run_v2_worker_pool.main.scaling[0].scaling_mode == "MANUAL"
    error_message = "One worker must remain active independently of HTTP requests."
  }
  assert {
    condition     = google_sql_database_instance.main.settings[0].availability_type == "ZONAL" && !google_sql_database_instance.main.settings[0].ip_configuration[0].ipv4_enabled && google_sql_database_instance.main.settings[0].ip_configuration[0].ssl_mode == "ENCRYPTED_ONLY"
    error_message = "Cloud SQL must use encrypted private connections."
  }
  assert {
    condition     = google_cloud_run_v2_service.web.template[0].vpc_access[0].egress == "ALL_TRAFFIC" && google_compute_firewall.deny.destination_ranges == toset(["0.0.0.0/0"]) && length(google_compute_firewall.external) == 0
    error_message = "Public egress must be denied until destinations are supplied."
  }
  assert {
    condition     = google_secret_manager_secret_iam_member.schema_password.secret_id == var.ddl_secret.name && google_secret_manager_secret_iam_member.web_database.secret_id == "database-url" && google_secret_manager_secret_iam_member.web_keyset.secret_id == "keyset"
    error_message = "Workloads and the schema job must use their assigned secrets."
  }
}

run "reject_shared_schema_secret" {
  command = plan
  variables {
    ddl_secret = { name = "database-url", version = "3" }
  }
  expect_failures = [var.ddl_secret]
}
