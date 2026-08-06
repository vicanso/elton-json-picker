// MIT License

// Copyright (c) 2020 Tree Xie

// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:

// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.

// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

package jsonpicker

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/vicanso/elton/v2"
	"github.com/vicanso/hes"
)

func TestDefaultValidate(t *testing.T) {
	assert := assert.New(t)
	resp := httptest.NewRecorder()
	c := elton.NewContext(resp, nil)
	assert.False(defaultValidate(c), "nil body buffer should return false")

	c.BodyBuffer = bytes.NewBufferString("")
	assert.False(defaultValidate(c), "empty body buffer should return false")

	c.BodyBuffer = bytes.NewBufferString(`{"name":"tree.xie"}`)
	// StatusCode 0 is treated as OK (elton writes 200)
	assert.False(defaultValidate(c), "missing json content-type should return false")

	c.StatusCode = 400
	c.SetHeader(elton.HeaderContentType, elton.MIMEApplicationJSON)
	assert.False(defaultValidate(c), "status code >= 300 should return false")

	c.StatusCode = 100
	assert.False(defaultValidate(c), "status code < 200 should return false")

	c.StatusCode = 200
	assert.True(defaultValidate(c), "json 2xx should return true")

	c.StatusCode = 0
	assert.True(defaultValidate(c), "unset status with json should return true")
}

func TestParseFields(t *testing.T) {
	assert := assert.New(t)

	paths, omit := parseFields("a,b,c")
	assert.False(omit)
	assert.Equal([]string{"a", "b", "c"}, paths)

	paths, omit = parseFields("-password")
	assert.True(omit)
	assert.Equal([]string{"password"}, paths)

	paths, omit = parseFields("-a,b, c")
	assert.True(omit)
	assert.Equal([]string{"a", "b", "c"}, paths)

	paths, omit = parseFields(" profile.city , books.*.title ")
	assert.False(omit)
	assert.Equal([]string{"profile.city", "books.*.title"}, paths)

	paths, omit = parseFields(",,")
	assert.False(omit)
	assert.Empty(paths)

	paths, omit = parseFields("-")
	assert.True(omit)
	assert.Empty(paths)
}

func TestNewPanicsWithoutField(t *testing.T) {
	assert := assert.New(t)
	assert.Panics(func() {
		New(Config{})
	})
}

func TestJSONPicker(t *testing.T) {
	t.Run("no field", func(t *testing.T) {
		assert := assert.New(t)
		req := httptest.NewRequest("GET", "/users/me", nil)
		c := elton.NewContext(httptest.NewRecorder(), req)
		original := `{"name":"tree.xie","type":"vip"}`
		c.BodyBuffer = bytes.NewBufferString(original)
		c.SetHeader(elton.HeaderContentType, elton.MIMEApplicationJSON)
		c.Next = func() error { return nil }

		err := NewDefault("fields")(c)
		assert.NoError(err)
		assert.Equal(original, c.BodyBuffer.String())
	})

	t.Run("next error", func(t *testing.T) {
		assert := assert.New(t)
		req := httptest.NewRequest("GET", "/users/me?fields=name", nil)
		c := elton.NewContext(httptest.NewRecorder(), req)
		want := errors.New("upstream")
		c.Next = func() error { return want }

		err := NewDefault("fields")(c)
		assert.Equal(want, err)
	})

	t.Run("pick and omit", func(t *testing.T) {
		genContext := func(url string) *elton.Context {
			req := httptest.NewRequest("GET", url, nil)
			resp := httptest.NewRecorder()
			c := elton.NewContext(resp, req)
			m := map[string]any{
				"_x": "abcd",
				"i":  1,
				"f":  1.12,
				"s":  "\"abc",
				"b":  false,
				"arr": []any{
					1,
					"2",
					true,
				},
				"m": map[string]any{
					"a": 1,
					"b": "2",
					"c": false,
				},
				"null": nil,
			}
			buf, _ := json.Marshal(m)
			c.BodyBuffer = bytes.NewBuffer(buf)
			c.StatusCode = 200
			c.Next = func() error { return nil }
			c.SetHeader(elton.HeaderContentType, elton.MIMEApplicationJSON)
			return c
		}

		fn := New(Config{Field: "fields"})

		t.Run("pick fields", func(t *testing.T) {
			assert := assert.New(t)
			c := genContext("/users/me?fields=i,f,s,b,arr,m,null,xx")
			err := fn(c)
			assert.NoError(err)
			// path Pick keeps whole subtrees and preserves key order of the input
			assert.JSONEq(`{
				"i":1,
				"f":1.12,
				"s":"\"abc",
				"b":false,
				"arr":[1,"2",true],
				"m":{"a":1,"b":"2","c":false},
				"null":null
			}`, c.BodyBuffer.String())
		})

		t.Run("omit fields", func(t *testing.T) {
			assert := assert.New(t)
			c := genContext("/users/me?fields=-_x")
			err := fn(c)
			assert.NoError(err)
			assert.JSONEq(`{
				"i":1,
				"f":1.12,
				"s":"\"abc",
				"b":false,
				"arr":[1,"2",true],
				"m":{"a":1,"b":"2","c":false},
				"null":null
			}`, c.BodyBuffer.String())
		})
	})

	t.Run("nested path pick", func(t *testing.T) {
		assert := assert.New(t)
		req := httptest.NewRequest("GET", "/?fields=profile.city,books.*.title", nil)
		c := elton.NewContext(httptest.NewRecorder(), req)
		c.BodyBuffer = bytes.NewBufferString(`{
			"name":"tree.xie",
			"profile":{"city":"GZ","secret":"s"},
			"books":[{"title":"t","secret":"s"}]
		}`)
		c.SetHeader(elton.HeaderContentType, elton.MIMEApplicationJSON)
		c.Next = func() error { return nil }

		err := NewDefault("fields")(c)
		assert.NoError(err)
		assert.JSONEq(`{
			"profile":{"city":"GZ"},
			"books":[{"title":"t"}]
		}`, c.BodyBuffer.String())
	})

	t.Run("mode keys", func(t *testing.T) {
		assert := assert.New(t)
		req := httptest.NewRequest("GET", "/?fields=name,profile,city", nil)
		c := elton.NewContext(httptest.NewRecorder(), req)
		c.BodyBuffer = bytes.NewBufferString(`{
			"name":"tree.xie",
			"profile":{"city":"GZ","secret":"s"},
			"extra":1
		}`)
		c.SetHeader(elton.HeaderContentType, elton.MIMEApplicationJSON)
		c.Next = func() error { return nil }

		err := New(Config{Field: "fields", Mode: ModeKeys})(c)
		assert.NoError(err)
		// PickKeys: nested city kept because name+ancestor profile are listed
		assert.JSONEq(`{
			"name":"tree.xie",
			"profile":{"city":"GZ"}
		}`, c.BodyBuffer.String())
	})

	t.Run("invalid json returns hes error", func(t *testing.T) {
		assert := assert.New(t)
		req := httptest.NewRequest("GET", "/?fields=name", nil)
		c := elton.NewContext(httptest.NewRecorder(), req)
		c.BodyBuffer = bytes.NewBufferString(`not-json`)
		c.SetHeader(elton.HeaderContentType, elton.MIMEApplicationJSON)
		c.Next = func() error { return nil }

		err := NewDefault("fields")(c)
		assert.Error(err)
		he, ok := hes.As(err)
		assert.True(ok)
		assert.Equal(errCategory, he.Category)
	})

	t.Run("skipper", func(t *testing.T) {
		assert := assert.New(t)
		req := httptest.NewRequest("GET", "/?fields=name", nil)
		c := elton.NewContext(httptest.NewRecorder(), req)
		original := `{"name":"x","skip":true}`
		c.BodyBuffer = bytes.NewBufferString(original)
		c.SetHeader(elton.HeaderContentType, elton.MIMEApplicationJSON)
		c.Next = func() error { return nil }

		err := New(Config{
			Field:   "fields",
			Skipper: func(*elton.Context) bool { return true },
		})(c)
		assert.NoError(err)
		assert.Equal(original, c.BodyBuffer.String())
	})
}
