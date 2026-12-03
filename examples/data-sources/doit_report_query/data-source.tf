terraform {
  required_providers {
    doit = {
      source  = "doitintl/doit"
      version = "~> 1.0"
    }
    http = {
      source  = "hashicorp/http"
      version = "~> 3.4"
    }
    local = {
      source  = "hashicorp/local"
      version = "~> 2.5"
    }
  }
}

# Fetch the last 3 months of cost data grouped by cloud provider and render a CSV export
data "doit_report_query" "cost_by_provider" {
  file_output = "csv"
  config = {
    metrics = [
      {
        type  = "basic"
        value = "cost"
      }
    ]
    aggregation   = "total"
    time_interval = "month"
    currency      = "USD"
    time_range = {
      mode            = "last"
      amount          = 3
      include_current = true
      unit            = "month"
    }
    dimensions = [
      {
        id   = "year"
        type = "datetime"
      },
      {
        id   = "month"
        type = "datetime"
      }
    ]
    group = [
      {
        id   = "cloud_provider"
        type = "fixed"
      }
    ]
  }
}

# Parse the JSON result
locals {
  query_result = jsondecode(data.doit_report_query.cost_by_provider.result_json)
  # Extract column names (schema objects contain name, type, and optional unit, currency, aggregation, id)
  columns = [for s in local.query_result.schema : s.name]
}

# Download the server-rendered CSV from the signed URL
data "http" "query_csv" {
  url = data.doit_report_query.cost_by_provider.file_output_url
}

resource "local_sensitive_file" "query_csv" {
  filename       = "${path.module}/cost_by_provider.csv"
  content_base64 = data.http.query_csv.response_body_base64
}

# Null here: with file_output set, the rows are in the CSV file rather than inline.
output "row_count" {
  value = data.doit_report_query.cost_by_provider.row_count
}

# ─────────────────────────────────────────────────────────────────────────────
# Render an ad-hoc query as a PNG chart
# ─────────────────────────────────────────────────────────────────────────────
# Set file_output to "png" (or "pdf" / "csv" / "json") to receive a signed download URL
# for the rendered file, without saving a report first. The URL is sensitive and
# valid for up to seven days. This example stores the URL and the file contents
# in Terraform state, so protect that state appropriately.

data "doit_report_query" "top_services_png" {
  file_output = "png"
  config = {
    metrics       = [{ type = "basic", value = "cost" }]
    aggregation   = "total"
    time_interval = "month"
    currency      = "USD"
    time_range = {
      mode            = "last"
      amount          = 3
      unit            = "month"
      include_current = false
    }
    dimensions = [
      { id = "year", type = "datetime" },
      { id = "month", type = "datetime" },
    ]
    # Top 5 services by cost
    group = [{
      id   = "service_description"
      type = "fixed"
      limit = {
        value  = 5
        sort   = "desc"
        metric = { type = "basic", value = "cost" }
      }
    }]
    layout          = "stacked_column_chart"
    sort_dimensions = "a_to_z" # chronological x-axis in the rendered chart
  }
}

data "http" "top_services_png" {
  url = data.doit_report_query.top_services_png.file_output_url
}

resource "local_sensitive_file" "top_services_png" {
  filename       = "${path.module}/top-services.png"
  content_base64 = data.http.top_services_png.response_body_base64
}

# ─────────────────────────────────────────────────────────────────────────────
# Query complete intervals only (exclude_partial_intervals)
# ─────────────────────────────────────────────────────────────────────────────
# The range below includes the current month, but exclude_partial_intervals ends it at
# the last complete month, so the result has no row for the month still in progress.
# The range must contain a complete interval: mode "current" with unit "quarter" and
# time_interval "quarter" has none, so the query would fail and the plan is rejected.

data "doit_report_query" "complete_months" {
  config = {
    metrics       = [{ type = "basic", value = "cost" }]
    aggregation   = "total"
    time_interval = "month"
    currency      = "USD"
    time_range = {
      mode            = "last"
      amount          = 3
      unit            = "month"
      include_current = true
    }
    dimensions = [
      { id = "year", type = "datetime" },
      { id = "month", type = "datetime" },
    ]
    exclude_partial_intervals = true
  }
}

output "complete_months_row_count" {
  value = data.doit_report_query.complete_months.row_count
}
