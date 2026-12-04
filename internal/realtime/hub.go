package realtime

import "sync"

const clientSendBufferSize = 16

type Hub struct {
	mu      sync.RWMutex
	clients map[string]map[*Client]struct{}
	done    chan struct{}
	drained chan struct{}
	closed  bool
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]map[*Client]struct{}),
		done:    make(chan struct{}),
		drained: make(chan struct{}),
	}
}

func NewClient(userID string) *Client {
	return &Client{
		userID: userID,
		send:   make(chan Event, clientSendBufferSize),
	}
}

func (h *Hub) Register(client *Client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return false
	}
	userClients, ok := h.clients[client.userID]
	if !ok {
		userClients = make(map[*Client]struct{})
		h.clients[client.userID] = userClients
	}

	userClients[client] = struct{}{}
	return true
}

func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	userClients, ok := h.clients[client.userID]
	if !ok {
		return
	}
	delete(userClients, client)

	if len(userClients) == 0 {
		delete(h.clients, client.userID)
		if h.closed && len(h.clients) == 0 {
			close(h.drained)
		}
	}
}

func (h *Hub) Publish(userID string, event Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	userClients := h.clients[userID]

	for client := range userClients {
		select {
		case client.send <- event:
		default:
		}
	}
}

func (h *Hub) Done() <-chan struct{} {
	return h.done
}

func (h *Hub) Close() <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.closed {
		h.closed = true
		close(h.done)
		if len(h.clients) == 0 {
			close(h.drained)
		}
	}
	return h.drained
}
