package identity

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSONMediaType(t *testing.T) {
	for mediaType, valid := range map[string]bool{
		"application/json":                true,
		"Application/JSON; charset=utf-8": true,
		"application/jsonp":               false,
		"text/plain":                      false,
	} {
		req := httptest.NewRequest("POST", "/", strings.NewReader("{}"))
		req.Header.Set("Content-Type", mediaType)
		var value map[string]any
		if err := Decode(httptest.NewRecorder(), req, &value); (err == nil) != valid {
			t.Errorf("Decode with %q returned %v", mediaType, err)
		}
	}
}
