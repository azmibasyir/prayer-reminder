package http

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"prayer-reminder/internal/config"
	"prayer-reminder/internal/model"
	"prayer-reminder/internal/service"
)

// Server merakit HTTP handler.
type Server struct {
	svc *service.ReminderService
	cfg config.Config
	tz  *time.Location
}

func NewServer(svc *service.ReminderService, cfg config.Config, tz *time.Location) *Server {
	return &Server{svc: svc, cfg: cfg, tz: tz}
}

func (s *Server) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Route("/api", func(r chi.Router) {
		r.Use(s.auth)
		r.Route("/reminders", func(r chi.Router) {
			r.Get("/", s.listReminders)
			r.Post("/", s.createReminder)
			r.Get("/{id}", s.getReminder)
			r.Patch("/{id}", s.patchReminder)
			r.Delete("/{id}", s.deleteReminder)
			r.Post("/{id}/send-now", s.sendNow)
			r.Get("/{id}/runs", s.runs)
		})
		r.Get("/prayers", s.prayers)
	})
	return r
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.APIKey == "" {
			next.ServeHTTP(w, r)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.APIKey)) != 1 {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "API key salah")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type reminderReq struct {
	Title      string `json:"title"`
	CityID     string `json:"city_id"`
	CityName   string `json:"city_name"`
	Time       string `json:"time"`
	Recurrence string `json:"recurrence"`
	Email      string `json:"email"`
	Enabled    *bool  `json:"enabled"`
}

func (s *Server) toModel(req reminderReq, base *model.Reminder) *model.Reminder {
	m := base
	if m == nil {
		m = &model.Reminder{}
	}
	if req.Title != "" {
		m.Title = req.Title
	}
	if req.CityID != "" {
		m.CityID = req.CityID
	}
	if req.CityName != "" {
		m.CityName = req.CityName
	}
	if req.Time != "" {
		m.Time = req.Time
	}
	if req.Recurrence != "" {
		m.Recurrence = req.Recurrence
	}
	if req.Email != "" {
		m.Email = req.Email
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	return m
}

func (s *Server) listReminders(w http.ResponseWriter, _ *http.Request) {
	items, err := s.svc.List()
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Server) createReminder(w http.ResponseWriter, r *http.Request) {
	var req reminderReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "payload tidak valid")
		return
	}
	m := s.toModel(req, nil)
	// Default dari config: Jakarta, 03:30, email.
	if m.CityID == "" {
		m.CityID = s.cfg.DefaultCityID
		m.CityName = s.cfg.DefaultCityName
	}
	if m.CityName == "" {
		m.CityName = s.cfg.DefaultCityName
	}
	if m.Time == "" {
		m.Time = s.cfg.DefaultTime
	}
	if m.Email == "" {
		m.Email = s.cfg.DefaultEmail
	}
	if req.Enabled == nil {
		m.Enabled = true
	}
	created, err := s.svc.Create(m)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"reminder": created})
}

func (s *Server) getReminder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := s.svc.Get(id)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminder": m})
}

func (s *Server) patchReminder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	existing, err := s.svc.Get(id)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	var req reminderReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "payload tidak valid")
		return
	}
	m := s.toModel(req, existing)
	updated, err := s.svc.Update(m)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminder": updated})
}

func (s *Server) deleteReminder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.svc.Delete(id); err != nil {
		writeServiceErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) sendNow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	run, err := s.svc.SendNow(r.Context(), id)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

func (s *Server) runs(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	runs, err := s.svc.Runs(id)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": runs, "total": len(runs)})
}

func (s *Server) prayers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cityID := q.Get("city_id")
	if cityID == "" {
		cityID = s.cfg.DefaultCityID
	}
	cityName := q.Get("city")
	if cityName == "" {
		cityName = s.cfg.DefaultCityName
	}
	date := q.Get("date")
	pt, err := s.svc.PreviewPrayer(r.Context(), cityID, cityName, date)
	if err != nil {
		writeError(w, http.StatusBadGateway, "PROVIDER_UNAVAILABLE", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pt)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "reminder tidak ditemukan")
		return 0, false
	}
	return id, true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func writeServiceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrValidation):
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, service.ErrMailFailed):
		writeError(w, http.StatusBadGateway, "MAIL_FAILED", err.Error())
	default:
		writeError(w, http.StatusBadGateway, "INTERNAL", err.Error())
	}
}

// Pastikan context dipakai (untuk cancel pada request).
var _ = context.Background
