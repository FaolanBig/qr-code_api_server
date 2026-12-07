package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthcheckURL(t *testing.T) {
	tests := []struct {
		address string
		want    string
	}{
		{address: "", want: "http://127.0.0.1:8080/healthz"},
		{address: "8080", want: "http://127.0.0.1:8080/healthz"},
		{address: ":8080", want: "http://127.0.0.1:8080/healthz"},
		{address: "0.0.0.0:8081", want: "http://127.0.0.1:8081/healthz"},
		{address: "127.0.0.1:8082", want: "http://127.0.0.1:8082/healthz"},
	}

	for _, test := range tests {
		t.Run(test.address, func(t *testing.T) {
			got, err := healthcheckURL(test.address)
			if err != nil {
				t.Fatalf("healthcheckURL() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("healthcheckURL() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestRunHealthcheck(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	defer listener.Close()

	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/healthz" {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusOK)
		}),
	}
	go server.Serve(listener)
	defer server.Close()

	address := listener.Addr().String()
	if err := runHealthcheck(address); err != nil {
		t.Fatalf("runHealthcheck() error = %v", err)
	}
}

func TestRunHealthcheckRejectsNonOKStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatalf("net.SplitHostPort() error = %v", err)
	}
	err = runHealthcheck(fmt.Sprintf("127.0.0.1:%s", port))
	if err == nil {
		t.Fatal("runHealthcheck() expected an error")
	}
}
