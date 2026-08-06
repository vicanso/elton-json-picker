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

// Package jsonpicker is an elton middleware that picks or omits fields from
// JSON response bodies based on a query parameter (sparse fieldsets).
//
// Query syntax (default path mode):
//
//	?_fields=foo,id                 keep only foo and id (whole subtrees)
//	?_fields=profile.city           nested path
//	?_fields=books.*.title          wildcard segment
//	?_fields=**.secret              multi-segment wildcard
//	?_fields=-password,-internal    omit listed paths (leading '-' on first item)
//
// Use Config.Mode = ModeKeys for key-wide PickKeys/OmitKeys matching at every depth.
package jsonpicker

import (
	"bytes"
	"errors"
	"strings"

	"github.com/vicanso/elton/v2"
	"github.com/vicanso/hes"
	sj "github.com/vicanso/superjson"
)

const errCategory = "elton-json-picker"

// Mode controls how field selectors are interpreted.
type Mode int

const (
	// ModePath uses superjson path-based Pick/Omit (default).
	// A matched path keeps its whole subtree; supports *, **, and escaped dots.
	ModePath Mode = iota
	// ModeKeys uses superjson PickKeys/OmitKeys: match by field name at every depth.
	ModeKeys
)

// Validate decides whether the response body should be transformed.
type Validate func(*elton.Context) bool

// Config is the json picker middleware configuration.
type Config struct {
	// Field is the query parameter name (required), e.g. "_fields".
	Field string
	// Mode is the field matching mode. Default ModePath.
	Mode Mode
	// Validate checks whether the response should be picked.
	// Default: non-empty body, 2xx (or unset) status, Content-Type contains "json".
	Validate Validate
	// Skipper skips this middleware when it returns true.
	Skipper elton.Skipper
}

var defaultValidate = func(c *elton.Context) bool {
	if c.BodyBuffer == nil || c.BodyBuffer.Len() == 0 {
		return false
	}
	// StatusCode 0 means "not set" and will be written as 200 by elton.
	if c.StatusCode != 0 && (c.StatusCode < 200 || c.StatusCode >= 300) {
		return false
	}
	ct := c.GetHeader(elton.HeaderContentType)
	return strings.Contains(ct, "json")
}

// NewDefault creates a json picker middleware for the given query field name.
func NewDefault(field string) elton.Handler {
	return New(Config{Field: field})
}

// New creates a json picker middleware.
func New(config Config) elton.Handler {
	if config.Field == "" {
		panic(errors.New("json picker requires Config.Field"))
	}
	skipper := config.Skipper
	if skipper == nil {
		skipper = elton.DefaultSkipper
	}
	validate := config.Validate
	if validate == nil {
		validate = defaultValidate
	}
	mode := config.Mode

	return func(c *elton.Context) error {
		if skipper(c) {
			return c.Next()
		}

		fields := c.QueryParam(config.Field)
		if err := c.Next(); err != nil {
			return err
		}

		if fields == "" || !validate(c) {
			return nil
		}

		paths, omit := parseFields(fields)
		if len(paths) == 0 {
			return nil
		}

		buf, err := transform(c.BodyBuffer.Bytes(), mode, omit, paths)
		if err != nil {
			return hes.Wrap(err, hes.WithCategory(errCategory))
		}
		c.BodyBuffer = bytes.NewBuffer(buf)
		return nil
	}
}

// parseFields splits a comma-separated field list.
// If the first non-empty item starts with '-', omit mode is selected and the
// leading '-' is stripped from that item (legacy: ?fields=-password).
func parseFields(raw string) (paths []string, omit bool) {
	parts := strings.Split(raw, ",")
	paths = make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len(paths) == 0 && strings.HasPrefix(p, "-") {
			omit = true
			p = strings.TrimSpace(p[1:])
			if p == "" {
				continue
			}
		}
		paths = append(paths, p)
	}
	return paths, omit
}

func transform(body []byte, mode Mode, omit bool, paths []string) ([]byte, error) {
	switch mode {
	case ModeKeys:
		if omit {
			return sj.OmitKeys(body, paths...)
		}
		return sj.PickKeys(body, paths...)
	default: // ModePath
		if omit {
			return sj.Omit(body, paths...)
		}
		return sj.Pick(body, paths...)
	}
}
