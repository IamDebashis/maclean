// Maclean shows what uses the space on a Mac and lets the user delete it.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/IamDebashis/maclean/internal/remove"
	"github.com/IamDebashis/maclean/internal/scan"
	"github.com/IamDebashis/maclean/internal/server"
	"github.com/IamDebashis/maclean/web"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "maclean:", err)
		os.Exit(1)
	}
}

func run() error {
	port := flag.Int("port", 0, "port to listen on, 0 picks a free one")
	noOpen := flag.Bool("no-open", false, "do not open the browser")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: maclean [flags] [folder]\n\nScans the folder right away if one is given.\n\nFlags:")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 1 {
		flag.Usage()
		return errors.New("give at most one folder")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if home, err = scan.Canonical(home); err != nil {
		return err
	}
	start := home
	if flag.NArg() == 1 {
		if start, err = scan.Canonical(flag.Arg(0)); err != nil {
			return err
		}
	}

	// The variable lets "make dev" share a token with the Vite dev server.
	token := os.Getenv("MACLEAN_TOKEN")
	if token == "" {
		token = rand.Text()
	}
	srv := &http.Server{
		Handler: server.New(server.Config{
			Home:      home,
			StartPath: start,
			AutoScan:  flag.NArg() == 1,
			Token:     token,
			Assets:    web.Dist(),
			Remover:   remove.New(home),
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Loopback only: this server can delete files.
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	// Browsers do not send the part after # to any server.
	url := fmt.Sprintf("http://%s/#token=%s", ln.Addr(), token)
	fmt.Printf("maclean is running at %s\nPress Ctrl+C to stop.\n", url)
	if !*noOpen {
		if err := exec.Command("/usr/bin/open", url).Run(); err != nil {
			fmt.Fprintln(os.Stderr, "Could not open the browser. Open the link above yourself.")
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		stop() // A second Ctrl+C quits at once.
		// Waits for a deletion that is still running.
		return srv.Shutdown(context.Background())
	}
}
