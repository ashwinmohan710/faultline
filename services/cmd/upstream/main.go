// Command upstream is the dependency under test: a payment processor with injectable faults.
package main

import (
	"context"
	"log"
	"math/rand"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"faultline/internal/faults"
	"faultline/internal/telemetry"
)

func main() {
	shutdown, err := telemetry.Setup(context.Background(), "payment-processor")
	if err != nil {
		log.Fatal(err)
	}
	defer shutdown(context.Background())

	injector := &faults.Injector{}
	charge := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(time.Duration(8+rand.Intn(12)) * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"authorised"}`))
	})

	mux := http.NewServeMux()
	mux.Handle("/charge", otelhttp.NewHandler(injector.Wrap(charge), "charge"))
	mux.HandleFunc("/admin/faults", injector.Admin)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":9001"
	}
	log.Printf("payment processor listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
