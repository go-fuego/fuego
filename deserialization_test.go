package fuego

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type BodyTest struct {
	XMLName xml.Name `xml:"BodyTest"`
	A       string   `yaml:"A" xml:"A"`
	B       int      `yaml:"B" xml:"B"`
	C       bool     `yaml:"C" xml:"C"`
}

type WrongBody struct {
	XMLName xml.Name `xml:"WrongBody"`
	A       string   `yaml:"A" xml:"A"`
	B       int      `yaml:"B" xml:"B"`
}

type eofReader struct{}

func (r *eofReader) Read(b []byte) (int, error) {
	return 0, io.EOF
}

func TestReadJSON(t *testing.T) {
	inputStr := `{"A":"a","B":1,"C":true}`

	t.Run("ReadJSON", func(t *testing.T) {
		body, err := ReadJSON[BodyTest](context.Background(), strings.NewReader(inputStr))
		require.NoError(t, err)
		require.Equal(t, BodyTest{A: "a", B: 1, C: true}, body)
	})

	t.Run("error is EOF", func(t *testing.T) {
		body, err := ReadJSON[BodyTest](context.Background(), &eofReader{})
		require.NoError(t, err)
		require.Equal(t, BodyTest{A: "", B: 0, C: false}, body)
	})

	t.Run("cannot read invalid JSON", func(t *testing.T) {
		_, err := ReadJSON[BodyTest](context.Background(), strings.NewReader(`{`))
		require.ErrorAs(t, err, &BadRequestError{}, "Expected a BadRequestError")
	})

	t.Run("cannot deserialize JSON to wrong struct", func(t *testing.T) {
		_, err := ReadJSON[WrongBody](context.Background(), strings.NewReader(inputStr))
		require.ErrorAs(t, err, &BadRequestError{}, "Expected a BadRequestError")
	})
}

func TestReadYAML(t *testing.T) {
	inputStr := `
A: a
B: 1
C: true
`

	t.Run("ReadYAML", func(t *testing.T) {
		body, err := ReadYAML[BodyTest](context.Background(), bytes.NewReader([]byte(inputStr)))
		require.NoError(t, err)
		require.Equal(t, BodyTest{A: "a", B: 1, C: true}, body)
	})

	t.Run("cannot read invalid YAML", func(t *testing.T) {
		_, err := ReadYAML[BodyTest](context.Background(), bytes.NewReader([]byte(`a`)))
		require.ErrorAs(t, err, &BadRequestError{}, "Expected a BadRequestError")
	})

	t.Run("cannot deserialize YAML to wrong struct", func(t *testing.T) {
		_, err := ReadYAML[WrongBody](context.Background(), bytes.NewReader([]byte(inputStr)))
		require.ErrorAs(t, err, &BadRequestError{}, "Expected a BadRequestError")
	})
}

func TestReadXML(t *testing.T) {
	inputStr := `
<BodyTest>
	<A>a</A>
	<B>1</B>
	<C>true</C>
</BodyTest>
`

	t.Run("ReadXML", func(t *testing.T) {
		body, err := ReadXML[BodyTest](context.Background(), bytes.NewReader([]byte(inputStr)))
		require.NoError(t, err)
		require.Equal(t, BodyTest{
			XMLName: xml.Name{Local: "BodyTest"},
			A:       "a",
			B:       1,
			C:       true,
		}, body)
	})

	t.Run("cannot read invalid XML", func(t *testing.T) {
		_, err := ReadXML[BodyTest](context.Background(), bytes.NewReader([]byte("<")))
		require.ErrorAs(t, err, &BadRequestError{}, "Expected a BadRequestError")
	})

	t.Run("cannot deserialize XML to wrong struct", func(t *testing.T) {
		_, err := ReadXML[WrongBody](context.Background(), bytes.NewReader([]byte(inputStr)))
		require.ErrorAs(t, err, &BadRequestError{}, "Expected a BadRequestError")
	})
}

type errorReader int

func (errorReader) Read(_ []byte) (int, error) {
	return 0, errors.New("error")
}

func TestReadString(t *testing.T) {
	t.Run("read string", func(t *testing.T) {
		input := strings.NewReader(`string decoded as is`)
		_, err := ReadString[string](context.Background(), input)
		require.NoError(t, err)
	})

	t.Run("read string alias", func(t *testing.T) {
		type StringAlias string
		input := strings.NewReader(`string decoded as is`)
		_, err := ReadString[StringAlias](context.Background(), input)
		require.NoError(t, err)
	})

	t.Run("should return error if io.ReadAll return an error", func(t *testing.T) {
		type StringAlias string
		input := errorReader(0)
		_, err := ReadString[StringAlias](context.Background(), input)
		require.Error(t, err)
	})
}

func BenchmarkReadJSON(b *testing.B) {
	for b.Loop() {
		input := strings.NewReader(`{"A":"a","B":1,"C":true}`)
		_, err := ReadJSON[BodyTest](context.Background(), input)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadString(b *testing.B) {
	for b.Loop() {
		input := strings.NewReader(`string decoded as is`)
		_, err := ReadString[string](context.Background(), input)
		if err != nil {
			b.Fatal(err)
		}
	}
}

type BodyTestWithInTransformer struct {
	A string
	B int
}

func (t *BodyTestWithInTransformer) InTransform(context.Context) error {
	t.A = "transformed " + t.A
	return nil
}

var _ InTransformer = &BodyTestWithInTransformer{}

type BodyTestWithInTransformerError struct {
	A string
	B int
}

func (t *BodyTestWithInTransformerError) InTransform(context.Context) error {
	return errors.New("error happened!")
}

var _ InTransformer = &BodyTestWithInTransformerError{}

func TestInTransform(t *testing.T) {
	t.Run("ReadJSON", func(t *testing.T) {
		input := strings.NewReader(`{"A":"a", "B":1}`)
		body, err := ReadJSON[BodyTestWithInTransformer](context.Background(), input)
		require.NoError(t, err)
		require.Equal(t, BodyTestWithInTransformer{"transformed a", 1}, body)
	})
}

type transformableString string

func (t *transformableString) InTransform(context.Context) error {
	*t = "transformed " + *t
	return nil
}

var _ InTransformer = new(transformableString)

func TestInTransformString(t *testing.T) {
	t.Run("ReadString", func(t *testing.T) {
		input := strings.NewReader(`coucou`)
		body, err := ReadString[transformableString](context.Background(), input)
		require.NoError(t, err)
		require.Equal(t, transformableString("transformed coucou"), body)
	})
}

type transformableStringWithError string

func (t *transformableStringWithError) InTransform(context.Context) error {
	*t = "transformed " + *t
	return errors.New("error happened!")
}

var _ InTransformer = new(transformableStringWithError)

func TestInTransformStringWithError(t *testing.T) {
	t.Run("ReadString", func(t *testing.T) {
		input := strings.NewReader(`coucou`)
		body, err := ReadString[transformableStringWithError](context.Background(), input)
		require.ErrorAs(t, err, &BadRequestError{}, "Expected a BadRequestError")
		require.Equal(t, transformableStringWithError("transformed coucou"), body)
	})
}

func TestReadURLEncoded(t *testing.T) {
	t.Run("read urlencoded", func(t *testing.T) {
		input := strings.NewReader(`A=a&B=1&C=true`)
		r := httptest.NewRequest("POST", "/", input)
		r.Header.Add("Content-Type", "application/x-www-form-urlencoded")
		res, err := ReadURLEncoded[BodyTest](r)
		require.NoError(t, err)
		require.Equal(t, BodyTest{A: "a", B: 1, C: true}, res)
	})

	t.Run("read urlencoded with type error", func(t *testing.T) {
		input := strings.NewReader(`A=a&B=wrongtype&C=true`)
		r := httptest.NewRequest("POST", "/", input)
		r.Header.Add("Content-Type", "application/x-www-form-urlencoded")
		res, err := ReadURLEncoded[BodyTest](r)
		require.Error(t, err)
		require.Equal(t, BodyTest{A: "a", B: 0, C: true}, res)
	})

	t.Run("read urlencoded with transform error", func(t *testing.T) {
		input := strings.NewReader(`A=a&B=9`)
		r := httptest.NewRequest("POST", "/", input)
		r.Header.Add("Content-Type", "application/x-www-form-urlencoded")
		res, err := ReadURLEncoded[BodyTestWithInTransformerError](r)
		require.Error(t, err)
		require.ErrorAs(t, err, &BadRequestError{}, "Expected a BadRequestError")
		require.Equal(t, BodyTestWithInTransformerError{"a", 9}, res)
	})

	t.Run("read invalid semicolon separator in query", func(t *testing.T) {
		r := httptest.NewRequest("POST", "/", nil)
		r.URL.RawQuery = ";invalid;"
		r.Header.Add("Content-Type", "application/x-www-form-urlencoded")
		_, err := ReadURLEncoded[any](r)
		require.Error(t, err)
	})
}

func TestReadURLEncodedMultipart(t *testing.T) {
	newRequest := func(t *testing.T) *http.Request {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		require.NoError(t, form.WriteField("A", "a"))
		require.NoError(t, form.WriteField("B", "1"))
		file, err := form.CreateFormFile("upload", "hello.txt")
		require.NoError(t, err)
		_, err = file.Write([]byte("Hello World"))
		require.NoError(t, err)
		require.NoError(t, form.Close())

		r := httptest.NewRequest(http.MethodPost, "/", &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		return r
	}

	t.Run("reads the fields and leaves the files to the controller", func(t *testing.T) {
		r := newRequest(t)
		res, err := ReadURLEncoded[BodyTest](r)
		require.NoError(t, err)
		require.Equal(t, BodyTest{A: "a", B: 1}, res)

		file, header, err := r.FormFile("upload")
		require.NoError(t, err)
		require.Equal(t, "hello.txt", header.Filename)
		content, err := io.ReadAll(file)
		require.NoError(t, err)
		require.Equal(t, "Hello World", string(content))
	})

	t.Run("reports a body that is not multipart as a bad request", func(t *testing.T) {
		r := newRequest(t)
		r.Header.Set("Content-Type", "multipart/form-data")
		_, err := ReadURLEncoded[BodyTest](r)
		require.ErrorAs(t, err, &BadRequestError{})
	})
}

func TestMultipartTemporaryFiles(t *testing.T) {
	newRequest := func(t *testing.T) *http.Request {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		require.NoError(t, form.WriteField("A", "a"))
		file, err := form.CreateFormFile("upload", "large.bin")
		require.NoError(t, err)
		_, err = file.Write(make([]byte, maxMultipartMemory+1))
		require.NoError(t, err)
		require.NoError(t, form.Close())

		r := httptest.NewRequest(http.MethodPost, "/", &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		return r
	}

	t.Run("are removed after the controller", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("TMPDIR", dir)

		s := NewServer(WithMaxBodySize(64 << 20))
		Post(s, "/", func(c ContextWithBody[BodyTest]) (string, error) {
			_, err := c.Body()
			files, _ := os.ReadDir(dir)
			require.Len(t, files, 1)
			return "ok", err
		})
		w := httptest.NewRecorder()
		s.Mux.ServeHTTP(w, newRequest(t))
		require.Equal(t, http.StatusOK, w.Code)

		files, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Empty(t, files)
	})

	t.Run("that cannot be written are not a bad request", func(t *testing.T) {
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
		_, err := ReadURLEncoded[BodyTest](newRequest(t))
		require.Error(t, err)
		require.NotErrorAs(t, err, &BadRequestError{})
	})
}

type namedSerDes struct {
	SerDes
	name string
}

func TestFindContentTypeSerDes(t *testing.T) {
	serDes := map[string]SerDes{
		"application/vnd.a":            namedSerDes{name: "a"},
		"application/vnd.a; version=2": namedSerDes{name: "2"},
		"application/vnd.MyCo":         namedSerDes{name: "m"},
	}
	for contentType, name := range map[string]string{
		"application/vnd.a":                   "a",
		"application/vnd.a; charset=utf-8":    "a",
		"Application/vnd.A;charset=utf-8":     "a",
		"application/vnd.a; version=2":        "2",
		"application/vnd.MyCo; charset=utf-8": "m",
	} {
		found, ok := findContentTypeSerDes(serDes, contentType)
		require.True(t, ok, contentType)
		require.Equal(t, namedSerDes{name: name}, found, contentType)
	}
	_, ok := findContentTypeSerDes(serDes, "application/json")
	require.False(t, ok)
}

func TestConvertSQLNullString(t *testing.T) {
	t.Run("can convert sql.NullString", func(t *testing.T) {
		v := convertSQLNullString("test")
		require.Equal(t, "test", v.Interface().(sql.NullString).String)
	})
}

func TestConvertSQLNullBool(t *testing.T) {
	t.Run("convert sql.NullBool", func(t *testing.T) {
		v := convertSQLNullBool("false")
		require.False(t, v.Interface().(sql.NullBool).Bool)
	})

	t.Run("cannot convert sql.NullBool", func(t *testing.T) {
		v := convertSQLNullBool("hello")
		require.Equal(t, reflect.Value{}, v)
	})
}
