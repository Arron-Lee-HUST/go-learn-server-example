package testinglab

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDivideHandler(t *testing.T) {
	handler := NewDivideHandler(Calculator{})
	tests := []struct {
		name       string
		target     string
		wantStatus int
		wantBody   string
	}{
		{name: "success", target: "/divide?a=10&b=2", wantStatus: http.StatusOK, wantBody: "`result`:5"},
		{name: "invalid query", target: "/divide?a=x&b=2", wantStatus: http.StatusBadRequest},
		{name: "zero divisor", target: "/divide?a=1&b=0", wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%q", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantBody != "" && !contains(rec.Body.String(), tt.wantBody) {
				t.Fatalf("body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}
			if tt.wantStatus == http.StatusOK {
				var body struct { Result int `json:"result"` }
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if body.Result != 5 {
					t.Fatalf("result = %d, want 5", body.Result)
				}
			}
		})
	}
}

func contains(value, fragment string) bool {
	for i := 0; i+len(fragment) <= len(value); i++ {
		if value[i:i+len(fragment)] == fragment { return true }
	}
	return false
}
