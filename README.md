# elton-json-picker

[![license](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/vicanso/elton-json-picker/blob/master/LICENSE)
[![Build Status](https://github.com/vicanso/elton-json-picker/workflows/Test/badge.svg)](https://github.com/vicanso/elton-json-picker/actions)

JSON field picker middleware for [elton](https://github.com/vicanso/elton) v2. Clients select response fields via a query parameter (sparse fieldsets), powered by [superjson](https://github.com/vicanso/superjson).

## Install

```bash
go get github.com/vicanso/elton-json-picker/v2
```

Requires Go 1.24+.

## Quick start

```go
package main

import (
	"github.com/vicanso/elton/v2"
	"github.com/vicanso/elton/v2/middleware"

	jp "github.com/vicanso/elton-json-picker/v2"
)

func main() {
	e := elton.New()

	// Onion model: on the way out, responder writes Body → BodyBuffer,
	// then json-picker rewrites BodyBuffer.
	e.Use(jp.NewDefault("_fields"))
	e.Use(middleware.NewDefaultResponder())

	e.GET("/", func(c *elton.Context) error {
		c.Body = map[string]any{
			"foo":   "bar",
			"id":    1,
			"price": 1.21,
			"profile": map[string]any{
				"city":   "GZ",
				"secret": "s",
			},
		}
		return nil
	})

	if err := e.ListenAndServe(":3000"); err != nil {
		panic(err)
	}
}
```

Examples:

| Request | Result |
| --- | --- |
| `/?_fields=foo,id` | `{"foo":"bar","id":1}` |
| `/?_fields=-price` | omits `price` |
| `/?_fields=profile.city` | `{"profile":{"city":"GZ"}}` |
| `/?_fields=**.secret` | only `secret` fields (with ancestors) |

## Query syntax

Default mode is **path-based** (`superjson.Pick` / `Omit`):

- Comma-separated paths: `a,b,profile.city`
- `*` matches one segment; `**` matches zero or more
- Escape a literal dot in a key with `\.`
- If the **first** selector starts with `-`, switch to omit and strip that `-` (e.g. `-password,internal`)

Key-wide mode (match field names at every depth):

```go
e.Use(jp.New(jp.Config{
	Field: "_fields",
	Mode:  jp.ModeKeys,
}))
```

## Config

```go
type Config struct {
	Field    string         // query parameter name (required)
	Mode     Mode           // ModePath (default) or ModeKeys
	Validate Validate       // optional; default checks body / 2xx / json Content-Type
	Skipper  elton.Skipper  // optional
}
```

Transform errors (invalid JSON, bad path, etc.) are wrapped with `hes` category `elton-json-picker`.

## Middleware order

Json picker rewrites `c.BodyBuffer`. Place it **outside** the responder in `Use` order so that on the response path the responder materializes `Body` first, then the picker filters the buffer:

```go
e.Use(jp.NewDefault("_fields"))           // outer
e.Use(middleware.NewDefaultResponder()) // inner
```

If handlers already set `BodyBuffer` (and `Content-Type`) themselves, responder is optional.

## Breaking changes (v2)

- Module path: `github.com/vicanso/elton-json-picker/v2`
- Depends on `github.com/vicanso/elton/v2` and `superjson` v1.1.0+ (path-first API)
- Default matching is path-based; nested paths work out of the box
- Superjson errors are returned instead of being ignored
- Go 1.24+
