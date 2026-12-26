package live

import "github.com/jackc/pgx/v5/pgtype"

// Publish tells every open page of the user that something changed. It is for work
// outside a request, such as a job.
func (h *Handler) Publish(userID pgtype.UUID) { h.hub.Publish(userID, "") }
