// Package faults injects network delay, request loss and service failures.
package faults

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"sync"
	"time"
)

type Config struct {
	DelayMs   int     `json:"delay_ms"`
	SlowRate  float64 `json:"slow_rate"` // share of calls delayed, 0 means all
	ErrorRate float64 `json:"error_rate"`
	LossRate  float64 `json:"loss_rate"`
	Down      bool    `json:"down"`
}

func (c Config) Valid() bool {
	rate := func(v float64) bool { return v >= 0 && v <= 1 }
	return c.DelayMs >= 0 && c.DelayMs <= 3000 && rate(c.ErrorRate) && rate(c.LossRate) && rate(c.SlowRate)
}

type Injector struct {
	mu      sync.RWMutex
	config  Config
	expires time.Time
}

func (i *Injector) Set(c Config, ttl time.Duration) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.config, i.expires = c, time.Now().Add(ttl)
}

// Current returns the active faults. They always expire on their own.
func (i *Injector) Current() Config {
	i.mu.RLock()
	defer i.mu.RUnlock()
	if time.Now().After(i.expires) {
		return Config{}
	}
	return i.config
}

// Admin accepts POST {"delay_ms":..,"error_rate":..,"loss_rate":..,"down":..,"seconds":..}.
func (i *Injector) Admin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Config
		Seconds float64 `json:"seconds"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&body) != nil ||
		!body.Valid() || body.Seconds < 0 || body.Seconds > 120 {
		http.Error(w, "invalid fault", http.StatusBadRequest)
		return
	}
	i.Set(body.Config, time.Duration(body.Seconds*float64(time.Second)))
	w.WriteHeader(http.StatusNoContent)
}

func (i *Injector) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := i.Current()
		if c.Down {
			http.Error(w, "service down", http.StatusServiceUnavailable)
			return
		}
		if rand.Float64() < c.LossRate {
			// A lost request: nothing comes back until the caller gives up.
			select {
			case <-r.Context().Done():
			case <-time.After(3 * time.Second):
				panic(http.ErrAbortHandler)
			}
			return
		}
		if c.SlowRate == 0 || rand.Float64() < c.SlowRate {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(time.Duration(c.DelayMs) * time.Millisecond):
			}
		}
		if rand.Float64() < c.ErrorRate {
			http.Error(w, "injected failure", http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r)
	})
}
