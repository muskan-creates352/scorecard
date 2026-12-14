// Copyright 2021 OpenSSF Scorecard Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package clients

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

type ciiRoundTripperFunc func(*http.Request) (*http.Response, error)

func (roundTripper ciiRoundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return roundTripper(req)
}

type ciiTrackingBody struct {
	closed bool
}

func (body *ciiTrackingBody) Read([]byte) (int, error) {
	return 0, io.EOF
}

func (body *ciiTrackingBody) Close() error {
	body.closed = true
	return nil
}

func TestExpBackoffTransportClosesResponseAndHonorsContext(t *testing.T) {
	t.Parallel()

	body := &ciiTrackingBody{}
	attempts := 0
	transport := expBackoffTransport{
		numRetries: 3,
		innerTransport: ciiRoundTripperFunc(func(*http.Request) (*http.Response, error) {
			attempts++
			return &http.Response{StatusCode: http.StatusTooManyRequests, Body: body}, nil
		}),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	resp, err := transport.RoundTrip(req)
	if resp != nil {
		t.Fatalf("expected no response after context cancellation, got %v", resp.Status)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context deadline error, got %v", err)
	}
	if !body.closed {
		t.Fatal("rate-limited response body was not closed")
	}
	if attempts != 1 {
		t.Fatalf("expected one attempt before cancellation, got %d", attempts)
	}
	if elapsed := time.Since(start); elapsed >= 500*time.Millisecond {
		t.Fatalf("backoff did not stop promptly after the deadline: %s", elapsed)
	}
}
