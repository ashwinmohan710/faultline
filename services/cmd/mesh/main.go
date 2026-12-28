// Command mesh serves the sandbox topology and drives traffic through it.
package main

import (
	"context"
	"encoding/json"
	"log"
	"math/rand"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"faultline/internal/mesh"
	"faultline/internal/telemetry"
)

func main() {
	shutdown, err := telemetry.Setup(context.Background(), "mesh")
	if err != nil {
		log.Fatal(err)
	}
	defer shutdown(context.Background())

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":9100"
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 200
	self := "http://127.0.0.1:" + port(listener)
	engine := mesh.NewEngine(self, &http.Client{Transport: otelhttp.NewTransport(transport)})

	mux := http.NewServeMux()
	mux.Handle("POST /node/{id}", otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		time.Sleep(time.Duration(4+rand.Intn(8)) * time.Millisecond)
		if engine.Serve(req.Context(), req.PathValue("id")) != nil {
			w.WriteHeader(http.StatusBadGateway)
		}
	}), "service"))
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(engine.Snapshot())
	})
	mux.HandleFunc("PUT /topology", func(w http.ResponseWriter, req *http.Request) {
		var t mesh.Topology
		if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<16)).Decode(&t); err != nil {
			http.Error(w, "invalid topology", http.StatusBadRequest)
			return
		}
		if err := engine.Update(t); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, _ *http.Request) {
		engine.Reset()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("GET /metrics", promhttp.Handler())

	go engine.Run(context.Background(), 15)
	log.Printf("sandbox mesh listening on %s", addr)
	log.Fatal(http.Serve(listener, mux))
}

func port(l net.Listener) string {
	_, p, _ := net.SplitHostPort(l.Addr().String())
	return p
}
