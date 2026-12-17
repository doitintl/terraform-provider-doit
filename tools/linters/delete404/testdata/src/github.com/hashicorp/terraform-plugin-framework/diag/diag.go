package diag

type Diagnostics []string

func NewErrorDiagnostic(summary, detail string) string { return detail }
func (Diagnostics) AddError(summary, detail string)    {}
