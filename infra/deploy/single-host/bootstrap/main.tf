terraform {
  required_version = "~> 1.13.0"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "8.12.0"
    }
  }
  # バケット自体の作成時だけローカルに置き、作成後に GCS へ移す。
  backend "local" {}
}

provider "google" {}

variable "project_id" {
  type        = string
  description = "作成する専用 GCP プロジェクトの ID"
}

variable "billing_account" {
  type        = string
  description = "利用する課金アカウントの ID"
}

resource "google_project" "main" {
  project_id      = var.project_id
  name            = "IdMagic single host"
  billing_account = var.billing_account
  deletion_policy = "PREVENT"
  lifecycle { prevent_destroy = true }
}

resource "google_project_service" "storage" {
  project            = google_project.main.project_id
  service            = "storage.googleapis.com"
  disable_on_destroy = false
}

resource "google_storage_bucket" "state" {
  project                     = google_project.main.project_id
  name                        = "${var.project_id}-idmagic-state"
  location                    = local.state_region
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  force_destroy               = false
  versioning { enabled = true }
  lifecycle { prevent_destroy = true }
  depends_on = [google_project_service.storage]
}

output "project_id" { value = google_project.main.project_id }
output "state_bucket" { value = google_storage_bucket.state.name }
