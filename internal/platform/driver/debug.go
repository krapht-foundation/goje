package driver

import "net/url"

// DebugRequested reports whether a page's query string, such as "?debug=1&room=a", asks for the
// debug hook: the parameter debug with the value 1. Any other value, and a query that does not
// parse, leave the hook off, so a page without the parameter behaves exactly as before.
func DebugRequested(search string) bool {
	q, err := url.ParseQuery(search[min(len(search), 1):]) // Drop the leading "?".
	return err == nil && q.Get("debug") == "1"
}
