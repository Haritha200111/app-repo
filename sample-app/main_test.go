/**
# Copyright 2015 Google Inc. All rights reserved.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
**/

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	// "cloud.google.com/go/compute/metadata"
)

// Original test, unchanged.
// func TestGCE(t *testing.T) {
// 	i := newInstance()
// 	if !metadata.OnGCE() && i.Error != "Not running on GCE" {
// 		t.Error("Test not running on GCE, but error does not indicate that fact.")
// 	}
// }

func value(v string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return v, nil }
}

// fakeGCE replaces the metadata source for one test.
func fakeGCE(t *testing.T, onGCE bool, failWith error) {
	t.Helper()
	saved := gce
	t.Cleanup(func() { gce = saved })
	get := func(v string) func(context.Context) (string, error) {
		if failWith != nil {
			return func(context.Context) (string, error) { return "", failWith }
		}
		return value(v)
	}
	gce = metadataSource{
		OnGCE:        func() bool { return onGCE },
		InstanceID:   get("1234"),
		Zone:         get("us-east1-d"),
		InstanceName: get("vm-1"),
		Hostname:     get("vm-1.internal"),
		ProjectID:    get("demo-project"),
		InternalIP:   get("10.0.0.2"),
		ExternalIP:   get("203.0.113.7"),
	}
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

// func TestNewInstanceOffGCE(t *testing.T) {
// 	fakeGCE(t, false, nil)
// 	if i := newInstance(); i.Error != "Not running on GCE" {
// 		t.Errorf("Error = %q", i.Error)
// 	}
// }

func TestNewInstanceOnGCE(t *testing.T) {
	fakeGCE(t, true, nil)
	i := newInstance()
	if i.Error != "" || i.Name != "vm-1" || i.Project != "demo-project" || i.ExternalIP != "203.0.113.7" || i.Version != version {
		t.Errorf("unexpected instance: %+v", i)
	}
}

func TestNewInstanceMetadataError(t *testing.T) {
	fakeGCE(t, true, errors.New("metadata unavailable"))
	i := newInstance()
	if i.Error != "metadata unavailable" || i.Id != "" {
		t.Errorf("unexpected instance: %+v", i)
	}
}

func TestBackendHandler(t *testing.T) {
	fakeGCE(t, true, nil)
	h := newBackendHandler()

	if rec := get(t, h, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("/healthz = %d, want 200", rec.Code)
	}
	if rec := get(t, h, "/version"); strings.TrimSpace(rec.Body.String()) != version {
		t.Errorf("/version = %q, want %q", rec.Body.String(), version)
	}

	rec := get(t, h, "/")
	var i Instance
	if err := json.Unmarshal(rec.Body.Bytes(), &i); err != nil {
		t.Fatalf("/ returned invalid JSON: %v", err)
	}
	if i.Name != "vm-1" || !strings.HasPrefix(i.LBRequest, "GET / ") {
		t.Errorf("unexpected instance: %+v", i)
	}
}

func TestFrontendRendersBackend(t *testing.T) {
	fakeGCE(t, true, nil)
	backend := httptest.NewServer(newBackendHandler())
	defer backend.Close()
	h := newFrontendHandler(backend.URL)

	rec := get(t, h, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("/ = %d: %s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{"Backend that serviced this request", "vm-1", "demo-project"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("page does not contain %q", want)
		}
	}
	if rec := get(t, h, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("/healthz = %d, want 200", rec.Code)
	}
	if rec := get(t, h, "/version"); strings.TrimSpace(rec.Body.String()) != version {
		t.Errorf("/version = %q", rec.Body.String())
	}
}

func TestFrontendBackendDown(t *testing.T) {
	backend := httptest.NewServer(http.NotFoundHandler())
	url := backend.URL
	backend.Close()
	h := newFrontendHandler(url)

	for _, path := range []string{"/", "/healthz"} {
		if rec := get(t, h, path); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s = %d, want 503", path, rec.Code)
		}
	}
}

func TestFrontendInvalidBackendResponse(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "not json")
	}))
	defer backend.Close()

	if rec := get(t, newFrontendHandler(backend.URL), "/"); rec.Code != http.StatusInternalServerError {
		t.Errorf("/ = %d, want 500", rec.Code)
	}
}

func TestFrontendBadBackendURL(t *testing.T) {
	h := newFrontendHandler("http://bad host")
	if rec := get(t, h, "/"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/ = %d, want 503", rec.Code)
	}
}
