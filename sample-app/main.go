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
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"time"

	"cloud.google.com/go/compute/metadata"
)

type Instance struct {
	Id         string
	Name       string
	Version    string
	Hostname   string
	Zone       string
	Project    string
	InternalIP string
	ExternalIP string
	LBRequest  string
	ClientIP   string
	Error      string
}

// version is a variable (not a constant) so the CI pipeline can stamp the
// image tag into the binary: go build -ldflags "-X main.version=<tag>".
var version = "1.0.0"

// metadataSource wraps the GCE metadata calls so unit tests can replace them.
type metadataSource struct {
	OnGCE        func() bool
	InstanceID   func(context.Context) (string, error)
	Zone         func(context.Context) (string, error)
	InstanceName func(context.Context) (string, error)
	Hostname     func(context.Context) (string, error)
	ProjectID    func(context.Context) (string, error)
	InternalIP   func(context.Context) (string, error)
	ExternalIP   func(context.Context) (string, error)
}

var gce = metadataSource{
	OnGCE:        metadata.OnGCE,
	InstanceID:   metadata.InstanceIDWithContext,
	Zone:         metadata.ZoneWithContext,
	InstanceName: metadata.InstanceNameWithContext,
	Hostname:     metadata.HostnameWithContext,
	ProjectID:    metadata.ProjectIDWithContext,
	InternalIP:   metadata.InternalIPWithContext,
	ExternalIP:   metadata.ExternalIPWithContext,
}

func main() {
	showversion := flag.Bool("version", false, "display version")
	frontend := flag.Bool("frontend", false, "run in frontend mode")
	port := flag.Int("port", 8080, "port to bind")
	backend := flag.String("backend-service", "http://127.0.0.1:8081", "hostname of backend server")
	flag.Parse()

	if *showversion {
		fmt.Printf("Version %s\n", version)
		return
	}

	var handler http.Handler
	if *frontend {
		log.Println("Operating in frontend mode...")
		handler = newFrontendHandler(*backend)
	} else {
		log.Println("Operating in backend mode...")
		handler = newBackendHandler()
	}

	// http.Server with timeouts instead of bare http.ListenAndServe (gosec G114).
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%v", *port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Fatal(srv.ListenAndServe())
}

func versionHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "%s\n", version)
}

// newBackendHandler returns the backend routes (previously registered inside
// backendMode on the global mux, which made them impossible to unit test).
func newBackendHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/version", versionHandler)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		i := newInstance()
		raw, _ := httputil.DumpRequest(r, true)
		i.LBRequest = string(raw)
		resp, _ := json.Marshal(i)
		fmt.Fprintf(w, "%s", resp)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

// newFrontendHandler returns the frontend routes.
func newFrontendHandler(backendURL string) http.Handler {
	tpl := template.Must(template.New("out").Parse(html))
	client := &http.Client{Timeout: 5 * time.Second}

	// Build a new request for every call: the original shared one *http.Request
	// between concurrent handlers, which net/http does not allow.
	callBackend := func(r *http.Request) (*http.Response, error) {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, backendURL, nil)
		if err != nil {
			return nil, err
		}
		return client.Do(req)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/version", versionHandler)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		i := &Instance{}
		resp, err := callBackend(r)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintf(w, "Error: %s\n", err.Error())
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, "Error: %s\n", err.Error())
			return
		}
		err = json.Unmarshal(body, i)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, "Error: %s\n", err.Error())
			return
		}
		if err := tpl.Execute(w, i); err != nil {
			log.Printf("render template: %v", err)
		}
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		resp, err := callBackend(r)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintf(w, "Backend could not be connected to: %s", err.Error())
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

type assigner struct {
	err error
}

func (a *assigner) assign(ctx context.Context, getVal func(context.Context) (string, error)) string {
	if a.err != nil {
		return ""
	}
	s, err := getVal(ctx)
	if err != nil {
		a.err = err
	}
	return s
}

func newInstance() *Instance {
	var i = new(Instance)
	if !gce.OnGCE() {
		i.Error = "Not running on GCE "
		return i
	}

	ctx := context.Background()
	a := &assigner{}
	i.Id = a.assign(ctx, gce.InstanceID)
	i.Zone = a.assign(ctx, gce.Zone)
	i.Name = a.assign(ctx, gce.InstanceName)
	i.Hostname = a.assign(ctx, gce.Hostname)
	i.Project = a.assign(ctx, gce.ProjectID)
	i.InternalIP = a.assign(ctx, gce.InternalIP)
	i.ExternalIP = a.assign(ctx, gce.ExternalIP)
	i.Version = version

	if a.err != nil {
		i.Error = a.err.Error()
	}
	return i
}
