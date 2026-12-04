package realtime

import (
	"context"
	"net/http"
	"time"

	"github.com/Dimes2212/5th_semester_course_work_backend/internal/apihelper"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/requestctx"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const websocketWriteTimeout = 5 * time.Second
const websocketPingInterval = 25 * time.Second

type Handler struct {
	hub *Hub
}

func NewHandler(hub *Hub) *Handler {
	return &Handler{
		hub: hub,
	}
}

func (h *Handler) Connect(w http.ResponseWriter, r *http.Request) {
	currentUser, ok := requestctx.CurrentUserFromContext(r.Context())
	if !ok {
		apihelper.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	client := NewClient(currentUser.UserID)
	if !h.hub.Register(client) {
		apihelper.WriteError(w, http.StatusServiceUnavailable, "service_unavailable")
		return
	}
	defer h.hub.Unregister(client)

	connection, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer connection.CloseNow()

	connectionContext := connection.CloseRead(r.Context())
	pingTicker := time.NewTicker(websocketPingInterval)
	defer pingTicker.Stop()

	for {
		select {
		case <-connectionContext.Done():
			return
		case <-h.hub.Done():
			_ = connection.Close(
				websocket.StatusGoingAway,
				"server shutting down",
			)
			return

		case <-pingTicker.C:
			pingContext, cancel := context.WithTimeout(connectionContext, websocketWriteTimeout)
			err := connection.Ping(pingContext)
			cancel()
			if err != nil {
				return
			}

		case event := <-client.send:
			writeContext, cancel := context.WithTimeout(connectionContext, websocketWriteTimeout)

			err := wsjson.Write(writeContext, connection, event)
			cancel()

			if err != nil {
				return
			}
		}
	}
}
