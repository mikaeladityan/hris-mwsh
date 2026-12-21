package httpx

import "net/http"

type successBody struct {
	Status string `json:"status"`
	Data   any    `json:"data"`
}

// WriteSuccess writes the success envelope `{"status":"success","data":…}` (today's sendSuccess).
// Handlers call it for every JSON response; they never write a raw body.
func WriteSuccess(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, successBody{Status: "success", Data: data})
}
