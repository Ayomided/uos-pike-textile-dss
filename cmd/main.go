package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/catalogue"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
	"adediiji.uk/uos-pike-textile-dss/internal/service"
	"adediiji.uk/uos-pike-textile-dss/internal/store"
	"adediiji.uk/uos-pike-textile-dss/internal/web"
	rulesdata "adediiji.uk/uos-pike-textile-dss/rules"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "serve":
		os.Exit(serve())
	case "check-rules":
		os.Exit(checkRules(os.Args[2:]))
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: pike serve | pike check-rules [dir] | pike gen-history [file]")
	os.Exit(2)
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func serve() int {
	var log *slog.Logger
	if env("PIKE_LOG", "json") == "text" {
		log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	} else {
		log = slog.New(slog.NewJSONHandler(os.Stderr, nil))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	secret := []byte(os.Getenv("PIKE_SESSION_SECRET"))
	if len(secret) == 0 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			log.Error("secret", "err", err)
			return 1
		}
		log.Warn("PIKE_SESSION_SECRET is not set: using a random secret, so sign-ins end when the server restarts")
	}

	st, err := store.Open(ctx, env("PIKE_DB", "pike.db"))
	if err != nil {
		log.Error("open database", "err", err)
		return 1
	}
	defer st.Close()
	cat, err := catalogue.LoadColours()
	if err != nil {
		log.Error("colours", "err", err)
		return 1
	}
	svc := service.New(st, cat, time.Now, log)
	if err := svc.Seed(ctx, rulesdata.FS, "v1", service.DemoUsers()); err != nil {
		log.Error("seed", "err", err)
		return 1
	}
	srv, err := web.New(svc, web.Config{Secret: secret, Secure: os.Getenv("PIKE_SECURE_COOKIES") == "1"})
	if err != nil {
		log.Error("web", "err", err)
		return 1
	}
	hs := &http.Server{
		Addr: env("PIKE_ADDR", ":8080"), Handler: srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
	}
	go func() {
		<-ctx.Done()
		sc, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = hs.Shutdown(sc)
	}()
	log.Info("listening", "addr", hs.Addr)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("serve", "err", err)
		return 1
	}
	return 0
}

func checkRules(args []string) int {
	var (
		set *rules.Set
		err error
	)
	if len(args) > 0 {
		set, err = rules.LoadDir(args[0])
	} else {
		set, err = rules.Load(rulesdata.FS, "v1")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	issues := rules.Validate(set)
	for _, i := range issues {
		fmt.Println(i)
	}
	if rules.HasErrors(issues) {
		return 1
	}
	fmt.Printf("rule set %s is valid (%d warnings)\n", set.Version(), len(issues))
	return 0
}
