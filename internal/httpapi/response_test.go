package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestParsePagination(t *testing.T) {
	tests := []struct {
		query string
		want  pagination
		fail  bool
	}{
		{query: "", want: pagination{Limit: 20}},
		{query: "limit=50&offset=100", want: pagination{Limit: 50, Offset: 100}},
		{query: "limit=0", fail: true},
		{query: "limit=101", fail: true},
		{query: "offset=-1", fail: true},
		{query: "offset=100001", fail: true},
	}
	for _, test := range tests {
		t.Run(test.query, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/?"+test.query, nil)
			got, err := parsePagination(request)
			if test.fail {
				if err == nil {
					t.Fatal("expected invalid pagination to fail")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("pagination = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestTextLengthCountsUnicodeCharacters(t *testing.T) {
	if !withinLength("éé", 2, 2) {
		t.Fatal("two Unicode characters should satisfy a two-character limit")
	}
	if atMostLength("éé", 1) {
		t.Fatal("two Unicode characters should exceed a one-character limit")
	}
}

func TestProtectedRouteRejectsInvalidBearerToken(t *testing.T) {
	handler := New(nil, []byte("a-test-secret-long-enough-for-the-test"))
	request := httptest.NewRequest("POST", "/v1/teams", nil)
	request.Header.Set("Authorization", "Bearer invalid")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != 401 {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}
