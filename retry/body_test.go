package retry

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRetryRequestBody(t *testing.T) {
	for _, tc := range []struct {
		name     string
		attempts int
		wantErr  error
	}{
		{"replayable", 2, nil},
		{"stream", 1, nil},
		{"reopen error", 1, errors.New("cannot reopen")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest("PUT", "http://example/test", strings.NewReader("payload"))
			if err != nil {
				t.Fatal(err)
			}
			original := req.Body
			if tc.name == "stream" {
				req.GetBody = nil
			} else if tc.wantErr != nil {
				req.GetBody = func() (io.ReadCloser, error) { return nil, tc.wantErr }
			}

			attempts := 0
			tr := Transport{
				Retry: Over(500),
				Next: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					attempts++
					defer r.Body.Close()
					body, err := io.ReadAll(r.Body)
					if err != nil || string(body) != "payload" {
						t.Errorf("attempt %d read %q, err %v", attempts, body, err)
					}
					code := 200
					if attempts == 1 {
						code = 503
					}
					return &http.Response{StatusCode: code, Body: http.NoBody}, nil
				}),
			}
			resp, err := tr.RoundTrip(req)
			if err != tc.wantErr || attempts != tc.attempts {
				t.Fatalf("got %d attempts, err %v, want %d, %v", attempts, err, tc.attempts, tc.wantErr)
			}
			if tc.name == "stream" && (resp == nil || resp.StatusCode != 503) {
				t.Errorf("expected the original response, got %v", resp)
			}
			if req.Body != original {
				t.Error("replaced caller's request body")
			}
		})
	}
}
