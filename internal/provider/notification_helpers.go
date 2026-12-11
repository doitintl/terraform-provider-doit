package provider

import "strings"

// preserveCustomerNotificationEmail returns the prior email at index when it
// equals the API's email ignoring case and surrounding whitespace.
func preserveCustomerNotificationEmail(prior []string, index int, apiEmail string) string {
	if index < len(prior) && strings.EqualFold(strings.TrimSpace(prior[index]), apiEmail) {
		return prior[index]
	}
	return apiEmail
}
