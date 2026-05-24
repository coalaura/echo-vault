package main

import (
	"bytes"
	"net/http"
	"text/template"
)

func handle200(name, source, host, version string) http.HandlerFunc {
	tmpl, err := template.New(name).Parse(source)
	log.MustFail(err)

	var buf bytes.Buffer

	err = tmpl.Execute(&buf, map[string]string{
		"host":    host,
		"version": version,
	})

	log.MustFail(err)

	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)

		w.Write(buf.Bytes())
	}
}

func handle404(name, source, host, version string) http.HandlerFunc {
	tmpl, err := template.New(name).Parse(source)
	log.MustFail(err)

	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)

		tmpl.Execute(w, map[string]string{
			"host":    host,
			"version": version,
			"path":    r.URL.Path,
		})
	}
}
