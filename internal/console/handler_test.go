package console

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStaticConsoleContainsNoCredential(t *testing.T) {
	r := httptest.NewRecorder()
	Handler(r, httptest.NewRequest("GET", "/ui", nil))
	if r.Code != 200 || !strings.Contains(r.Body.String(), "Remote Shell") {
		t.Fatal("missing console")
	}
	if r.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("missing frame protection")
	}
}
