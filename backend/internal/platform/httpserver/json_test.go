package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadJSON(t *testing.T) {
	const object = `{"name":"area"}`
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"object", object, false},
		{"empty", "", true},
		{"null", "null", true},
		{"array", "[]", true},
		{"malformed", `{"name":`, true},
		{"unknown field", `{"extra":true}`, true},
		{"wrong casing", `{"Name":"area"}`, true},
		{"duplicate field", `{"name":"area","name":"other"}`, true},
		{"wrong type", `{"name":42}`, true},
		{"second object", object + " {}", true},
		{"trailing garbage", object + " x", true},
		{"at limit", object + strings.Repeat(" ", maxJSONBody-len(object)), false},
		{"over limit", object + strings.Repeat(" ", maxJSONBody-len(object)+1), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tt.body))
			var got struct {
				Name string `json:"name"`
			}
			err := ReadJSON(httptest.NewRecorder(), r, &got)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ReadJSON() error = %v, want error = %t", err, tt.wantErr)
			}
			if err == nil && got.Name != "area" {
				t.Errorf("name = %q, want area", got.Name)
			}
		})
	}
}

func TestReadJSONLimit(t *testing.T) {
	const object = `{"name":"area"}`
	const limit = 2 * maxJSONBody
	for _, tt := range []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"above the default", object + strings.Repeat(" ", maxJSONBody), false},
		{"at limit", object + strings.Repeat(" ", limit-len(object)), false},
		{"over limit", object + strings.Repeat(" ", limit-len(object)+1), true},
		{"unknown field", `{"extra":true}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tt.body))
			var got struct {
				Name string `json:"name"`
			}
			err := ReadJSONLimit(httptest.NewRecorder(), r, &got, limit)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ReadJSONLimit() error = %v, want error = %t", err, tt.wantErr)
			}
		})
	}
}
