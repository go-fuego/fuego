package fuego

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thejerf/slogassert"
)

type customErr struct {
	kind int
	msg  string
}

func (e customErr) Error() string { return e.msg }

func getNilCustomErr() *customErr { return nil }

type ans struct {
	Ans string `json:"ans"`
}

func testController(c ContextNoBody) (ans, error) {
	return ans{Ans: "Hello World"}, nil
}

func testControllerWithError(c ContextNoBody) (ans, error) {
	return ans{}, HTTPError{Err: errors.New("error happened!")}
}

func testControllerWithCustomErr(c ContextNoBody) (ans, error) {
	return ans{}, &customErr{kind: 0, msg: "custom err"}
}

func testControllerWithCustomNilErr(c ContextNoBody) (ans, error) {
	return ans{Ans: "Hello World"}, getNilCustomErr()
}

type zeroValueErr struct{}

func (e zeroValueErr) Error() string     { return "zero value error" }
func (e zeroValueErr) StatusCode() int   { return http.StatusUnprocessableEntity }
func (e zeroValueErr) DetailMsg() string { return "zero value error" }

func testControllerWithZeroValueErr(c ContextNoBody) (ans, error) {
	return ans{}, zeroValueErr{}
}

type testOutTransformer struct {
	Name     string `json:"name"`
	Password string `json:"ans"`
}

func (t *testOutTransformer) OutTransform(ctx context.Context) error {
	t.Name = "M. " + t.Name
	t.Password = "redacted"
	return nil
}

type testOutTransformerWithError struct {
	Name string `json:"name"`
}

func (t *testOutTransformerWithError) OutTransform(ctx context.Context) error {
	return zeroValueErr{}
}

type testOutTransformerOnNotReceiver struct {
	Name     string `json:"name"`
	Password string `json:"ans"`
}

func (t testOutTransformerOnNotReceiver) OutTransform(ctx context.Context) error {
	t.Name = "M. " + t.Name
	t.Password = "redacted"
	return nil
}

var (
	_ OutTransformer = &testOutTransformer{}
	_ OutTransformer = &testOutTransformerOnNotReceiver{}
)

func testControllerWithOutTransformer(c ContextNoBody) (testOutTransformer, error) {
	return testOutTransformer{Name: "John"}, nil
}

func testControllerWithOutTransformerOnValueReceiver(c ContextNoBody) (testOutTransformerOnNotReceiver, error) {
	return testOutTransformerOnNotReceiver{Name: "John"}, nil
}

func testControllerWithOutTransformerStar(c ContextNoBody) (*testOutTransformer, error) {
	return &testOutTransformer{Name: "John"}, nil
}

func testControllerWithOutTransformerStarError(c ContextNoBody) (*testOutTransformer, error) {
	return nil, HTTPError{Err: errors.New("error happened!")}
}

func testControllerWithOutTransformerStarNil(c ContextNoBody) (*testOutTransformer, error) {
	return nil, nil
}

func testControllerReturningString(c ContextNoBody) (string, error) {
	return "hello world", nil
}

func testControllerReturningPtrToString(c ContextNoBody) (*string, error) {
	s := "hello world"
	return &s, nil
}

type TestRequestBody struct {
	A string
	B int
}

type TestResponseBody struct {
	TestRequestBody
}

func TestHttpHandler(t *testing.T) {
	s := NewServer()

	t.Run("can create std http handler from fuego controller", func(t *testing.T) {
		handler := HTTPHandler(s, testController, BaseRoute{})
		if handler == nil {
			t.Error("handler is nil")
		}
	})

	t.Run("can run http handler from fuego controller", func(t *testing.T) {
		handler := HTTPHandler(s, testController, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		body := w.Body.String()
		require.Equal(t, crlf(`{"ans":"Hello World"}`), body)
	})

	t.Run("can handle errors in http handler from fuego controller", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerWithError, BaseRoute{})
		if handler == nil {
			t.Error("handler is nil")
		}

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		body := w.Body.String()
		require.Equal(t, crlf(`{"title":"Internal Server Error","status":500}`), body)
	})

	t.Run("can handle pointers to custom errors in http handler from fuego controller", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerWithCustomErr, BaseRoute{})
		if handler == nil {
			t.Error("handler is nil")
		}

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		body := w.Body.String()
		require.Equal(t, crlf(`{}`), body)
	})

	t.Run("can handle nil pointers to custom errors in http handler from fuego controller", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerWithCustomNilErr, BaseRoute{})
		if handler == nil {
			t.Error("handler is nil")
		}

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		body := w.Body.String()
		require.Equal(t, crlf(`{"ans":"Hello World"}`), body)
	})

	t.Run("can handle zero-value struct errors in http handler from fuego controller", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerWithZeroValueErr, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		require.Equal(t, 422, w.Code)
		body := w.Body.String()
		require.Contains(t, body, "zero value error")
	})

	t.Run("can outTransform before serializing a value", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerWithOutTransformer, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		body := w.Body.String()
		require.Equal(t, crlf(`{"name":"M. John","ans":"redacted"}`), body)
	})

	t.Run("can outTransform before serializing a pointer value", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerWithOutTransformerStar, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		body := w.Body.String()
		require.Equal(t, crlf(`{"name":"M. John","ans":"redacted"}`), body)
	})

	t.Run("can handle errors in outTransform", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerWithOutTransformerStarError, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		body := w.Body.String()
		require.Equal(t, crlf(`{"title":"Internal Server Error","status":500}`), body)
	})

	t.Run("can handle nil in outTransform", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerWithOutTransformerStarNil, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		body := w.Body.String()
		require.Equal(t, "null\n", body)
	})

	t.Run("returns correct content-type when returning string", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerReturningString, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		require.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))
	})

	t.Run("returns correct content-type when returning ptr to string", func(t *testing.T) {
		handler := HTTPHandler(s, testControllerReturningPtrToString, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		req.Header.Set("Accept", "text/plain")
		w := httptest.NewRecorder()
		handler(w, req)

		require.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))
	})
}

func TestSetStatusBeforeSend(t *testing.T) {
	s := NewServer()

	t.Run("can set status before sending", func(t *testing.T) {
		handler := HTTPHandler(s, func(c ContextNoBody) (ans, error) {
			c.Response().WriteHeader(201)
			return ans{Ans: "Hello World"}, nil
		}, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		require.Equal(t, 201, w.Code)

		body := w.Body.String()
		require.Equal(t, crlf(`{"ans":"Hello World"}`), body)
	})

	t.Run("can set status with the shortcut before sending", func(t *testing.T) {
		handler := HTTPHandler(s, func(c ContextNoBody) (ans, error) {
			c.SetStatus(202)
			return ans{Ans: "Hello World"}, nil
		}, BaseRoute{})

		req := httptest.NewRequest("GET", "/testing", nil)
		w := httptest.NewRecorder()
		handler(w, req)

		require.Equal(t, 202, w.Code)

		body := w.Body.String()
		require.Equal(t, crlf(`{"ans":"Hello World"}`), body)
	})
}

func TestDefaultStatusCodeKeepsContentType(t *testing.T) {
	// httptest.ResponseRecorder does not freeze the headers on WriteHeader, so it
	// cannot catch a Content-Type set after the status code. A real server can.
	s := NewServer(WithoutStartupMessages())
	Post(s, "/created", func(c ContextNoBody) (ans, error) {
		return ans{Ans: "Hello World"}, nil
	}, OptionDefaultStatusCode(http.StatusCreated))

	server := httptest.NewServer(s.Mux)
	t.Cleanup(server.Close)

	res, err := http.Post(server.URL+"/created", "application/json", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })

	require.Equal(t, http.StatusCreated, res.StatusCode)
	require.Equal(t, "application/json", res.Header.Get("Content-Type"))
}

func TestDefaultStatusCodeKeepsHandlerContentType(t *testing.T) {
	s := NewServer(WithoutStartupMessages())
	Post(s, "/created", func(c ContextNoBody) (ans, error) {
		c.SetHeader("Content-Type", "application/vnd.custom")
		return ans{Ans: "Hello World"}, nil
	}, OptionDefaultStatusCode(http.StatusCreated))

	server := httptest.NewServer(s.Mux)
	t.Cleanup(server.Close)

	res, err := http.Post(server.URL+"/created", "application/json", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })

	require.Equal(t, http.StatusCreated, res.StatusCode)
	require.Equal(t, "application/vnd.custom", res.Header.Get("Content-Type"))
}

func TestDefaultStatusCodeDoesNotHideTransformError(t *testing.T) {
	s := NewServer(WithoutStartupMessages())
	Post(s, "/created", func(c ContextNoBody) (testOutTransformerWithError, error) {
		return testOutTransformerWithError{Name: "John"}, nil
	}, OptionDefaultStatusCode(http.StatusCreated))

	server := httptest.NewServer(s.Mux)
	t.Cleanup(server.Close)

	res, err := http.Post(server.URL+"/created", "application/json", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })

	require.Equal(t, http.StatusUnprocessableEntity, res.StatusCode)
	require.Equal(t, "application/problem+json", res.Header.Get("Content-Type"))
}

func TestDefaultStatusCodeSuccessKeepsResponseShape(t *testing.T) {
	s := NewServer(WithoutStartupMessages())
	Post(s, "/created", testController, OptionDefaultStatusCode(http.StatusCreated))

	server := httptest.NewServer(s.Mux)
	t.Cleanup(server.Close)

	res, err := http.Post(server.URL+"/created", "application/json", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })

	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)

	require.Equal(t, http.StatusCreated, res.StatusCode)
	require.Equal(t, "application/json", res.Header.Get("Content-Type"))
	require.Equal(t, fmt.Sprint(len(body)), res.Header.Get("Content-Length"))
	require.Empty(t, res.Trailer)

	timing := res.Header.Values("Server-Timing")
	require.Len(t, timing, 1)
	require.True(t, strings.HasPrefix(timing[0], "controller;"), "Server-Timing: %q", timing[0])
	require.NotContains(t, timing[0], "transformOut")
}

func TestDefaultStatusCodeNoContentHasNoContentType(t *testing.T) {
	s := NewServer(WithoutStartupMessages())
	Post(s, "/no-content", func(c ContextNoBody) (ans, error) {
		return ans{Ans: "Hello World"}, nil
	}, OptionDefaultStatusCode(http.StatusNoContent))

	server := httptest.NewServer(s.Mux)
	t.Cleanup(server.Close)

	res, err := http.Post(server.URL+"/no-content", "application/json", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })

	require.Equal(t, http.StatusNoContent, res.StatusCode)
	require.Empty(t, res.Header.Get("Content-Type"))
}

func TestDefaultStatusCodeDoesNotClobberDirectlyAssignedSerializer(t *testing.T) {
	s := NewServer(WithoutStartupMessages())
	s.Serialize = func(w http.ResponseWriter, _ *http.Request, _ any) error {
		w.Header().Set("Content-Type", "application/vnd.custom")
		_, err := w.Write([]byte("custom"))
		return err
	}
	Post(s, "/created", func(c ContextNoBody) (ans, error) {
		return ans{Ans: "Hello World"}, nil
	}, OptionDefaultStatusCode(http.StatusCreated))

	server := httptest.NewServer(s.Mux)
	t.Cleanup(server.Close)

	res, err := http.Post(server.URL+"/created", "application/json", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })

	require.Equal(t, http.StatusCreated, res.StatusCode)
	// The serializer's own header is still lost to the frozen status code, but Fuego
	// must not replace it with a guess.
	require.NotEqual(t, "application/json", res.Header.Get("Content-Type"))
}

func TestWithSerializerSendKeepsDefaultContentType(t *testing.T) {
	s := NewServer(WithoutStartupMessages(), WithSerializer(Send))
	Post(s, "/created", func(c ContextNoBody) (ans, error) {
		return ans{Ans: "Hello World"}, nil
	}, OptionDefaultStatusCode(http.StatusCreated))

	server := httptest.NewServer(s.Mux)
	t.Cleanup(server.Close)

	res, err := http.Post(server.URL+"/created", "application/json", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })

	require.Equal(t, http.StatusCreated, res.StatusCode)
	require.Equal(t, "application/json", res.Header.Get("Content-Type"))
}

func TestTextPlainBodyReturns415(t *testing.T) {
	s := NewServer(WithoutStartupMessages())
	Post(s, "/echo", func(c ContextWithBody[ans]) (ans, error) {
		return c.Body()
	})

	server := httptest.NewServer(s.Mux)
	t.Cleanup(server.Close)

	res, err := http.Post(server.URL+"/echo", "text/plain", strings.NewReader("Hello World"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = res.Body.Close() })

	require.Equal(t, http.StatusUnsupportedMediaType, res.StatusCode)
	require.Equal(t, "application/problem+json", res.Header.Get("Content-Type"))
}

type spanID string

const mySpanID spanID = "span_id"

func spanMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), mySpanID, "my-id")
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type ContextHandler struct {
	slog.Handler
}

func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if requestID, ok := ctx.Value(mySpanID).(string); ok {
		r.AddAttrs(slog.String(string(mySpanID), requestID))
	}
	return h.Handler.Handle(ctx, r)
}

func TestContextLoggingThroughHandler(t *testing.T) {
	sloghandler := slogassert.New(t, slog.LevelDebug, slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{}))
	ctxHandler := &ContextHandler{
		Handler: sloghandler,
	}

	s := NewServer(
		WithLogHandler(ctxHandler),
		WithLoggingMiddleware(LoggingConfig{DisableRequest: true, DisableResponse: true}),
	)
	Use(s, spanMiddleware)
	Get(s, "/testing", func(c ContextNoBody) (ans, error) {
		c.QueryParam("i do not exist")
		c.SetStatus(http.StatusBadRequest)
		return ans{}, errors.New("hello")
	})

	req := httptest.NewRequest(http.MethodGet, "/testing", nil)
	w := httptest.NewRecorder()
	s.Mux.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)

	sloghandler.AssertMessage("registering controller GET /testing")
	sloghandler.AssertPrecise(slogassert.LogMessageMatch{
		Message:       "Error in controller",
		Level:         slog.LevelError,
		AllAttrsMatch: true,
		Attrs: map[string]any{
			"span_id": "my-id",
			"error":   "hello",
		},
	})
	sloghandler.AssertPrecise(slogassert.LogMessageMatch{
		Message:       "query parameter not expected in OpenAPI spec",
		Level:         slog.LevelWarn,
		AllAttrsMatch: false,
		Attrs: map[string]any{
			"span_id":         "my-id",
			"param":           "i do not exist",
			"expected_one_of": []string{"Accept"},
		},
	})
	sloghandler.AssertEmpty()
}

type testRenderer struct{}

func (t testRenderer) Render(w io.Writer) error {
	w.Write([]byte("hello"))
	return nil
}

type testCtxRenderer struct{}

func (t testCtxRenderer) Render(ctx context.Context, w io.Writer) error {
	w.Write([]byte("world"))
	return nil
}

type testErrorRenderer struct{}

func (t testErrorRenderer) Render(w io.Writer) error { return errors.New("cannot render") }

type testCtxErrorRenderer struct{}

func (t testCtxErrorRenderer) Render(ctx context.Context, w io.Writer) error {
	return errors.New("cannot render")
}

func TestServeRenderer(t *testing.T) {
	s := NewServer(
		WithErrorSerializer(func(w http.ResponseWriter, r *http.Request, err error) {
			w.WriteHeader(500)
			w.Write([]byte("<body><h1>error</h1></body>"))
		}),
	)

	t.Run("can serve renderer", func(t *testing.T) {
		Get(s, "/", func(c ContextNoBody) (Renderer, error) {
			return testRenderer{}, nil
		})
		Get(s, "/error-in-controller", func(c ContextNoBody) (Renderer, error) {
			return nil, errors.New("error")
		})
		Get(s, "/error-in-rendering", func(c ContextNoBody) (Renderer, error) {
			return testErrorRenderer{}, nil
		})

		t.Run("normal return", func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, req)

			require.Equal(t, 200, w.Code)
			require.Equal(t, "hello", w.Body.String())
		})

		t.Run("error return", func(t *testing.T) {
			req := httptest.NewRequest("GET", "/error-in-controller", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, req)

			require.Equal(t, 500, w.Code)
			require.Equal(t, "<body><h1>error</h1></body>", w.Body.String())
		})

		t.Run("error in rendering", func(t *testing.T) {
			req := httptest.NewRequest("GET", "/error-in-rendering", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, req)

			require.Equal(t, 500, w.Code)
			require.Equal(t, "<body><h1>error</h1></body>", w.Body.String())
		})
	})

	t.Run("can serve ctx renderer", func(t *testing.T) {
		Get(s, "/ctx", func(c ContextNoBody) (CtxRenderer, error) {
			return testCtxRenderer{}, nil
		})
		Get(s, "/ctx/error-in-controller", func(c ContextNoBody) (CtxRenderer, error) {
			return nil, errors.New("error")
		})
		Get(s, "/ctx/error-in-rendering", func(c ContextNoBody) (CtxRenderer, error) {
			return testCtxErrorRenderer{}, nil
		})

		t.Run("normal return", func(t *testing.T) {
			req := httptest.NewRequest("GET", "/ctx", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, req)

			require.Equal(t, 200, w.Code)
			require.Equal(t, "world", w.Body.String())
		})

		t.Run("error return", func(t *testing.T) {
			req := httptest.NewRequest("GET", "/ctx/error-in-controller", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, req)

			require.Equal(t, 500, w.Code)
			require.Equal(t, "<body><h1>error</h1></body>", w.Body.String())
		})

		t.Run("error in rendering", func(t *testing.T) {
			req := httptest.NewRequest("GET", "/ctx/error-in-rendering", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, req)

			require.Equal(t, 500, w.Code)
			require.Equal(t, "<body><h1>error</h1></body>", w.Body.String())
		})
	})
}

func TestServeError(t *testing.T) {
	s := NewServer()

	Get(s, "/ctx/error-in-controller", func(c ContextNoBody) (CtxRenderer, error) {
		return nil, HTTPError{Err: errors.New("error")}
	})

	t.Run("error return, asking for HTML", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/ctx/error-in-controller", nil)
		req.Header.Set("Accept", "text/html")
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, req)

		require.Equal(t, 500, w.Code)
		require.Equal(t, "500 Internal Server Error", w.Body.String())
	})
}

func TestIni(t *testing.T) {
	t.Run("can initialize ContextNoBody", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/ctx/error-in-rendering", nil)
		w := httptest.NewRecorder()
		ctx := NewNetHTTPContext[any, any](BaseRoute{}, w, req, readOptions{})

		require.NotNil(t, ctx)
		require.NotNil(t, ctx.Request())
		require.NotNil(t, ctx.Response())
	})

	t.Run("can initialize ContextNoBody", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/ctx/error-in-rendering", nil)
		w := httptest.NewRecorder()
		ctx := NewNetHTTPContext[any, any](BaseRoute{}, w, req, readOptions{})

		require.NotNil(t, ctx)
		require.NotNil(t, ctx.Request())
		require.NotNil(t, ctx.Response())
	})

	t.Run("can initialize ContextWithBody[string]", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/ctx/error-in-rendering", nil)
		w := httptest.NewRecorder()
		ctx := NewNetHTTPContext[any, any](BaseRoute{}, w, req, readOptions{})

		require.NotNil(t, ctx)
		require.NotNil(t, ctx.Request())
		require.NotNil(t, ctx.Response())
	})

	t.Run("can initialize ContextWithBody[struct]", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/ctx/error-in-rendering", nil)
		w := httptest.NewRecorder()
		ctx := NewNetHTTPContext[any, any](BaseRoute{}, w, req, readOptions{})

		require.NotNil(t, ctx)
		require.NotNil(t, ctx.Request())
		require.NotNil(t, ctx.Response())
	})
}

// runServer is a helper function to run a server in a goroutine and return a function to stop it.
func runServer(t testing.TB, s *Server) func() {
	t.Helper()

	Get(s, "/test", func(ctx ContextNoBody) (string, error) {
		return "OK", nil
	})

	go func() {
		s.Run()
	}()
	return func() { // stop our test server when we are done
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		if err := s.Server.Shutdown(ctx); err != nil {
			t.Log(err)
		}
		cancel()
	}
}

func TestServer_Run(t *testing.T) {
	// This is not a standard test, it is here to ensure that the server can run.
	// Please do not run this kind of test for your controllers, it is NOT unit testing.
	t.Run("can run server", func(t *testing.T) {
		s := NewServer(WithoutLogger())
		shutdown := runServer(t, s)
		defer shutdown()

		require.Eventually(t, func() bool {
			req := httptest.NewRequest("GET", "/test", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, req)

			return w.Body.String() == `OK`
		}, 5*time.Second, 500*time.Millisecond)
	})

	t.Run("can run server WithListener", func(t *testing.T) {
		listener, err := net.Listen("tcp", ":8080")
		require.NoError(t, err)
		s := NewServer(WithListener(listener))
		shutdown := runServer(t, s)
		defer shutdown()

		require.Eventually(t, func() bool {
			req := httptest.NewRequest("GET", "/test", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, req)

			return w.Body.String() == `OK`
		}, 5*time.Second, 500*time.Millisecond)
	})

	t.Run("invalid address", func(t *testing.T) {
		s := NewServer(
			WithAddr("----:nope"),
		)
		require.Error(t, s.Run())
	})
}

func TestServer_RunContext(t *testing.T) {
	t.Run("can run server", func(t *testing.T) {
		s := NewServer(WithoutLogger())
		Get(s, "/test", func(ctx ContextNoBody) (string, error) {
			return "OK", nil
		})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		go s.RunContext(ctx)

		require.Eventually(t, func() bool {
			req := httptest.NewRequest("GET", "/test", nil)
			w := httptest.NewRecorder()
			s.Mux.ServeHTTP(w, req)

			return w.Body.String() == `OK`
		}, 5*time.Second, 500*time.Millisecond)

		cancel()
	})
}

func TestServer_RunTLS(t *testing.T) {
	// This is not a standard test, it is here to ensure that the server can run.
	// Please do not run this kind of test for your controllers, it is NOT unit testing.
	testHelper, err := newTLSTestHelper()
	if err != nil {
		t.Fatal(err)
	}
	testTLSConfig, err := testHelper.getTLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	testCertFile, testKeyFile, err := testHelper.getTLSFiles()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(testCertFile)
	defer os.Remove(testKeyFile)

	tt := []struct {
		name      string
		tlsConfig *tls.Config
		certFile  string
		keyFile   string
	}{
		{
			name:      "can run TLS server with TLS config and empty files",
			tlsConfig: testTLSConfig,
		},
		{
			name:     "can run TLS server with TLS files",
			certFile: testCertFile,
			keyFile:  testKeyFile,
		},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			s := NewServer(
				WithoutLogger(),
				WithAddr("localhost:3005"),
			)

			if tc.tlsConfig != nil {
				s.Server.TLSConfig = tc.tlsConfig
			}

			Get(s, "/test", func(ctx ContextNoBody) (string, error) {
				return "OK", nil
			})

			go func() { // start our test server async
				err := s.RunTLS(tc.certFile, tc.keyFile)
				if err != nil {
					t.Log(err)
				}
			}()
			defer func() { // stop our test server when we are done
				ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
				if err := s.Server.Shutdown(ctx); err != nil {
					t.Log(err)
				}
				cancel()
			}()

			require.Eventually(t, func() bool {
				req := httptest.NewRequest("GET", "https://localhost:3005/test", nil)
				w := httptest.NewRecorder()
				s.Mux.ServeHTTP(w, req)

				return w.Body.String() == `OK`
			}, 5*time.Second, 500*time.Millisecond)
		})
	}

	t.Run("invalid address", func(t *testing.T) {
		s := NewServer(
			WithAddr("----:nope"),
		)
		require.Error(t, s.RunTLS("", ""))
	})
}

type tlsTestHelper struct {
	cert []byte
	key  []byte
}

func (h *tlsTestHelper) getTLSConfig() (*tls.Config, error) {
	cert, err := tls.X509KeyPair(h.cert, h.key)
	if err != nil {
		return nil, err
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}}, nil
}

func (h *tlsTestHelper) getTLSFiles() (string, string, error) {
	certFile, err := os.CreateTemp("", "fuego-test-cert-")
	if err != nil {
		return "", "", err
	}
	defer certFile.Close()

	keyFile, err := os.CreateTemp("", "fuego-test-key-")
	if err != nil {
		return "", "", err
	}
	defer keyFile.Close()

	if _, err := certFile.Write(h.cert); err != nil {
		return "", "", err
	}

	if _, err := keyFile.Write(h.key); err != nil {
		return "", "", err
	}

	return certFile.Name(), keyFile.Name(), nil
}

func newTLSTestHelper() (*tlsTestHelper, error) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			Organization: []string{"Example Org"},
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(1 * time.Minute),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})

	privateKeyBytes, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: privateKeyBytes})
	return &tlsTestHelper{cert: certPEM, key: keyPEM}, nil
}

func TestFlow(t *testing.T) {
	newTestCtx := func(w *httptest.ResponseRecorder, r *http.Request) *netHttpContext[any, any] {
		return NewNetHTTPContext[any, any](
			BaseRoute{},
			w,
			r,
			readOptions{},
		)
	}

	t.Run("base", func(t *testing.T) {
		e := NewEngine()
		w := httptest.NewRecorder()
		ctx := newTestCtx(w, httptest.NewRequest("GET", "/", nil))
		Flow(e, ctx, testController)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, crlf(`{"ans":"Hello World"}`), w.Body.String())
	})
	t.Run("with nil return in ErrorHandler", func(t *testing.T) {
		e := NewEngine(WithErrorHandler(func(_ context.Context, err error) error { return nil }))
		w := httptest.NewRecorder()
		ctx := newTestCtx(w, httptest.NewRequest("GET", "/", nil))
		Flow(e, ctx, testControllerWithError)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, crlf(`null`), w.Body.String())
	})
	t.Run("ensure context is passed to ErrorHandler", func(t *testing.T) {
		var receivedCtx context.Context
		e := NewEngine(WithErrorHandler(func(ctx context.Context, err error) error {
			receivedCtx = ctx
			return nil
		}))
		w := httptest.NewRecorder()
		ctx := newTestCtx(w, httptest.NewRequest("GET", "/", nil))
		Flow(e, ctx, testControllerWithError)
		assert.Equal(t, ctx, receivedCtx)
	})
	t.Run("transformOut error on value receiver", func(t *testing.T) {
		e := NewEngine()
		tcs := []struct {
			accept           string
			expectedResponse string
		}{
			{
				accept:           "application/json",
				expectedResponse: crlf(`{"title":"Internal Server Error","status":500}`),
			},
			{
				accept:           "application/xml",
				expectedResponse: "<HTTPError><title>Internal Server Error</title><status>500</status></HTTPError>",
			},
			{
				accept:           "text/html",
				expectedResponse: "500 Internal Server Error",
			},
			{
				accept:           "application/x-yaml",
				expectedResponse: crlf("title: Internal Server Error\nstatus: 500"),
			},
			{
				accept:           "text/plain",
				expectedResponse: "500 Internal Server Error",
			},
		}
		for _, tc := range tcs {
			t.Run(fmt.Sprintf("Content Type %s", tc.accept), func(t *testing.T) {
				w := httptest.NewRecorder()
				r := httptest.NewRequest("GET", "/", nil)
				r.Header.Set("Accept", tc.accept)
				ctx := newTestCtx(w, r)
				Flow(e, ctx, testControllerWithOutTransformerOnValueReceiver)
				assert.Equal(t, http.StatusInternalServerError, w.Code)
				assert.Equal(t, tc.expectedResponse, w.Body.String())
			})
		}
	})

	t.Run("default headers are set", func(t *testing.T) {
		e := NewEngine()
		w := httptest.NewRecorder()
		ctx := newTestCtx(w, httptest.NewRequest("GET", "/", nil))
		Flow(e, ctx, testController)
		assert.Equal(t, "Fuego", w.Header().Get("X-Powered-By"))
		assert.NotEmpty(t, w.Header().Values("Server-Timing"))
	})

	t.Run("headers disabled with WithoutHeaders", func(t *testing.T) {
		e := NewEngine(WithoutFlowHeaders())
		w := httptest.NewRecorder()
		ctx := newTestCtx(w, httptest.NewRequest("GET", "/", nil))
		Flow(e, ctx, testController)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, crlf(`{"ans":"Hello World"}`), w.Body.String())
		assert.Empty(t, w.Header().Get("X-Powered-By"))
		assert.Empty(t, w.Header().Values("Server-Timing"))
		assert.Empty(t, w.Header().Get("Trailer"))
	})
}
