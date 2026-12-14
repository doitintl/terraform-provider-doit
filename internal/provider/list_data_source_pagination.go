package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// listRowCountKind is what a list endpoint's rowCount counts. The spec's
// wording is not reliable for this, so the kind of each endpoint is measured
// against the API: one request with a small maxResults compared with a full
// crawl.
type listRowCountKind int

const (
	// listRowCountTotal: rowCount is the number of items across all pages, the
	// same on every page. row_count is that total in every mode.
	listRowCountTotal listRowCountKind = iota
	// listRowCountPage: rowCount is the number of items in the response.
	// row_count is the number of items the read returned.
	listRowCountPage
	// listRowCountTotalUnlessPaged: rowCount is the total, but the API sends it
	// only when a single request saw every item. row_count is null when a
	// single page does not hold every item.
	listRowCountTotalUnlessPaged
)

// listRowCount returns the count the API reported, or fetched when it reported
// none. In auto-pagination mode, apiCount comes from the first page and fetched
// is the number of items read over all pages, so it is computed after the loop.
func listRowCount[T ~int | ~int64](apiCount *T, fetched int) types.Int64 {
	if apiCount != nil {
		return types.Int64Value(int64(*apiCount))
	}
	return types.Int64Value(int64(fetched))
}

// setListPaginationDescriptions replaces the generated descriptions of
// max_results, page_token and row_count, which describe the API's paging, with
// what the data source does. See the Pagination Guide for the contract.
// pageTokenNote, if not empty, is appended to the page_token description for
// what only this endpoint's tokens do, such as expiring. The max_results
// description ends with what its validators enforce, such as its range.
func setListPaginationDescriptions(ctx context.Context, s *schema.Schema, kind listRowCountKind, pageTokenNote string) diag.Diagnostics {
	return setPaginationDescriptions(ctx, s, kind, false, pageTokenNote)
}

// setSinglePageListPaginationDescriptions is setListPaginationDescriptions for a
// data source that reads a single page even when max_results is omitted.
func setSinglePageListPaginationDescriptions(ctx context.Context, s *schema.Schema, kind listRowCountKind, pageTokenNote string) diag.Diagnostics {
	return setPaginationDescriptions(ctx, s, kind, true, pageTokenNote)
}

func setPaginationDescriptions(ctx context.Context, s *schema.Schema, kind listRowCountKind, singlePageOnly bool, pageTokenNote string) diag.Diagnostics {
	var diags diag.Diagnostics

	maxResults, okMaxResults := s.Attributes["max_results"].(schema.Int64Attribute)
	pageToken, okPageToken := s.Attributes["page_token"].(schema.StringAttribute)
	rowCount, okRowCount := s.Attributes["row_count"].(schema.Int64Attribute)
	if !okMaxResults || !okPageToken || !okRowCount {
		diags.AddError("Unexpected Schema", "Expected max_results and row_count to be number attributes and page_token to be a string attribute.")
		return diags
	}

	if singlePageOnly {
		maxResults.Description = "The maximum number of items to return. " +
			"A single page is read whether or not it is set; without it, the API's default page size applies."
		pageToken.Description = "Token of the page to read. " +
			"After the read, `page_token` holds the token of the next page, which is null after the last page."
	} else {
		maxResults.Description = "The maximum number of items to return. " +
			"Setting it reads a single page and returns the `page_token` of the next one; omit it to fetch every page."
		pageToken.Description = "Token of the page to start at. " +
			"With `max_results` set, a single page is read and `page_token` then holds the token of the next page, which is null after the last page. " +
			"Without `max_results`, every page from this token on is fetched and `page_token` is null after the read."
	}
	// The generated description was the only place that stated the range, and
	// the validators are what the provider enforces.
	for _, v := range maxResults.Validators {
		if d := v.Description(ctx); d != "" {
			maxResults.Description += " " + strings.ToUpper(d[:1]) + d[1:] + "."
		}
	}
	if pageTokenNote != "" {
		pageToken.Description += " " + pageTokenNote
	}
	maxResults.MarkdownDescription = maxResults.Description
	s.Attributes["max_results"] = maxResults
	pageToken.MarkdownDescription = pageToken.Description
	s.Attributes["page_token"] = pageToken

	switch kind {
	case listRowCountTotal:
		rowCount.Description = "The number of items across all pages, as reported by the API. " +
			"It is the same whatever `max_results` and `page_token` are, so with either set it can be larger than the number of items returned. " +
			"If the API reports no count, `row_count` is the number of items this read returned instead."
	case listRowCountPage:
		rowCount.Description = "The number of items this read returned: " +
			"with `max_results` set, the items of that page; without it, the items of every page fetched."
		if singlePageOnly {
			rowCount.Description = "The number of items this read returned, which is the items of one page."
		}
	case listRowCountTotalUnlessPaged:
		rowCount.Description = "The number of items across all pages. " +
			"With `max_results` set, it is known only when the page holds every item, and null otherwise. " +
			"Without `max_results`, it is the number of items fetched, which counts only the items from `page_token` on when a `page_token` is set."
	}
	rowCount.MarkdownDescription = rowCount.Description
	s.Attributes["row_count"] = rowCount

	return diags
}

// listPaginationResult holds the items and updated pagination attributes
// produced by paginateList.
type listPaginationResult[Item any] struct {
	items      []Item
	rowCount   types.Int64
	pageToken  types.String
	maxResults types.Int64
}

// paginateList runs the provider's smart-pagination flow for a list data source.
//
// When maxResults is set (non-null), it calls fetch once starting at pageToken
// (if set), returns that page's items, preserves the next page's token (or null
// when absent or empty), and keeps maxResults as configured.
//
// When maxResults is omitted (null), it calls fetch repeatedly starting at
// pageToken (if set) until the response has an absent or empty pageToken —
// continuing past empty intermediate pages — accumulates all items, and
// normalizes pageToken and maxResults to null.
//
// Row count semantics follow kind:
//   - listRowCountTotal: API rowCount from the first page, falling back to len(items).
//   - listRowCountPage: API rowCount in single-page mode (falling back to len(items)),
//     or len(items) across all fetched pages in auto-pagination mode.
//   - listRowCountTotalUnlessPaged: API rowCount in single-page mode (or null when
//     omitted), or len(items) across all fetched pages in auto-pagination mode.
//
// Callers must populate any endpoint-specific query parameters — including
// params.MaxResults (and any auto-mode page size override, such as 500) — before
// calling paginateList; paginateList supplies only the pageToken argument for
// each request.
func paginateList[Item any, Count ~int | ~int64](
	maxResults types.Int64,
	pageToken types.String,
	kind listRowCountKind,
	fetch func(pageToken *string) (items []Item, nextPageToken *string, rowCount *Count, ok bool),
) (listPaginationResult[Item], bool) {
	var token *string
	if !pageToken.IsNull() {
		token = new(pageToken.ValueString())
	}

	if !maxResults.IsNull() {
		items, nextToken, apiRowCount, ok := fetch(token)
		if !ok {
			return listPaginationResult[Item]{}, false
		}

		res := listPaginationResult[Item]{
			items:      items,
			maxResults: maxResults,
			pageToken:  types.StringNull(),
		}
		if nextToken != nil && *nextToken != "" {
			res.pageToken = types.StringValue(*nextToken)
		}

		switch kind {
		case listRowCountTotalUnlessPaged:
			if apiRowCount != nil {
				res.rowCount = types.Int64Value(int64(*apiRowCount))
			} else {
				res.rowCount = types.Int64Null()
			}
		case listRowCountTotal, listRowCountPage:
			res.rowCount = listRowCount(apiRowCount, len(items))
		}
		return res, true
	}

	var items []Item
	var firstRowCount *Count
	for first := true; ; first = false {
		pageItems, nextToken, apiRowCount, ok := fetch(token)
		if !ok {
			return listPaginationResult[Item]{}, false
		}
		if first && apiRowCount != nil {
			firstRowCount = new(*apiRowCount)
		}
		items = append(items, pageItems...)
		if nextToken == nil || *nextToken == "" {
			break
		}
		token = nextToken
	}

	res := listPaginationResult[Item]{
		items:      items,
		pageToken:  types.StringNull(),
		maxResults: types.Int64Null(),
	}
	switch kind {
	case listRowCountTotal:
		res.rowCount = listRowCount(firstRowCount, len(items))
	case listRowCountPage, listRowCountTotalUnlessPaged:
		res.rowCount = types.Int64Value(int64(len(items)))
	}
	return res, true
}

// paginationTokenProblemHint explains a v2 Problem Details refusal caused by
// an invalid or expired page_token. It returns "" when the error is not one.
func paginationTokenProblemHint(err error) string {
	problem, ok := problemFromError(err)
	if !ok {
		return ""
	}
	switch problem.Code {
	case problemCodePaginationTokenInvalid, problemCodePaginationTokenExpired:
		return "\nThe page_token may be invalid or expired."
	}
	return ""
}
