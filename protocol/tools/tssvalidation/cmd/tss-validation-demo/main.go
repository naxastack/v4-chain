package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	validation "naxa.local/tssvalidation"
)

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) > 1 && os.Args[1] == "regtest" {
		return runRegtestWith(ctx, os.Args[2:], os.Stdout, os.Stderr, validation.RunRegtest)
	}
	return runWith(ctx, os.Args[1:], os.Stdout, os.Stderr, validation.RunOffline)
}
func runWith(parent context.Context, args []string, stdout, stderr io.Writer, execute func(context.Context) (validation.OfflineReport, error)) int {
	if len(args) < 1 || args[0] != "offline" {
		fmt.Fprintln(stderr, "usage: tss-validation-demo offline [--report NEW_PATH]")
		return 2
	}
	flags := flag.NewFlagSet("offline", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("report", "", "new public JSON report path")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		return 2
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	report, e := execute(ctx)
	if e != nil {
		if ctx.Err() != nil || errors.Is(e, validation.ErrResourceBudget) {
			fmt.Fprintln(stderr, "cancelled, timed out or resource budget exceeded")
			return 5
		}
		fmt.Fprintln(stderr, "offline validation failed; no report published")
		return 3
	}
	output := stdout
	if *path != "" {
		f, e := os.OpenFile(*path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			fmt.Fprintln(stderr, "report path must be new and writable")
			return 2
		}
		defer f.Close()
		output = f
	}
	enc := json.NewEncoder(output)
	enc.SetIndent("", "  ")
	if enc.Encode(report) != nil {
		return 2
	}
	return 0
}
func main() { os.Exit(run()) }
