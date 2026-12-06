terraform {
  required_version = ">= 1.8"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = ">= 6.0"
    }
  }
}

variable "project_id" {
  type = string
}

variable "region" {
  type    = string
  default = "us-central1"
}

variable "environment" {
  type    = string
  default = "dev"
}

provider "google" {
  project = var.project_id
  region  = var.region
}

resource "google_container_cluster" "control_plane" {
  name     = "control-plane-${var.environment}"
  location = var.region

  enable_autopilot = true

  initial_node_count = 1

  release_channel {
    channel = "REGULAR"
  }
}

resource "google_sql_database_instance" "control_plane" {
  name             = "control-plane-${var.environment}"
  database_version = "POSTGRES_16"
  region           = var.region

  settings {
    tier              = "db-f1-micro"
    availability_type = "ZONAL"

    ip_configuration {
      ipv4_enabled    = false
      private_network = google_compute_network.control_plane.id
    }
  }

  deletion_protection = false
}

resource "google_compute_network" "control_plane" {
  name = "control-plane-${var.environment}"
}

resource "google_redis_instance" "control_plane_cache" {
  name           = "control-plane-${var.environment}-cache"
  tier           = "BASIC"
  memory_size_gb = 1
  region         = var.region

  authorized_network = google_compute_network.control_plane.id
}