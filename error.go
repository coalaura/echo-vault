package main

import (
	"bytes"
	"html/template"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/coalaura/lock"
)

type ErrorHandler struct {
	host   string
	tmpl   *template.Template
	cached *lock.SingleFlightMap[int, http.HandlerFunc]
}

func NewErrorHandler() (*ErrorHandler, error) {
	html, err := publicFs.ReadFile("public/error.html")
	if err != nil {
		return nil, err
	}

	tmpl, err := template.New("error").Parse(string(html))
	if err != nil {
		return nil, err
	}

	return &ErrorHandler{
		host:   config.Host(),
		tmpl:   tmpl,
		cached: lock.NewSingleFlightMap[int, http.HandlerFunc](),
	}, nil
}

func (e *ErrorHandler) Handler(code int) http.HandlerFunc {
	handler, _ := e.cached.GetOrFill(code, func() (http.HandlerFunc, error) {
		text := http.StatusText(code)

		var buf bytes.Buffer

		err := e.tmpl.Execute(&buf, map[string]any{
			"host":    e.host,
			"version": Version,
			"code":    code,
			"name":    text,
		})

		if err != nil {
			log.Warnln(err)

			return func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/plain")
				w.WriteHeader(code)

				w.Write([]byte(text))
			}, nil
		}

		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(code)

			w.Write(buf.Bytes())
		}, nil
	})

	return handler
}

func (e *ErrorHandler) Handle(w http.ResponseWriter, code int) {
	e.Handler(code)(w, nil)
}

func (e *ErrorHandler) FileServer(root http.FileSystem) http.Handler {
	fs := http.FileServer(root)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upath := r.URL.Path
		if !strings.HasPrefix(upath, "/") {
			upath = "/" + upath

			r.URL.Path = upath
		}

		upath = path.Clean(upath)

		file, err := root.Open(upath)
		if err != nil && os.IsNotExist(err) {
			e.Handle(w, http.StatusNotFound)

			return
		}

		if err == nil {
			file.Close()
		}

		fs.ServeHTTP(w, r)
	})
}
