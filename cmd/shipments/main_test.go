package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvalidRoute(t *testing.T) {
	for _, body := range []string{`{"origin":"Москва"}`, `{"origin":" ","destination":"Стамбул"}`, `null`, `{}{}`} {
		w := httptest.NewRecorder()
		handlers(nil).ServeHTTP(w, httptest.NewRequest("POST", "/api/shipments", strings.NewReader(body)))
		if w.Code != 400 {
			t.Errorf("%s: got %d", body, w.Code)
		}
	}
}
