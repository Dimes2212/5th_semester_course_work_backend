package legal

import (
	"net/http"
	"net/mail"
	"net/url"
	"strings"

	"github.com/Dimes2212/5th_semester_course_work_backend/internal/apihelper"
)

type Documents struct {
	PrivacyURL     string `json:"privacy_url"`
	ConsentURL     string `json:"consent_url"`
	ConsentVersion string `json:"consent_version"`
	SupportEmail   string `json:"support_email"`
}

func (d Documents) Available() bool {
	email, err := mail.ParseAddress(d.SupportEmail)
	return err == nil && email.Address == d.SupportEmail &&
		strings.TrimSpace(d.ConsentVersion) != "" &&
		d.PrivacyURL != d.ConsentURL && isHTTPS(d.PrivacyURL) && isHTTPS(d.ConsentURL)
}

func (d Documents) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !d.Available() {
		apihelper.WriteError(w, http.StatusServiceUnavailable, "legal_unavailable")
		return
	}
	apihelper.WriteJSON(w, http.StatusOK, d)
}

func isHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}
