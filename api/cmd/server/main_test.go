package main

import (
	"net/http"
	"testing"
	"time"
)

func TestNewHTTPServerAppliesResourceLimits(t *testing.T) {
	handler := http.NewServeMux()
	server := newHTTPServer("127.0.0.1:8080", handler)

	if server.Addr != "127.0.0.1:8080" || server.Handler != handler {
		t.Fatal("server address or handler changed")
	}
	if server.ReadHeaderTimeout != 5*time.Second {
		t.Fatalf("ReadHeaderTimeout = %s", server.ReadHeaderTimeout)
	}
	if server.ReadTimeout != 2*time.Minute {
		t.Fatalf("ReadTimeout = %s", server.ReadTimeout)
	}
	if server.WriteTimeout != 3*time.Minute {
		t.Fatalf("WriteTimeout = %s", server.WriteTimeout)
	}
	if server.IdleTimeout != 60*time.Second {
		t.Fatalf("IdleTimeout = %s", server.IdleTimeout)
	}
	if server.MaxHeaderBytes != 32*1024 {
		t.Fatalf("MaxHeaderBytes = %d", server.MaxHeaderBytes)
	}
}

func TestLoadRuntimeEnvironmentAcceptsMissingDotEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := loadRuntimeEnvironment(); err != nil {
		t.Fatalf("missing .env: %v", err)
	}
}
