package httpcheck

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/marcomontalbano/tailserve/internal/discovery"
)

// serviceAt returns a Service for the port addr listens on.
func serviceAt(t *testing.T, addr net.Addr) discovery.Service {
	t.Helper()
	return discovery.Service{Port: uint16(addr.(*net.TCPAddr).Port), PID: 1234}
}

// listenRaw accepts connections and handles each with handle: a stand-in for a service that is not HTTP.
func listenRaw(t *testing.T, handle func(net.Conn)) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go handle(connection)
		}
	}()
	return listener
}

func TestAnswersHTTP(t *testing.T) {
	forbidden := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer forbidden.Close()
	redirecting := httptest.NewServer(http.RedirectHandler("/login", http.StatusFound))
	defer redirecting.Close()
	database := listenRaw(t, func(connection net.Conn) {
		connection.Write([]byte("\x00\x00\x00\x08not http"))
		connection.Close()
	})
	silent := listenRaw(t, func(connection net.Conn) {
		defer connection.Close()
		buffer := make([]byte, 1)
		connection.Read(buffer)
		select {}
	})

	checker := NewChecker()
	for name, test := range map[string]struct {
		service discovery.Service
		want    bool
	}{
		"any HTTP status counts": {serviceAt(t, forbidden.Listener.Addr()), true},
		"a redirect counts":      {serviceAt(t, redirecting.Listener.Addr()), true},
		"a database does not":    {serviceAt(t, database.Addr()), false},
		"a silent port does not": {serviceAt(t, silent.Addr()), false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := checker.AnswersHTTP(test.service); got != test.want {
				t.Errorf("AnswersHTTP() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestANoIsCheckedAgainUntilFinal(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	service := serviceAt(t, listener.Addr())
	listener.Close() // Nothing answers yet, like a dev server still starting.

	checker := NewChecker()
	if checker.AnswersHTTP(service) {
		t.Fatal("AnswersHTTP() = true before the server answers")
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.Listener.Close()
	server.Listener, err = net.Listen("tcp", listener.Addr().String())
	if err != nil {
		t.Skip("the port was taken in the meantime:", err)
	}
	server.Start()
	defer server.Close()
	if !checker.AnswersHTTP(service) {
		t.Error("AnswersHTTP() = false after the server started answering")
	}
}

func TestANoBecomesFinal(t *testing.T) {
	database := listenRaw(t, func(connection net.Conn) { connection.Close() })
	service := serviceAt(t, database.Addr())

	checker := NewChecker()
	for range maxAttempts {
		checker.AnswersHTTP(service)
	}
	if got := checker.answersByService[serviceKey{service.PID, service.Port}].attempts; got != maxAttempts {
		t.Fatalf("attempts = %d, want %d", got, maxAttempts)
	}
	checker.AnswersHTTP(service)
	if got := checker.answersByService[serviceKey{service.PID, service.Port}].attempts; got != maxAttempts {
		t.Errorf("attempts = %d after the answer was final, want no more checks", got)
	}
}

func TestForget(t *testing.T) {
	checker := NewChecker()
	kept := discovery.Service{Port: 1, PID: 10}
	gone := discovery.Service{Port: 2, PID: 20}
	checker.answersByService[serviceKey{kept.PID, kept.Port}] = answer{isHTTP: true}
	checker.answersByService[serviceKey{gone.PID, gone.Port}] = answer{isHTTP: true}

	checker.Forget([]discovery.Service{kept})
	if _, found := checker.answersByService[serviceKey{gone.PID, gone.Port}]; found {
		t.Error("Forget() kept the answer of a Service that no longer listens")
	}
	if _, found := checker.answersByService[serviceKey{kept.PID, kept.Port}]; !found {
		t.Error("Forget() dropped the answer of a Service that still listens")
	}
}
