---
page_title: "doit_report_result Data Source - terraform-provider-doit"
subcategory: ""
description: |-
  Fetches the results of an existing Cloud Analytics report.
  The report is executed and results are returned as a raw JSON string in result_json. Use Terraform's jsondecode() to parse the results.
  Results are dynamic: they change over time as new billing data is ingested. Every terraform plan re-executes the report.
  The result_json object includes schema (column definitions: name, type, and optional unit, currency, aggregation, and id), rows (data), forecastRows (forecast data), secondaryRows (secondary time range data), cacheHit (whether results were served from cache), and optional details (such as valueAliases).
  Each row contains string, number, or null values corresponding to the schema columns.
---

# doit_report_result (Data Source)

Fetches the results of an existing Cloud Analytics report.

The report is executed and the results are returned as a JSON string in `result_json`. Use Terraform's `jsondecode()` to parse the results.

~> **Note:** Report results are dynamic — they change over time as new billing data is ingested. Every `terraform plan` will re-execute the report. Set `file_output` to `pdf`, `png`, `csv`, or `json` to receive a signed `file_output_url`.

The signed URL lasts up to seven days. If rendering fails, `file_output_url` is null while `result_json` remains available; read the data source again to request a new URL. When a file is rendered, the API clears `rows` from `result_json` (the rows are in the file) and `row_count` is null. With `json`, the API also omits `secondaryRows` and `forecastRows` from `result_json`; the file holds the full result. Use `file_output = "json"` (the full result as a file) or `"csv"` (rows only) for results too large to return inline; without it, an oversized result fails with a "too large" error. The download example stores the URL and file contents in Terraform state, so protect that state appropriately.

The `result_json` field contains the full result object including:

- `schema`: Array of column metadata objects (`name`, `type`, and optional `unit`, `currency`, `aggregation`, and `id` for allocation dimensions)
- `rows`: Data rows (each row is an array of cell values: string, number, or null)
- `forecastRows`: Forecast data rows (if applicable)
- `secondaryRows`: Secondary time range rows (if applicable)
- `cacheHit`: Whether results were served from cache
- `details`: Optional metadata about the result, such as `valueAliases` (display aliases for values that appear in `rows`, keyed by dimension ID and stored value)

## Report Execution and Timeouts

Reports are executed asynchronously: the provider submits the run and polls until it completes. Because no single HTTP request stays open for the duration of the report, the API's 120-second edge timeout does not limit how long a report may take, and the provider's `request_timeout` setting has no practical bearing on it.

The `read` timeout bounds the whole run, from the moment it starts running, and defaults to 5 minutes. Raise it for reports that need longer:

```hcl
timeouts = {
  read = "30m"
}
```

If the `read` timeout is reached — or you interrupt Terraform — the provider cancels the running report before returning the error. See the [Timeouts guide](../guides/timeouts) for details.

The API allows each user at most 3 pending or running report operations and each customer at most 5. The provider runs at most 3 reports of one Terraform run at a time and queues the rest, so a configuration with many report data sources runs them in batches. The `read` timeout starts when a report starts running, not while it waits for its turn. See [Concurrent Reports](../guides/timeouts#concurrent-reports).

## Reports That Exclude Partial Intervals

A report with `exclude_partial_intervals = true` (the console's "Exclude partial intervals" option) runs with its time range ending at the last complete interval of its `time_interval`, as in the console. A report whose time range has no complete interval, for example the current month with a monthly interval and no `secondary_time_range`, fails with a `404` (`no_complete_interval_found`). With a `secondary_time_range` the API applies a daily cutoff to a monthly interval, so the example does not apply.

## Example Usage

```terraform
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

# Fetch the results of an existing report and render a CSV export
data "doit_report_result" "example" {
  id          = "your-report-id"
  file_output = "csv"

  lifecycle {
    postcondition {
      condition     = self.file_output_url != null
      error_message = "The report result was available, but CSV rendering failed. Try applying again."
    }
  }
}

# Parse the JSON results
locals {
  result = jsondecode(data.doit_report_result.example.result_json)
  # Extract column names (schema objects contain name, type, and optional unit, currency, aggregation, id)
  columns = [for s in local.result.schema : s.name]
  # Extract forecast rows if the report has forecast_settings configured
  forecast_rows = try(local.result.forecastRows, [])
}

# Download the server-rendered CSV from the signed URL
data "http" "report_csv" {
  url = data.doit_report_result.example.file_output_url
}

resource "local_sensitive_file" "report_csv" {
  filename       = "${path.module}/report.csv"
  content_base64 = data.http.report_csv.response_body_base64
}

# Fetch results with a custom date range
data "doit_report_result" "custom_range" {
  id         = "your-report-id"
  start_date = "2026-01-01"
  end_date   = "2026-01-31"
}

# Fetch results with an ISO 8601 duration
data "doit_report_result" "last_week" {
  id         = "your-report-id"
  time_range = "P7D"
}

# Render the existing report result as a PDF and download the signed URL.
# If the report is configured with forecast_settings, the rendered chart
# automatically includes the forecast trendline.
data "doit_report_result" "pdf" {
  id          = "your-report-id"
  file_output = "pdf"

  lifecycle {
    postcondition {
      condition     = self.file_output_url != null
      error_message = "The report result was available, but PDF rendering failed. Try applying again."
    }
  }
}

data "http" "report_pdf" {
  url = data.doit_report_result.pdf.file_output_url
}

resource "local_sensitive_file" "report_pdf" {
  filename       = "${path.module}/report.pdf"
  content_base64 = data.http.report_pdf.response_body_base64
}
```

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `id` (String) The ID of the report to fetch results for.

### Optional

- `end_date` (String) An optional parameter to override the report time settings. Must be provided together with `start_date`. Format: `yyyy-mm-dd`.
- `file_output` (String) Optional file format to render from the report result: `pdf`, `png`, `csv`, or `json`. When a file is rendered, the API clears `rows` from `result_json` (the rows are in the file) and `row_count` is null. With `json`, the API also omits `secondaryRows` and `forecastRows` from `result_json`; the file holds the full result. Use `file_output = "json"` (the full result as a file) or `"csv"` (rows only) for results too large to return inline; without it, an oversized result fails with a "too large" error.
- `start_date` (String) An optional parameter to override the report time settings. Must be provided together with `end_date`. Format: `yyyy-mm-dd`.
- `time_range` (String) An optional parameter to override the report time settings. Value should be represented in the ISO 8601 duration format `P[n]Y[n]M[n]D` (e.g., `P7D` for 7 days, `P1M` for 1 month).
- `timeouts` (Attributes) (see [below for nested schema](#nestedatt--timeouts))

### Read-Only

- `cache_hit` (Boolean) If true, results were fetched from the cache.
- `file_output_url` (String, Sensitive) Signed download URL for the requested file. Null if no file was requested or rendering failed. Valid for up to 7 days.
- `report_name` (String) The name of the report.
- `result_json` (String) The full report result as a JSON string. Use `jsondecode()` to parse.

Structure of the decoded JSON object:

- `schema`: Array of column definitions: `name` (string), `type` (string: `string`, `float`, `integer`, `timestamp`), and optional fields `unit` (`currency`, `number`, `percent`), `currency` (ISO 4217 code), `aggregation` (`total`, `percent_total`, `percent_col`, `percent_row`, `total_over_total`, `count`), and `id` (present for allocation dimensions).
- `rows`: Array of row arrays `[][string | number | null]` corresponding to the schema columns.
- `forecastRows`: Array of forecast row arrays (if applicable).
- `secondaryRows`: Array of secondary time range row arrays (if applicable).
- `cacheHit`: Boolean indicating if the result was served from cache.
- `details`: Optional metadata about the result, such as `valueAliases` (display aliases for values that appear in `rows`, keyed by dimension ID like `fixed:cloud_provider` and then by stored value).
- `row_count` (Number) The number of data rows in the result. Null when `file_output` was rendered, because the rows are then in the file instead of inline.

<a id="nestedatt--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
