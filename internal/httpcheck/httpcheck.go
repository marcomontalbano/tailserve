// Package httpcheck tells whether a Service answers HTTP, the only kind of
// Service tailserve serves: its tailnet mapping is an HTTP proxy.
package httpcheck

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/marcomontalbano/tailserve/internal/discovery"
)

// requestTimeout bounds one check, so a port that accepts connections but never answers does not stall a poll.
const requestTimeout = 500 * time.Millisecond

// maxAttempts is how many times a Service that does not answer HTTP is checked
// again before the answer is final: a dev server can open its port a moment
// before it is ready, and at one check per poll this gives it about 30 seconds.
const maxAttempts = 15

// Checker checks Services for HTTP and remembers the answers. Keep one Checker
// across polls: a final answer holds for the life of the process.
type Checker struct {
	client           *http.Client
	answersByService map[serviceKey]answer
}

// serviceKey identifies a Service; the PID guards against another program reusing the port.
type serviceKey struct {
	pid  int
	port uint16
}

// answer is what the checks of one Service found so far.
type answer struct {
	isHTTP   bool
	attempts int
}

// NewChecker returns a Checker that sends its requests with a short timeout and does not follow redirects.
func NewChecker() *Checker {
	return &Checker{
		client: &http.Client{
			Timeout: requestTimeout,
			// A redirect is an HTTP answer in itself: no need to follow it.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		answersByService: map[serviceKey]answer{},
	}
}

// AnswersHTTP reports whether service answers an HTTP request on localhost, with
// any status. A yes is final; a no is checked again on later calls, up to maxAttempts.
func (c *Checker) AnswersHTTP(service discovery.Service) bool {
	key := serviceKey{service.PID, service.Port}
	previous := c.answersByService[key]
	if previous.isHTTP || previous.attempts >= maxAttempts {
		return previous.isHTTP
	}
	current := answer{isHTTP: isHTTP(c.client, service.Port), attempts: previous.attempts + 1}
	c.answersByService[key] = current
	return current.isHTTP
}

// Forget drops the answers of the Services that no longer listen, given the ones that do.
func (c *Checker) Forget(listeningServices []discovery.Service) {
	listening := map[serviceKey]bool{}
	for _, service := range listeningServices {
		listening[serviceKey{service.PID, service.Port}] = true
	}
	for key := range c.answersByService {
		if !listening[key] {
			delete(c.answersByService, key)
		}
	}
}

// AnswersHTTP checks service for HTTP once, remembering nothing; it is safe to call
// from several goroutines at once, unlike a Checker.
func AnswersHTTP(service discovery.Service) bool {
	return isHTTP(NewChecker().client, service.Port)
}

// isHTTP sends one request to the port on localhost and reports whether any HTTP response came back.
func isHTTP(client *http.Client, port uint16) bool {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	// localhost reaches a Service listening on 127.0.0.1, on [::1] or on every interface.
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://localhost:%d/", port), nil)
	if err != nil {
		return false
	}
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	response.Body.Close()
	return true
}
