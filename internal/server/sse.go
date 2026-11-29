package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
)

// sseHub: push do estado da sessão para as abas abertas — substitui o
// polling de 2,5 s (decisão do autor, 2026-11-28).
type sseHub struct {
	mu      sync.Mutex
	clients map[chan string]struct{}
}

func newSSEHub() *sseHub {
	return &sseHub{clients: map[chan string]struct{}{}}
}

func (h *sseHub) subscribe() chan string {
	ch := make(chan string, 8) // buffer: cliente lento não bloqueia o mutator
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *sseHub) unsubscribe(ch chan string) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
	close(ch)
}

func (h *sseHub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// broadcast non-blocking: cliente que não consumiu a tempo perde o evento —
// a próxima mutação manda o estado novo completo (estado, não delta).
func (h *sseHub) broadcast(msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	log.Printf("sse: broadcast para %d cliente(s)", len(h.clients))
	for ch := range h.clients {
		select {
		case ch <- msg:
		default:
		}
	}
}

// handleEvents: SSE com snapshot inicial + um evento por mutação da sessão
// (evaluate/quick-add/hotkey). O EventSource do browser reconecta sozinho.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "SSE_UNSUPPORTED")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	ch := s.hub.subscribe()
	defer s.hub.unsubscribe(ch)
	log.Printf("sse: cliente conectado (%d ativos)", s.hub.count())

	// snapshot inicial: quem conectou depois da última mutação já vê o estado
	if msg, err := json.Marshal(s.sessionView()); err == nil {
		fmt.Fprintf(w, "data: %s\n\n", msg)
		flusher.Flush()
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		}
	}
}
