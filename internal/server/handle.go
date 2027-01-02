package server

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"unicode/utf8"

	"github.com/pavel-fokin/witt/internal/core"
)

var errNotJSON = errors.New("the request body is not application/json")

var errBadJSON = core.Errorf(core.Invalid, "The request body is not valid JSON.")

// handle runs fn and writes its result as JSON. A returned error is the only
// way for fn to fail.
func handle(fn func(*http.Request) (int, any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status, body, err := fn(r)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, status, body)
	}
}

// readBody returns a body that says it is JSON. Requiring the JSON content type
// keeps out forms that another site makes the browser send.
func readBody(r *http.Request) ([]byte, error) {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		return nil, errNotJSON
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, errBadJSON
	}
	return body, nil
}

// read decodes the JSON body into into.
func read(r *http.Request, into any) error {
	body, err := readBody(r)
	if err != nil {
		return err
	}
	// Checked first: the decoder replaces broken bytes.
	if !utf8.Valid(body) {
		return core.Errorf(core.Invalid, "The request body is not UTF-8.")
	}
	if err := json.Unmarshal(body, into); err != nil {
		return errBadJSON
	}
	return nil
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status == http.StatusNoContent {
		return
	}
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}

// fail answers with the status that an error calls for. What is not meant for
// a person is logged, not shown.
func fail(w http.ResponseWriter, err error) {
	if err == errNotJSON {
		write(w, http.StatusUnsupportedMediaType, errorJSON{"The request body must be JSON."})
		return
	}
	if e, ok := errors.AsType[core.Error](err); ok {
		write(w, statusOf(e.Kind), errorJSON{e.Message})
		return
	}
	log.Printf("request failed: %v", err)
	write(w, http.StatusInternalServerError, errorJSON{"Something went wrong."})
}

func statusOf(kind core.Kind) int {
	switch kind {
	case core.Conflict:
		return http.StatusConflict
	case core.NotFound:
		return http.StatusNotFound
	case core.Forbidden:
		return http.StatusForbidden
	default:
		return http.StatusBadRequest
	}
}

// notAllowed answers a request with a method that its address does not have.
func notAllowed(w http.ResponseWriter, _ *http.Request) {
	write(w, http.StatusMethodNotAllowed, errorJSON{"This method is not allowed here."})
}

// forbidden answers a request that must not be served: a foreign host or origin.
func forbidden(w http.ResponseWriter, message string) {
	write(w, http.StatusForbidden, errorJSON{message})
}
