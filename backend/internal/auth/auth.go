// Package auth carries the signed-in Member to request handlers.
package auth

import (
	"context"
	"net/http"
	"time"
)

// Member is the signed-in Member a request acts for.
type Member struct {
	Sub, Username, DisplayName, Email string

	ServiceGroups []string // mapped from the identity provider's groups; others are dropped
	TrustTiers    []string // likewise, independent of ServiceGroups
	AuthTime      time.Time
}

type memberKey struct{}

// WithMember returns a context that carries member. Only the code that checked
// the session calls it.
func WithMember(ctx context.Context, member Member) context.Context {
	return context.WithValue(ctx, memberKey{}, member)
}

// MemberFrom returns the Member the request acts for, if there is one.
func MemberFrom(ctx context.Context) (Member, bool) {
	member, ok := ctx.Value(memberKey{}).(Member)
	return member, ok
}

// RequireMember answers 401 to a request without a Member and passes the
// others to next.
func RequireMember(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := MemberFrom(r.Context()); !ok {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
