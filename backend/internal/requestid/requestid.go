package requestid

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
)

const Header = "X-Request-ID"

var valid = regexp.MustCompile(`^req-[0-9a-f]{24}$`)

func New() string {
	var buf [12]byte
	rand.Read(buf[:])
	return "req-" + hex.EncodeToString(buf[:])
}

func FromHeader(h http.Header) string {
	if values := h.Values(Header); len(values) == 1 && valid.MatchString(values[0]) {
		return values[0]
	}
	return New()
}

type key struct{}

func With(ctx context.Context, id string) context.Context {
	if !valid.MatchString(id) {
		id = New()
	}
	return context.WithValue(ctx, key{}, id)
}
func From(ctx context.Context) string {
	id, _ := ctx.Value(key{}).(string)
	return id
}
func Inject(req *http.Request) {
	if id := From(req.Context()); id != "" {
		req.Header.Set(Header, id)
	}
}
