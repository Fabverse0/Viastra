package httpserver

import "net/http"

type liveResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// LiveHandler says that the process answers, and which release it runs. It must not ask
// the database: a pinger calls it to keep the server awake, and a free database that
// is asked every few minutes never sleeps.
func LiveHandler(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, r, http.StatusOK, liveResponse{Status: "ok", Version: version})
	}
}
