package client

import (
	"net/http"

	"github.com/smartcp/smartcp/internal/handlers"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Tickets lists the client's support requests.
func (h *Handler) Tickets(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	page := httpx.ParsePage(r)
	tickets, total, err := h.svc.Tickets.List(r.Context(), page, clientID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, tickets, httpx.NewMeta(page, total))
}

// Ticket returns one ticket with its customer-visible replies.
func (h *Handler) Ticket(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	ticket, err := h.svc.Tickets.GetForClient(r.Context(), id, clientID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.OK(w, ticket)
}

// OpenTicket files a new support request.
func (h *Handler) OpenTicket(w http.ResponseWriter, r *http.Request) {
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req services.OpenInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	req.ClientID = &clientID
	req.IPAddress = httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies)

	ticket, err := h.svc.Tickets.Open(r.Context(), req)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, ticket)
}

// ReplyTicket appends a customer message to a ticket.
func (h *Handler) ReplyTicket(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.svc.Tickets.GetForClient(r.Context(), id, clientID); err != nil {
		httpx.Error(w, r, err)
		return
	}

	var req services.ReplyInput
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	req.TicketID = id
	req.Internal = false
	req.Status = ""
	req.IPAddress = httpx.ClientIP(r, h.cfg.HTTP.TrustedProxies)

	reply, err := h.svc.Tickets.Reply(r.Context(), req, false)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Created(w, reply)
}

// CloseTicket closes a ticket at the customer's request.
func (h *Handler) CloseTicket(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if _, err := h.svc.Tickets.GetForClient(r.Context(), id, clientID); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Tickets.UpdateStatus(r.Context(), id, models.TicketClosed); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Destek talebi kapatıldı")
}

// RateTicket records the customer's satisfaction rating.
func (h *Handler) RateTicket(w http.ResponseWriter, r *http.Request) {
	id, err := handlers.ParamUint(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	clientID, err := handlers.ClientID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req struct {
		Rating   int    `json:"rating" validate:"required,min=1,max=5"`
		Feedback string `json:"feedback" validate:"max=2000"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Tickets.Rate(r.Context(), id, clientID, req.Rating, req.Feedback); err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.Message(w, "Değerlendirmeniz için teşekkürler")
}
