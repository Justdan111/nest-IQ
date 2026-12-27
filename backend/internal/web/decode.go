package web

import (
	"encoding/json"
	"io"
	"net/http"
)

const maxBodyBytes = 1 << 20 // 1 MB

// Decode reads one JSON object into dst. If the body is not acceptable it
// sends the error reply and returns false, and the handler should just return.
func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(dst)
	if err == nil && decoder.Decode(&struct{}{}) == io.EOF {
		return true // exactly one value, then the end
	}
	Error(w, http.StatusBadRequest, "invalid_input", "The request body is not valid.")
	return false
}
