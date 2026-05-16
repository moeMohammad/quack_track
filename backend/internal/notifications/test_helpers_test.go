package notifications

import "testing"

func assertHTTPError(t *testing.T, err error, status int, message string) {
	t.Helper()
	httpErr, ok := err.(HTTPError)
	if !ok {
		t.Fatalf("error = %T %[1]v, want notifications.HTTPError", err)
	}
	if httpErr.Status != status || httpErr.Message != message {
		t.Fatalf("HTTPError = (%d, %q), want (%d, %q)", httpErr.Status, httpErr.Message, status, message)
	}
}
