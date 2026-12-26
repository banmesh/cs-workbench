package main

import (
	"bytes"
	"context"
	"html/template"
	"io/fs"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"

	"cs-workbench/internal/auth"
	"cs-workbench/internal/cscli"
	"cs-workbench/internal/files"
	"cs-workbench/internal/runs"
	"cs-workbench/web"
)

const dataDir = "/var/lib/workbench"

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a, err := auth.New(ctx)
	cancel()
	if err != nil {
		log.Fatal("auth: ", err)
	}

	store := files.Store{Root: "/etc/crowdsec"}
	tpl := template.Must(template.ParseFS(web.FS, "templates/index.html"))
	assets, err := fs.Sub(web.FS, "static")
	if err != nil {
		log.Fatal(err)
	}
	var mu sync.Mutex // one crowdsec command or file write at a time

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	l := lab{mu: &mu, files: store, runs: runs.Store{Dir: dataDir}}

	app := fiber.New(fiber.Config{BodyLimit: 256 * 1024})
	app.Use(func(c fiber.Ctx) error {
		c.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		c.Set("X-Content-Type-Options", "nosniff")
		return c.Next()
	})
	app.Use("/static", static.New("", static.Config{FS: assets}))
	app.Get("/login", a.Login)
	app.Get("/callback", a.Callback)
	app.Use(a.Require)

	app.Get("/", func(c fiber.Ctx) error {
		data := map[string]any{
			"CSRF":      c.Locals("csrf"),
			"Parsers":   store.List("parser"),
			"Scenarios": store.List("scenario"),
			"Kind":      c.Query("kind"),
			"Name":      c.Query("name"),
		}
		if name := c.Query("name"); name != "" {
			content, err := store.Read(c.Query("kind"), name)
			if err != nil {
				return fiber.ErrNotFound
			}
			data["Content"] = content
		}
		cases, err := l.runs.Cases()
		if err != nil {
			return err
		}
		history, err := l.runs.Recent(20)
		if err != nil {
			return err
		}
		data["Cases"], data["History"] = cases, history
		var b bytes.Buffer
		if err := tpl.Execute(&b, data); err != nil {
			return err
		}
		c.Type("html", "utf-8")
		return c.Send(b.Bytes())
	})

	// htmx only swaps 2xx responses, so command errors return 200 with text.
	reply := func(c fiber.Ctx, out string, err error) error {
		if err != nil {
			out += "\nERROR: " + err.Error()
		}
		c.Type("html", "utf-8")
		return c.SendString(template.HTMLEscapeString(out))
	}

	l.routes(app)
	app.Post("/save", func(c fiber.Ctx) error {
		mu.Lock()
		defer mu.Unlock()
		content := strings.ReplaceAll(c.FormValue("content"), "\r\n", "\n")
		out, err := store.Save(c.FormValue("kind"), c.FormValue("name"), content, func() (string, error) {
			return cscli.Validate(c.Context())
		})
		if err == nil {
			out += "\nSaved."
		}
		return reply(c, out, err)
	})
	app.Post("/reload", func(c fiber.Ctx) error {
		mu.Lock()
		defer mu.Unlock()
		return reply(c, "Reload signal sent.", cscli.Reload())
	})

	log.Fatal(app.Listen(":8081"))
}
