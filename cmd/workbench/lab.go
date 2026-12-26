package main

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"

	"cs-workbench/internal/ai"
	"cs-workbench/internal/cscli"
	"cs-workbench/internal/files"
	"cs-workbench/internal/runs"
	"cs-workbench/web"
)

var fragments = template.Must(template.New("").Funcs(template.FuncMap{
	"deref": func(b *bool) bool { return b != nil && *b },
}).ParseFS(web.FS, "templates/result.html"))

type lab struct {
	mu    *sync.Mutex
	files files.Store
	runs  runs.Store
}

func (l lab) sources() []string {
	var out []string
	for _, kind := range []string{"parser", "scenario"} {
		for _, name := range l.files.List(kind) {
			content, _ := l.files.Read(kind, name)
			out = append(out, "# "+kind+": "+name+"\n"+content)
		}
	}
	return out
}

// test runs explain and logs the result. The caller holds l.mu.
func (l lab) test(ctx context.Context, c runs.Case) (runs.Result, error) {
	r := runs.Result{ID: runs.NewID(), Time: time.Now().UTC(), CaseID: c.ID,
		Line: c.Line, Type: c.Type, Rev: runs.Rev(l.sources())}
	out, err := cscli.Explain(ctx, c.Line, c.Type)
	r.Output = out
	if err != nil {
		r.Error = err.Error()
	}
	if len(c.Expect) > 0 {
		r.Missing = runs.Missing(out, c.Expect)
		pass := err == nil && len(r.Missing) == 0
		r.Pass = &pass
	}
	return r, l.runs.Append(r)
}

func render(c fiber.Ctx, name string, data any) error {
	var b bytes.Buffer
	if err := fragments.ExecuteTemplate(&b, name, data); err != nil {
		return err
	}
	c.Type("html", "utf-8")
	return c.Send(b.Bytes())
}

func fail(c fiber.Ctx, err error) error {
	return render(c, "message", "ERROR: "+err.Error())
}

func input(c fiber.Ctx) runs.Case {
	return runs.Case{
		Line: strings.TrimRight(c.FormValue("line"), "\r\n"),
		Type: c.FormValue("type"),
		Expect: strings.FieldsFunc(c.FormValue("expect"), func(r rune) bool {
			return r == ',' || r == ' '
		}),
	}
}

func (l lab) routes(app *fiber.App) {
	view := func(c fiber.Ctx, r runs.Result) error {
		return render(c, "result", map[string]any{"R": r, "AI": ai.Enabled()})
	}

	app.Post("/explain", func(c fiber.Ctx) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		r, err := l.test(c.Context(), input(c))
		if err != nil {
			return fail(c, err)
		}
		return view(c, r)
	})

	app.Post("/cases", func(c fiber.Ctx) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		in := input(c)
		if in.Line == "" || len(in.Line) > 16*1024 || len(in.Expect) == 0 {
			return render(c, "message", "A case needs a log line and at least one expected name.")
		}
		if err := l.runs.AddCase(in); err != nil {
			return fail(c, err)
		}
		c.Set("HX-Refresh", "true")
		return c.SendString("")
	})

	app.Post("/cases/delete", func(c fiber.Ctx) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		if err := l.runs.DeleteCase(c.FormValue("id")); err != nil {
			return fail(c, err)
		}
		c.Set("HX-Refresh", "true")
		return c.SendString("")
	})

	app.Post("/cases/run", func(c fiber.Ctx) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		cases, err := l.runs.Cases()
		if err != nil {
			return fail(c, err)
		}
		var results []runs.Result
		passed := 0
		for _, tc := range cases {
			r, err := l.test(c.Context(), tc)
			if err != nil {
				return fail(c, err)
			}
			if r.Pass != nil && *r.Pass {
				passed++
			}
			results = append(results, r)
		}
		return render(c, "summary", map[string]any{
			"Title":   fmt.Sprintf("%d of %d passed", passed, len(results)),
			"Results": results,
		})
	})

	app.Get("/results/:id", func(c fiber.Ctx) error {
		l.mu.Lock()
		defer l.mu.Unlock()
		r, err := l.runs.Find(c.Params("id"))
		if err != nil {
			return fail(c, err)
		}
		return view(c, r)
	})

	app.Get("/results.jsonl", func(c fiber.Ctx) error {
		c.Attachment("results.jsonl")
		return c.SendFile(l.runs.LogPath())
	})

	app.Post("/ai", func(c fiber.Ctx) error {
		// Hold the lock only while reading, not while the model answers.
		l.mu.Lock()
		r, err := l.runs.Find(c.FormValue("id"))
		sources := l.sources()
		l.mu.Unlock()
		if err != nil {
			return fail(c, err)
		}
		prompt := fmt.Sprintf("Log type: %s\nLog line: %s\nMissing: %v\n\nExplain output:\n%s\n\nMy current YAML:\n%s",
			r.Type, r.Line, r.Missing, r.Output, strings.Join(sources, "\n---\n"))
		answer, err := ai.Ask(c.Context(), prompt)
		if err != nil {
			return fail(c, err)
		}
		return render(c, "message", answer)
	})
}
