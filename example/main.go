package main

import (
	"github.com/vicanso/elton/v2"
	"github.com/vicanso/elton/v2/middleware"

	jp "github.com/vicanso/elton-json-picker/v2"
)

func main() {
	e := elton.New()

	// Outer: json picker (rewrites BodyBuffer on the way out)
	// Inner: responder (Body → BodyBuffer + Content-Type)
	e.Use(jp.NewDefault("_fields"))
	e.Use(middleware.NewDefaultResponder())

	// http://127.0.0.1:3000/?_fields=foo,id
	// http://127.0.0.1:3000/?_fields=-price
	// http://127.0.0.1:3000/?_fields=profile.city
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
