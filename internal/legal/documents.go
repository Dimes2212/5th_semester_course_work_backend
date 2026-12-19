package legal

import (
	"net/http"
	"net/mail"
	"strings"

	"github.com/Dimes2212/5th_semester_course_work_backend/internal/apihelper"
)

type Documents struct {
	ConsentVersion string `json:"consent_version"`
	SupportEmail   string `json:"support_email"`
}

func (d Documents) Available() bool {
	email, err := mail.ParseAddress(d.SupportEmail)
	return err == nil && email.Address == d.SupportEmail &&
		strings.TrimSpace(d.ConsentVersion) != ""
}

func (d Documents) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !d.Available() {
		apihelper.WriteError(w, http.StatusServiceUnavailable, "legal_unavailable")
		return
	}
	apihelper.WriteJSON(w, http.StatusOK, d)
}
