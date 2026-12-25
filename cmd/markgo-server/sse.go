package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

type sseClient struct {
	id string
	ch chan []byte
}

type sseHub struct {
	mu      sync.RWMutex
	clients map[string]map[*sseClient]struct{}
}

func newSSEHub() *sseHub {
	return &sseHub{clients: make(map[string]map[*sseClient]struct{})}
}

func (h *sseHub) add(clientID string) *sseClient {
	c := &sseClient{id: clientID, ch: make(chan []byte, 64)}
	h.mu.Lock()
	if h.clients[clientID] == nil {
		h.clients[clientID] = make(map[*sseClient]struct{})
	}
	h.clients[clientID][c] = struct{}{}
	h.mu.Unlock()
	return c
}

func (h *sseHub) remove(c *sseClient) {
	h.mu.Lock()
	if set, ok := h.clients[c.id]; ok {
		delete(set, c)
		if len(set) == 0 {
			delete(h.clients, c.id)
		}
	}
	h.mu.Unlock()
}

func encodeSSEPayload(name string, data any) []byte {
	raw, err := json.Marshal(map[string]any{"name": name, "data": data})
	if err != nil {
		return nil
	}
	return raw
}

func (h *sseHub) emitTo(clientID, name string, data any) {
	raw := encodeSSEPayload(name, data)
	if raw == nil {
		return
	}
	h.mu.RLock()
	for c := range h.clients[clientID] {
		select {
		case c.ch <- raw:
		default:
			log.Printf("[SSE] WARN dropped event name=%s client=%s (buffer full)", name, shortClientID(clientID))
		}
	}
	h.mu.RUnlock()
}

func (h *sseHub) broadcast(name string, data any) {
	raw := encodeSSEPayload(name, data)
	if raw == nil {
		return
	}
	h.mu.RLock()
	for _, set := range h.clients {
		for c := range set {
			select {
			case c.ch <- raw:
			default:
			}
		}
	}
	h.mu.RUnlock()
}

func (h *sseHub) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	clientID := r.URL.Query().Get("clientId")
	if clientID == "" {
		clientID = "default"
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	client := h.add(clientID)
	log.Printf("[SSE] connected client=%s ip=%s", shortClientID(clientID), clientIP(r))
	defer func() {
		h.remove(client)
		log.Printf("[SSE] disconnected client=%s", shortClientID(clientID))
	}()

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-client.ch:
			fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
