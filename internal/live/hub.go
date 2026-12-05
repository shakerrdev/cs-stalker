package live

import (
	"bytes"
	"net/http"
	"sync"
	"time"
)

type Hub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
	last    []byte
}

func NewHub() *Hub {
	return &Hub{clients: make(map[chan []byte]struct{})}
}

func (h *Hub) Publish(state []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if bytes.Equal(state, h.last) {
		return
	}
	h.last = state
	for client := range h.clients {
		select {
		case <-client:
		default:
		}
		client <- state
	}
}

func (h *Hub) subscribe() chan []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	client := make(chan []byte, 1)
	if h.last != nil {
		client <- h.last
	}
	h.clients[client] = struct{}{}
	return client
}

func (h *Hub) unsubscribe(client chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, client)
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	client := h.subscribe()
	defer h.unsubscribe(client)
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case state := <-client:
			w.Write([]byte("data: "))
			w.Write(state)
			w.Write([]byte("\n\n"))
			flusher.Flush()
		case <-ping.C:
			w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}
