package main

import (
	"context"
	"embed"
	_ "embed"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"sync/atomic"

	"github.com/coalaura/plain"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

var Version = "dev"

var (
	config   *EchoConfig
	database *EchoDatabase
	vector   *VectorStore
	hub      *Hub

	usage atomic.Uint64
	count atomic.Uint64

	//go:embed public/*
	publicFs embed.FS

	errorHandler *ErrorHandler

	log = plain.New(plain.WithDate(plain.RFC3339Local))
)

func main() {
	log.Printf("Echo-Vault %s\n", Version)

	err := EnsureStorage()
	log.MustFail(err)

	public, err := getPublicFS()
	log.MustFail(err)

	log.Println("Loading config...")

	config, err = LoadConfig()
	log.MustFail(err)

	if AIEnabled {
		log.Println("Loading vector store...")

		vector, err = LoadVectorStore()
		log.MustFail(err)

		defer vector.Close()
	}

	log.Println("Preparing error handler...")

	errorHandler, err = NewErrorHandler()
	log.MustFail(err)

	log.Println("Connecting to database...")

	database, err = ConnectToDatabase()
	log.MustFail(err)

	defer database.Close()

	if handleTasks() {
		return
	}

	size, total, err := database.Verify()
	log.MustFail(err)

	err = StartBackupLoop()
	log.MustFail(err)

	usage.Add(size)
	count.Add(total)

	go database.Backfill(total)

	log.Println("Preparing router...")

	ctx, cancelHub := context.WithCancel(context.Background())
	defer cancelHub()

	hub = NewHub(ctx)

	go hub.Run()

	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Use(log.Middleware())

	r.Handle("/*", errorHandler.FileServer(http.FS(public)))

	r.Get("/info", infoHandler)
	r.Get("/verify", verifyHandler)

	r.Group(func(gr chi.Router) {
		gr.Use(authenticate)

		gr.Get("/echo", hub.Handle)

		gr.Get("/echo/{hash}", getEchoHandler)
		gr.Get("/echos/{page}", listEchosHandler)
		gr.Get("/query/{page}", queryEchosHandler)

		gr.Post("/upload", uploadHandler)
		gr.Patch("/echos/{hash}/favorite", toggleFavoriteHandler)
		gr.Delete("/echos/{hash}", deleteEchoHandler)
	})

	r.Get("/i/{hash}.{ext}", viewEchoHandler)

	r.Get("/not_found", errorHandler.Handler(http.StatusNotFound))
	r.NotFound(errorHandler.Handler(http.StatusNotFound))

	addr := config.Addr()

	server := &http.Server{
		Addr:    addr,
		Handler: r,
	}

	go func() {
		log.Printf("Listening at http://localhost%s/\n", addr)

		err = server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Warnln(err)
		}
	}()

	log.WaitForInterrupt()

	log.Warnln("Shutting down...")

	cancelHub()

	server.Close()
}

func getPublicFS() (fs.FS, error) {
	if Version == "dev" {
		return os.DirFS("public"), nil
	}

	return fs.Sub(publicFs, "public")
}
