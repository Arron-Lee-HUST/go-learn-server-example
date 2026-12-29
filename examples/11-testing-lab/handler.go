package testinglab

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

type Divider interface {
	Divide(a, b int) (int, error)
}

type divideResponse struct {
	Result int `json:"result"`
	Error  string `json:"error,omitempty"`
}

// NewDivideHandler demonstrates dependency injection and an HTTP boundary
// that can be tested without opening a TCP listener.
func NewDivideHandler(divider Divider) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /divide", func(w http.ResponseWriter, r *http.Request) {
		a, errA := strconv.Atoi(r.URL.Query().Get("a"))
		b, errB := strconv.Atoi(r.URL.Query().Get("b"))
		if errA != nil || errB != nil {
			http.Error(w, "a and b must be integers", http.StatusBadRequest)
			return
		}

		result, err := divider.Divide(a, b)
		if errors.Is(err, ErrDivideByZero) {
			http.Error(w, ErrDivideByZero.Error(), http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(divideResponse{Result: result})
	})
	return mux
}
