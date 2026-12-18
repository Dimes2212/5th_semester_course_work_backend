package chat

import (
	"net/http"

	"github.com/Dimes2212/5th_semester_course_work_backend/internal/apihelper"
	"github.com/Dimes2212/5th_semester_course_work_backend/internal/requestctx"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) Safety(w http.ResponseWriter, r *http.Request) {
	currentUser, ok := requestctx.CurrentUserFromContext(r.Context())
	if !ok {
		apihelper.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "conversationID")
	var safety Safety
	var err error
	if r.Method == http.MethodGet {
		safety, err = h.service.GetSafety(r.Context(), id, currentUser.UserID)
	} else {
		safety, err = h.service.SetBlock(r.Context(), id, currentUser.UserID, r.Method == http.MethodPut)
	}
	if err != nil {
		writeChatError(w, err)
		return
	}
	apihelper.WriteJSON(w, http.StatusOK, safety)
}

func (h *Handler) ReportConversation(w http.ResponseWriter, r *http.Request) {
	currentUser, ok := requestctx.CurrentUserFromContext(r.Context())
	if !ok {
		apihelper.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "conversationID")
	var request createReportRequest
	if err := apihelper.DecodeJSON(w, r, &request); err != nil {
		writeChatError(w, ErrInvalidReport)
		return
	}
	err := h.service.ReportConversation(r.Context(), id, currentUser.UserID, request.MessageID, request.Reason)
	if err != nil {
		writeChatError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
