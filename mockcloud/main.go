package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type Machine struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Size    string `json:"size"`
	OS      string `json:"os"`
	State   string `json:"state"`
	IP      string `json:"ip,omitempty"`
	created time.Time
	ip      string
}

var (
	mu       sync.Mutex
	machines = map[string]*Machine{}
	next     = 1
)

// A machine becomes running 10 seconds after it was created.
func refresh(m *Machine) {
	if m.State == "pending" && time.Since(m.created) > 10*time.Second {
		m.State, m.IP = "running", m.ip
	}
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /machines", func(w http.ResponseWriter, r *http.Request) {
		var m Machine
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		mu.Lock()
		defer mu.Unlock()

		m.ID = fmt.Sprintf("m-%d", next)
		m.State, m.IP, m.created, m.ip = "pending", "", time.Now(), fmt.Sprintf("10.0.0.%d", 10+next)
		next++

		machines[m.ID] = &m

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(m)
	})

	mux.HandleFunc("GET /machines/{id}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		m, ok := machines[r.PathValue("id")]
		if !ok {
			http.NotFound(w, r)
			return
		}

		refresh(m)
		json.NewEncoder(w).Encode(m)
	})

	mux.HandleFunc("DELETE /machines/{id}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		delete(machines, r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /machines", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		list := []*Machine{}
		for _, m := range machines {
			refresh(m)
			list = append(list, m)
		}

		json.NewEncoder(w).Encode(list)
	})

	fmt.Println("mock cloud listening on :9090")
	http.ListenAndServe(":9090", mux)
}
