package provider

import (
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_widget"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Widget detail and list responses share identity fields but have different payloads.
func mapWidgetIdentity(data *datasource_widget.WidgetModel, id, alias string, kind models.WidgetKind, widgetType string) {
	data.Id = types.StringValue(id)
	data.Alias = types.StringValue(alias)
	data.Kind = types.StringValue(string(kind))
	data.Type = types.StringValue(widgetType)
}
