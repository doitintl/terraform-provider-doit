---
page_title: "doit_report_query Data Source - terraform-provider-doit"
subcategory: ""
description: |-
  Runs an ad-hoc Cloud Analytics query without persisting a report.
  The query is executed with the provided config and results are returned as a raw JSON string in result_json. Use Terraform's jsondecode() to parse the results.
  Results are dynamic: they change over time as new billing data is ingested. Every terraform plan re-executes the query.
  The result_json object includes schema (column definitions: name, type, and optional unit, currency, aggregation, and id), rows (data), forecastRows (forecast data), secondaryRows (secondary time range data), cacheHit (whether results were served from cache), and optional details (such as valueAliases).
  Each row contains string, number, or null values corresponding to the schema columns.
---

# doit_report_query (Data Source)

Runs an ad-hoc Cloud Analytics query without persisting a report.

The query is executed with the provided config and results are returned as a JSON string in `result_json`. Use Terraform's `jsondecode()` to parse.

~> **Note:** Query results are dynamic — they change over time as new billing data is ingested. Every `terraform plan` will re-execute the query. Set `file_output` to `pdf`, `png`, `csv`, or `json` to receive a signed `file_output_url`.

The signed URL lasts up to seven days. If rendering fails, `file_output_url` is null while `result_json` remains available; read the data source again to request a new URL. When a file is rendered, the API clears `rows` from `result_json` (the rows are in the file) and `row_count` is null. With `json`, the API also omits `secondaryRows` and `forecastRows` from `result_json`; the file holds the full result. Use `file_output = "json"` (the full result as a file) or `"csv"` (rows only) for results too large to return inline; without it, an oversized result fails with a "too large" error. The download example stores the URL and file contents in Terraform state, so protect that state appropriately.

The `result_json` field contains the full result object including:

- `schema`: Array of column metadata objects (`name`, `type`, and optional `unit`, `currency`, `aggregation`, and `id` for allocation dimensions)
- `rows`: Array of data rows, where each row is an array of cell values (`string`, `number`, or `null`)
- `forecastRows`: Array of forecast data rows (if applicable)
- `secondaryRows`: Array of secondary time range rows (if applicable)
- `cacheHit`: Whether results were served from cache
- `details`: Optional metadata about the result, such as `valueAliases` (display aliases for values that appear in `rows`, keyed by dimension ID and stored value)

## Query Execution and Timeouts

Queries are executed asynchronously: the provider submits the run and polls until it completes. Because no single HTTP request stays open for the duration of the query, the API's 120-second edge timeout does not limit how long a query may take, and the provider's `request_timeout` setting has no practical bearing on it.

The `read` timeout bounds the whole run, from the moment it starts running, and defaults to 5 minutes. Raise it for queries that need longer:

```hcl
timeouts = {
  read = "30m"
}
```

If the `read` timeout is reached — or you interrupt Terraform — the provider cancels the running query before returning the error. See the [Timeouts guide](../guides/timeouts) for details.

The API allows each user at most 3 pending or running report operations and each customer at most 5. The provider runs at most 3 reports of one Terraform run at a time and queues the rest, so a configuration with many report data sources runs them in batches. The `read` timeout starts when a report starts running, not while it waits for its turn. See [Concurrent Reports](../guides/timeouts#concurrent-reports).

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
```

## Querying Attribute attributions

With a DoiT Attribute subscription, `data_source = "attribution"` queries the cost of one Attribute attribution. The query needs at least one `attribution_tier_1`, `attribution_tier_2` or `attribution_tier_3` dimension in `group`, `dimensions` or `filters`, and every tier dimension must use the same `id`: the attribution set ID with `-` replaced by `_`. You can also use `attribution_mapping` in `group` and `filters` (with `id` set to the mapping field name) to group or filter by a field of the customer's Attribute attribution mapping joined on tier 1.

```terraform
data "doit_report_query" "team_costs" {
  config = {
    data_source   = "attribution"
    time_interval = "day"
    time_range = {
      mode            = "last"
      amount          = 30
      unit            = "day"
      include_current = true
    }
    group = [
      {
        id   = replace(var.attribution_set_id, "-", "_")
        type = "attribution_tier_1"
      }
    ]
  }
}
```

~> **Note:** Attribute attributions are unrelated to the deprecated `attribution` and `attribution_group` dimension types, which are the old names of allocation rules and allocations. See the [Attribute attributions guide](../guides/attribute_attributions).

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `config` (Attributes) The report configuration. Same structure as the `config` attribute on the `doit_report` resource. (see [below for nested schema](#nestedatt--config))

### Optional

- `file_output` (String) Optional file format to render from the query result: `pdf`, `png`, `csv`, or `json`. When a file is rendered, the API clears `rows` from `result_json` (the rows are in the file) and `row_count` is null. With `json`, the API also omits `secondaryRows` and `forecastRows` from `result_json`; the file holds the full result. Use `file_output = "json"` (the full result as a file) or `"csv"` (rows only) for results too large to return inline; without it, an oversized result fails with a "too large" error.
- `timeouts` (Attributes) (see [below for nested schema](#nestedatt--timeouts))

### Read-Only

- `cache_hit` (Boolean) If true, results were fetched from the cache.
- `file_output_url` (String, Sensitive) Signed download URL for the requested file. Null if no file was requested or rendering failed. Valid for up to 7 days.
- `result_json` (String) The full query result as a JSON string. Use `jsondecode()` to parse.

Structure of the decoded JSON object:

- `schema`: Array of column definitions: `name` (string), `type` (string: `string`, `float`, `integer`, `timestamp`), and optional fields `unit` (`currency`, `number`, `percent`), `currency` (ISO 4217 code), `aggregation` (`total`, `percent_total`, `percent_col`, `percent_row`, `total_over_total`, `count`), and `id` (present for allocation dimensions).
- `rows`: Array of row arrays `[][string | number | null]` corresponding to the schema columns.
- `forecastRows`: Array of forecast row arrays (if applicable).
- `secondaryRows`: Array of secondary time range row arrays (if applicable).
- `cacheHit`: Boolean indicating if the result was served from cache.
- `details`: Optional metadata about the result, such as `valueAliases` (display aliases for values that appear in `rows`, keyed by dimension ID like `fixed:cloud_provider` and then by stored value).
- `row_count` (Number) The number of data rows in the result. Null when `file_output` was rendered, because the rows are then in the file instead of inline.

<a id="nestedatt--config"></a>
### Nested Schema for `config`

Optional:

- `advanced_analysis` (Attributes) Advanced analysis options. Each can be set independently. (see [below for nested schema](#nestedatt--config--advanced_analysis))
- `aggregation` (String) How to aggregate data values in the report.
Possible values: `total`, `percent_total`, `percent_col`, `percent_row`, `total_over_total`, `count`
- `count` (Attributes) The field to count distinct values of. Only applicable when aggregation is set to "count".
On PATCH, omit to preserve the existing field; send null to remove it.
A PATCH that sets `aggregation` to a value other than "count" without sending `count` removes it. (see [below for nested schema](#nestedatt--config--count))
- `currency` (String) Currency code for monetary values.
Possible values: `USD`, `ILS`, `EUR`, `AUD`, `CAD`, `GBP`, `DKK`, `NOK`, `SEK`, `BRL`, `SGD`, `MXN`, `CHF`, `MYR`, `TWD`, `EGP`, `ZAR`, `JPY`, `IDR`, `AED`, `THB`, `COP`
- `custom_time_range` (Attributes) Required when the time range is set to "custom". On PATCH, omit to preserve the existing range; send null to remove it.
A PATCH that sets `timeRange` to a mode other than "custom" without sending `customTimeRange` removes it.
Sending null while `timeRange.mode` stays "custom" is rejected. (see [below for nested schema](#nestedatt--config--custom_time_range))
- `data_source` (String) Data source of the query.
When omitted, the API resolves the data source to `billing-datahub` if the customer has DataHub metrics configured, otherwise `billing`.
Possible values: `billing`, `bqlens`, `billing-datahub`, `kubernetes-utilization`, `attribution`
`attribution` queries one DoiT Attribute attribution. It needs an Attribute subscription and at least one `attribution_tier_1`, `attribution_tier_2` or `attribution_tier_3` dimension in `group`, `dimensions` or `filters`, all with the same attribution `id`. See the [Attribute attributions guide](../guides/attribute_attributions).
- `dimensions` (Attributes List) See [Dimensions](https://help.doit.com/docs/cloud-analytics/reports/editing-your-cloud-report#dimensions). (see [below for nested schema](#nestedatt--config--dimensions))
- `display_settings` (Attributes) Display settings for the report. (see [below for nested schema](#nestedatt--config--display_settings))
- `display_values` (String) See [View data as (Comparative report)](https://help.doit.com/docs/cloud-analytics/reports/editing-your-cloud-report#view-as).
Possible values: `actuals_only`, `absolute_change`, `percentage_change`, `absolute_and_percentage`
- `exclude_partial_intervals` (Boolean) Whether to [exclude partial intervals](https://help.doit.com/docs/cloud-analytics/reports/editing-your-cloud-report#exclude-partial-intervals). If set to **true** and the time range reaches into the current, in-progress interval, the range ends at the last complete interval of `timeInterval` instead:

- `hour` and `day`: yesterday from 18:00 UTC, or the day before yesterday before 18:00 UTC.
- `week`: the previous Sunday.
- `month`: the last day of the previous month. With `secondaryTimeRange` set, the `day` rule applies.
- `quarter` and `year`: the last day of the previous quarter or year.

The same rule applies to `secondaryTimeRange`. The rule is calendar-based: it does not check whether billing data for the remaining intervals is complete. A time range that starts inside the current interval has no complete interval. Running such a report returns `404` with `no complete interval found`. When `secondaryTimeRange` is set, creating, updating or querying the report returns a `400` validation error instead. For `hour` and `day`, a range from yesterday to today returns no rows before 18:00 UTC. If omitted, the query runs with the option off, and the attribute stays null in the data source's `config`, like the other omitted `config` attributes.
- `filters` (Attributes List) The filters to apply to the report. (see [below for nested schema](#nestedatt--config--filters))
- `forecast_settings` (Attributes) Forecast configuration. On PATCH, omit to preserve existing settings; send null to clear/disable forecasting. (see [below for nested schema](#nestedatt--config--forecast_settings))
- `group` (Attributes List) The rows that appear in the tabular format of the report. See [Group by](https://help.doit.com/docs/cloud-analytics/reports/editing-your-cloud-report#group-by). (see [below for nested schema](#nestedatt--config--group))
- `include_promotional_credits` (Boolean) Whether to include [promotional credits](https://help.doit.com/docs/cloud-analytics/reports/editing-your-cloud-report#promotional-credits).
If set to **true**, the report must use time interval `month`, `quarter`, or `year`.
- `include_subtotals` (Boolean) Whether to include subgroup totals in the report. This option has no impact when reading a report via API.
- `layout` (String) Type of visualization or output format. cumulative_comparison requires daily datetime dimensions (year, month, day), total aggregation, one metric, a secondary time range, and no comparative or forecast.
Possible values: `column_chart`, `stacked_column_chart`, `bar_chart`, `stacked_bar_chart`, `line_chart`, `spline_chart`, `area_chart`, `area_spline_chart`, `stacked_area_chart`, `treemap_chart`, `sankey_chart`, `table`, `table_heatmap`, `table_row_heatmap`, `table_col_heatmap`, `column_and_line_chart`, `trend_board`, `cumulative_comparison`
- `limit_aggregation` (String) Controls how rows excluded by limits are rendered. Applies when any limit type is active
(`metricFilter`, `limitByChange`, or a `group` entry with a `limit`). A report may configure
at most two of those three limit types — not all three. When `displayValues` is not
`actuals_only`, this field must be `none` (or omitted, which defaults to `none`).
Possible values: `none`, `top`, `all`
- `limit_by_change` (Attributes) Limit by change filter; a report may configure at most two of `metricFilter`,
`limitByChange` and rank `group` limits. Without `secondaryTimeRange` the change is
a period-over-period delta between adjacent time buckets. With it, each row's
primary-range total is compared with its secondary-range total, so column dimensions
(`dimensions`, which `timeInterval` fills implicitly when omitted) only add buckets
to those totals, while `group` gives every row its own change. A percentage change
is comparable while both periods hold the same number of buckets; an absolute change
is their plain difference and so scales with the bucket count. A row present in only
one range counts as zero there, so a percentage threshold cannot be met from zero. A
percentage-typed custom metric, or count aggregation, is rejected with
`LIMIT_BY_CHANGE_METRIC_NOT_ADDITIVE_WITH_SECONDARY`.
On PATCH, omit to preserve the existing limit; send null to remove it. (see [below for nested schema](#nestedatt--config--limit_by_change))
- `metric_filter` (Attributes) Metric filter to limit report rows by metric value.
On PATCH, omit to preserve the existing filter; send null to remove it. (see [below for nested schema](#nestedatt--config--metric_filter))
- `metrics` (Attributes List) The list of metrics to apply to the report. Custom metric can be used only once. Maximum number of metrics is 4. (see [below for nested schema](#nestedatt--config--metrics))
- `secondary_time_range` (Attributes) Secondary time range for comparative reports. (see [below for nested schema](#nestedatt--config--secondary_time_range))
- `sort_dimensions` (String) Orders the columns produced by `dimensions`, both in the console and in a rendered
`fileOutput` export. It does not reorder the `rows` of a JSON result.
`a_to_z` orders the columns by the dimension value, which for the `year`/`month`/`day`
dimensions of a time series means chronologically. The default `desc` orders them by the
metric instead, so a monthly report charts its priciest month first rather than in time
order — set `a_to_z` for a time series you intend to export.
A report with a forecast is always charted chronologically and ignores this field, and a
comparative `displayValues` mode requires `a_to_z`.
Possible values: `asc`, `desc`, `a_to_z`
- `sort_groups` (String) Orders the rows produced by `group`, both in the console and in a rendered `fileOutput`
export. `a_to_z` orders them by the dimension value, `asc`/`desc` by the metric. It does
not reorder the `rows` of a JSON result.
Possible values: `asc`, `desc`, `a_to_z`
- `splits` (Attributes List) The splits to use in the report. (see [below for nested schema](#nestedatt--config--splits))
- `time_interval` (String) Time interval for grouping data in the report.
Possible values: `hour`, `day`, `dayCumSum`, `week`, `isoweek`, `month`, `quarter`, `year`, `week_day`
- `time_range` (Attributes) Specify a predefined or custom time range for the report.
For example, to specify a custom time range of "last 2 days", set the mode to `last`, the amount to `2`, and the unit to `day`. If `includeCurrent` is `true`, the range will be yesterday and today; otherwise, the range will be yesterday and the day before yesterday.
If "custom" type is specified, you need to provide a custom time range in the `customTimeRange` field. (see [below for nested schema](#nestedatt--config--time_range))

<a id="nestedatt--config--advanced_analysis"></a>
### Nested Schema for `config.advanced_analysis`

Optional:

- `forecast` (Boolean)
- `not_trending` (Boolean)
- `trending_down` (Boolean)
- `trending_up` (Boolean)


<a id="nestedatt--config--count"></a>
### Nested Schema for `config.count`

Required:

- `id` (String) The field identifier to count distinct values of.
- `type` (String) The metadata field type.
Possible values: `fixed`, `label`, `tag`, `project_label`, `system_label`


<a id="nestedatt--config--custom_time_range"></a>
### Nested Schema for `config.custom_time_range`

Optional:

- `from` (String) The start timestamp of the time range in RFC3339 format.
- `to` (String) The end timestamp of the time range in RFC3339 format.


<a id="nestedatt--config--dimensions"></a>
### Nested Schema for `config.dimensions`

Optional:

- `id` (String) The identifier of the dimension.
- `type` (String) Dimension type. Pair it with `id`; list the valid `id` and `type` pairs of your account with the `doit_dimensions` data source. `allocation_rule` replaces `attribution`; `allocation` replaces `attribution_group`.
Possible values: `datetime`, `fixed`, `optional`, `label`, `tag`, `project_label`, `system_label`, `attribution`, `attribution_group`, `allocation`, `allocation_rule`, `gke`, `gke_label`, `attribution_tier_1`, `attribution_tier_2`, `attribution_tier_3`
The `attribution_tier_1`, `attribution_tier_2` and `attribution_tier_3` types select DoiT Attribute attributions and require `data_source = "attribution"`; their `id` is the attribution set ID with `-` replaced by `_`. `attribution_mapping` is only available in `group` and `filters`. They are unrelated to the deprecated `attribution` type. See the [Attribute attributions guide](../guides/attribute_attributions).


<a id="nestedatt--config--display_settings"></a>
### Nested Schema for `config.display_settings`

Optional:

- `axis_label_font_size` (String) Font size used for axis labels on charts.
Possible values: `auto`, `small`, `medium`, `large`
- `data_label_font_size` (String) Font size used for data labels on charts.
Possible values: `auto`, `small`, `medium`, `large`
- `decimal_precision` (Number) Number of decimal places shown for numeric values.
- `logarithmic_scale` (Boolean) Plot the value axis on a logarithmic scale (the console's
"Logarithmic scale" chart option). Applies to `line_chart`,
`spline_chart`, `bar_chart` and `column_chart`; other layouts
ignore it. Omit on PATCH to leave the stored value unchanged. Has
no effect on query results.
- `number_scale` (String) Scale applied to numeric values when rendering the report.
Possible values: `auto`, `thousands`, `millions`, `billions`, `raw`
- `show_data_labels` (Boolean) Show value labels on chart data points (the console's "Show labels"
chart option). Stacked layouts never draw data labels. `false` is
also returned for reports that never set the option; the console
then picks labels based on the layout and series count. Omit on
PATCH to leave the stored value unchanged. Has no effect on query
results.
- `show_totals_panel` (Boolean) Open the series totals panel beside the chart when the report
loads in the console (the "Show totals panel" chart option).
Applies to line, area, bar and column layouts, stacked or not;
dashboard widgets and exports never show it. Omit on PATCH to leave the stored value
unchanged. Has no effect on query results.
- `theme_id` (String) Identifier of the theme applied to the report. The reserved
sentinel `"default"` is returned on GET when no theme is stored
and clears the stored value on PATCH. Omit the field on PATCH
to leave the stored value unchanged.


<a id="nestedatt--config--filters"></a>
### Nested Schema for `config.filters`

Required:

- `id` (String) Dimension key to filter on. Must pair with `type` and match a dimension returned by `GET /analytics/v1/dimensions` (for example, `service_description` with `type: fixed`). For `allocation_rule`, use `allocation_rule`. For `allocation`, use the allocation group ID. See `DimensionsTypes` for how each `type` uses `id`.
- `type` (String) Dimension type. Pair it with `id`; list the valid `id` and `type` pairs of your account with the `doit_dimensions` data source. `allocation_rule` replaces `attribution`; `allocation` replaces `attribution_group`.
Possible values: `datetime`, `fixed`, `optional`, `label`, `tag`, `project_label`, `system_label`, `attribution`, `attribution_group`, `allocation`, `allocation_rule`, `gke`, `gke_label`, `attribution_tier_1`, `attribution_tier_2`, `attribution_tier_3`, `attribution_mapping`
The `attribution_tier_1`, `attribution_tier_2` and `attribution_tier_3` types select DoiT Attribute attributions and require `data_source = "attribution"`; their `id` is the attribution set ID with `-` replaced by `_`. The `attribution_mapping` type selects a field of the customer's Attribute attribution mapping joined on tier 1 (in `group` and `filters` only, alongside at least one tier dimension); its `id` is the mapping field name. They are unrelated to the deprecated `attribution` type. See the [Attribute attributions guide](../guides/attribute_attributions).

Optional:

- `case_insensitive` (Boolean) If true, string matching is case-insensitive. Effective only for starts_with, ends_with, and contains modes; ignored otherwise.
- `include_null` (Boolean) Include rows where the dimension is null. If includeNull is omitted, behavior defaults to `false`.
- `inverse` (Boolean) Set to `true` to exclude the set values. If inverse is omitted, behavior defaults to `false`.
- `mode` (String) Controls how the dimension’s `values` are matched when the alert query runs. If mode is omitted, behavior defaults to is.
Possible values: `is`, `starts_with`, `ends_with`, `contains`, `regexp`
- `values` (List of String) List of values to include or exclude. Must match exact strings from your billing or DataHub data for the dimension (for example, `Amazon Simple Storage Service` for AWS S3 on `service_description`). For `allocation_rule`, use allocation rule IDs.


<a id="nestedatt--config--forecast_settings"></a>
### Nested Schema for `config.forecast_settings`

Optional:

- `future_custom_date_range` (Attributes) Date range for how far ahead to project predicted costs. Takes precedence over futureTimeIntervals.
The range must resolve to a futureTimeIntervals count within the allowed min/max for the report timeInterval. (see [below for nested schema](#nestedatt--config--forecast_settings--future_custom_date_range))
- `future_time_intervals` (Number) How many future timeInterval periods of predicted costs to project.
Allowed ranges by timeInterval: hour 1-1000, day 1-100, week 1-52, month 1-12, quarter 1-4, year 1-3.
- `historical_custom_date_range` (Attributes) Past date range of billed data the model learns from. Takes precedence over historicalTimeIntervals. (see [below for nested schema](#nestedatt--config--forecast_settings--historical_custom_date_range))
- `historical_time_intervals` (Number) How many past timeInterval periods of data the model learns from.
Allowed ranges by timeInterval: hour 2-1000, day 2-500, week 2-100, month 2-36, quarter 2-12, year 2-6.
- `mode` (String) Forecast granularity mode.
Possible values: `totals`, `grouping`

<a id="nestedatt--config--forecast_settings--future_custom_date_range"></a>
### Nested Schema for `config.forecast_settings.future_custom_date_range`

Optional:

- `from` (String) Start timestamp in RFC3339 format.
- `to` (String) End timestamp in RFC3339 format.


<a id="nestedatt--config--forecast_settings--historical_custom_date_range"></a>
### Nested Schema for `config.forecast_settings.historical_custom_date_range`

Optional:

- `from` (String) Start timestamp in RFC3339 format.
- `to` (String) End timestamp in RFC3339 format.



<a id="nestedatt--config--group"></a>
### Nested Schema for `config.group`

Optional:

- `id` (String) Dimension ID.
- `limit` (Attributes) To limit the number of results based on ranking. See [Limit by rank](https://help.doit.com/docs/cloud-analytics/reports/editing-your-cloud-report#limit-by-topbottom). (see [below for nested schema](#nestedatt--config--group--limit))
- `type` (String) Dimension type. Pair it with `id`; list the valid `id` and `type` pairs of your account with the `doit_dimensions` data source. `allocation_rule` replaces `attribution`; `allocation` replaces `attribution_group`.
Possible values: `datetime`, `fixed`, `optional`, `label`, `tag`, `project_label`, `system_label`, `attribution`, `attribution_group`, `allocation`, `allocation_rule`, `gke`, `gke_label`, `attribution_tier_1`, `attribution_tier_2`, `attribution_tier_3`, `attribution_mapping`
The `attribution_tier_1`, `attribution_tier_2` and `attribution_tier_3` types select DoiT Attribute attributions and require `data_source = "attribution"`; their `id` is the attribution set ID with `-` replaced by `_`. The `attribution_mapping` type selects a field of the customer's Attribute attribution mapping joined on tier 1 (in `group` and `filters` only, alongside at least one tier dimension); its `id` is the mapping field name. They are unrelated to the deprecated `attribution` type. See the [Attribute attributions guide](../guides/attribute_attributions).

<a id="nestedatt--config--group--limit"></a>
### Nested Schema for `config.group.limit`

Required:

- `metric` (Attributes) Metric selector used in reports and filters. (see [below for nested schema](#nestedatt--config--group--limit--metric))

Optional:

- `sort` (String) Sort order for ranking results.
Possible values: `a_to_z`, `asc`, `desc`
- `value` (Number) The number of items to show

<a id="nestedatt--config--group--limit--metric"></a>
### Nested Schema for `config.group.limit.metric`

Required:

- `type` (String) Type of metric to use.
Possible values: `basic`, `custom`, `extended`
- `value` (String) For basic metrics, the value can be one of: ["cost", "usage", "savings"]
If using custom metrics, the value must refer to an existing custom metric ID.




<a id="nestedatt--config--limit_by_change"></a>
### Nested Schema for `config.limit_by_change`

Required:

- `change_type` (String) Possible values: `percentage`, `absolute`
- `include_incomplete_data` (Boolean) When true, keeps rows whose deltas could not be evaluated.
- `metric` (Attributes) The metric the change is measured on. It must also be listed in the report's
`config.metrics`; otherwise the request is rejected with a 400 and nothing is saved. (see [below for nested schema](#nestedatt--config--limit_by_change--metric))
- `operator` (String) Comparison operator for period-over-period deltas: `gt` (Greater Than), `gte`
(Greater Than or Equals), `lt` (Less Than), `lte` (Less Than or Equals), `b`
(Between), `nb` (Not Between).
Possible values: `gt`, `gte`, `lt`, `lte`, `b`, `nb`
- `values` (List of Number) Threshold value(s). Unary operators (`gt`, `gte`, `lt`, `lte`) use one entry; the range
operators (`b`, `nb`) require two ordered entries.

<a id="nestedatt--config--limit_by_change--metric"></a>
### Nested Schema for `config.limit_by_change.metric`

Required:

- `type` (String) Type of metric to use.
Possible values: `basic`, `custom`, `extended`
- `value` (String) For basic metrics, the value can be one of: ["cost", "usage", "savings"]
If using custom metrics, the value must refer to an existing custom metric ID.



<a id="nestedatt--config--metric_filter"></a>
### Nested Schema for `config.metric_filter`

Required:

- `metric` (Attributes) Metric selector used in reports and filters. (see [below for nested schema](#nestedatt--config--metric_filter--metric))
- `operator` (String) Comparison operator for filtering metric values: `gt` (Greater Than), `lt` (Less
Than), `lte` (Less Than or Equals), `gte` (Greater Than or Equals), `b` (Between),
`nb` (Not Between), `e` (Equals), `ne` (Not Equals).
Possible values: `gt`, `lt`, `lte`, `gte`, `b`, `nb`, `e`, `ne`
- `values` (List of Number)

Optional:

- `operand` (String) Whether the threshold applies to each value (default) or the series total.
Same field as the DoiT Console metric filter `operand` (`OperandSingleValue` /
`OperandSeriesTotal`). On input, omitted defaults to `single_value`. GET responses
echo the effective value (`single_value` or `series_total`).
Possible values: `single_value`, `series_total`

<a id="nestedatt--config--metric_filter--metric"></a>
### Nested Schema for `config.metric_filter.metric`

Required:

- `type` (String) Type of metric to use.
Possible values: `basic`, `custom`, `extended`
- `value` (String) For basic metrics, the value can be one of: ["cost", "usage", "savings"]
If using custom metrics, the value must refer to an existing custom metric ID.



<a id="nestedatt--config--metrics"></a>
### Nested Schema for `config.metrics`

Required:

- `type` (String) Type of metric to use.
Possible values: `basic`, `custom`, `extended`
- `value` (String) For basic metrics, the value can be one of: ["cost", "usage", "savings"]
If using custom metrics, the value must refer to an existing custom metric ID.


<a id="nestedatt--config--secondary_time_range"></a>
### Nested Schema for `config.secondary_time_range`

Optional:

- `amount` (Number) Number of periods to shift back.
- `custom_time_range` (Attributes) Custom date range for the secondary time range. (see [below for nested schema](#nestedatt--config--secondary_time_range--custom_time_range))
- `include_current` (Boolean) Whether to align to complete previous periods (full year/quarter/month) vs shifting dates by amount.

    When `true`, selects complete periods (e.g., full previous year Jan 1-Dec 31, not up to today).
    When `false`, shifts dates by amount, which may result in partial periods extending to today.
- `unit` (String) Time interval unit for shifting.
Possible values: `day`, `month`, `quarter`, `year`

<a id="nestedatt--config--secondary_time_range--custom_time_range"></a>
### Nested Schema for `config.secondary_time_range.custom_time_range`

Optional:

- `from` (String) Start date.
- `to` (String) End date.



<a id="nestedatt--config--splits"></a>
### Nested Schema for `config.splits`

Optional:

- `id` (String) ID of the field to split.
- `include_origin` (Boolean) Indicate whether to include the origin.
- `mode` (String) Possible values: `even`, `custom`, `proportional`
- `origin` (Attributes) Origin info for cost splitting. (see [below for nested schema](#nestedatt--config--splits--origin))
- `targets` (Attributes List) Targets for the split. (see [below for nested schema](#nestedatt--config--splits--targets))
- `type` (String) Type of the split.
Possible values: `datetime`, `fixed`, `optional`, `label`, `tag`, `project_label`, `system_label`, `attribution`, `attribution_group`, `allocation_rule`, `allocation`, `gke`, `gke_label`

<a id="nestedatt--config--splits--origin"></a>
### Nested Schema for `config.splits.origin`

Optional:

- `id` (String) ID of the origin.
- `type` (String) Type of the origin.
Possible values: `datetime`, `fixed`, `optional`, `label`, `tag`, `project_label`, `system_label`, `attribution`, `attribution_group`, `allocation_rule`, `allocation`, `gke`, `gke_label`, `unallocated`


<a id="nestedatt--config--splits--targets"></a>
### Nested Schema for `config.splits.targets`

Optional:

- `id` (String) ID of the target.
- `type` (String) Type of the target.
If split type is "allocation" (or "attribution_group"), then target type must be "allocation_rule" (or "attribution").
Otherwise split types and target types must be the same.
Possible values: `datetime`, `fixed`, `optional`, `label`, `tag`, `project_label`, `system_label`, `attribution`, `attribution_group`, `allocation_rule`, `allocation`, `gke`, `gke_label`
- `value` (Number) Percent of the target, represented in float format. E.g. 30% is 0.3. Required only if the Split Mode is custom.



<a id="nestedatt--config--time_range"></a>
### Nested Schema for `config.time_range`

Optional:

- `amount` (Number) Number of time units to include in the time range.
- `include_current` (Boolean) Whether to include the current time period.
- `mode` (String) Time range mode (last N periods, current period, or custom).
Possible values: `last`, `current`, `custom`
- `unit` (String) Time unit for the time range.
Possible values: `day`, `week`, `month`, `quarter`, `year`



<a id="nestedatt--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
