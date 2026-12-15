// Command embroidery-stitch-count-pricing-zari prices embroidery jobs and keeps
// the zari account of the karigars who work them.
//
// An embroidery unit quotes the same garment three different ways — per
// thousand stitches, per motif, per head-hour — and issues gold- and
// silver-wrapped zari thread to karigars by weight. Both halves of that end up
// in one figure: what a karigar is paid this week, after any material that did
// not come back.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, no portal.
//
// The one behaviour to know before using it: a return weighing that was never
// recorded makes the shortfall UNKNOWN, not total. The tool refuses to turn an
// unknown shortfall into a deduction, says so on the slip in those words, and
// leaves the karigar's dues alone until somebody has put the material on the
// scales.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./embroidery-stitch-count-pricing-zari-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("embroidery-stitch-count-pricing-zari: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Embroidery stitch-count pricing and zari karigar ledger")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  private   karigars' names and dues; owner-only, nothing is sent anywhere")
	out.Printf("  stop      Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
