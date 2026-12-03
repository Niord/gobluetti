// The gobluetti-modbus command reads a BLUETTI power station once over its
// local Modbus TCP server, without the cloud. It only reads.
//
// Usage:
//
//	gobluetti-modbus models
//	gobluetti-modbus [-timeout d] [-pack n] [-fields a,b,...] <model> <host>
//
// models lists the supported model ids with the products they cover. <host>
// is the station's address, with an optional :port (502 by default). The read
// prints one "name: value unit" line per field, in register order; -fields
// limits it to the named fields, and -pack n reads battery pack n instead,
// where the model supports it. Serial numbers are not printed, so the output
// can be shared in a bug report. The read stops after -timeout (30s by
// default) or on Ctrl-C.
//
// Modbus TCP is off by default. Turn it on in the station's own web page
// (http://<host>, user admin): Settings → Modbus TCP, Enable on, port 502,
// Crypt Enable off. On an EP2000 it opens when VPP is enabled in the BLUETTI
// app.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Niord/gobluetti/modbus"
)

const usage = "usage: gobluetti-modbus models | [-timeout d] [-pack n] [-fields a,b,...] <model> <host>"

const refusedHint = "Modbus TCP may be off: turn it on in the station's web page (Settings → Modbus TCP, Enable on, port 502, Crypt Enable off)"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// command is one parsed invocation.
type command struct {
	models  bool
	model   string
	host    string
	pack    int
	fields  []string
	timeout time.Duration
}

// parse checks the arguments completely, so that a mistake never reaches the
// network.
func parse(args []string, stderr io.Writer) (command, error) {
	flags := flag.NewFlagSet("gobluetti-modbus", flag.ContinueOnError)
	flags.SetOutput(stderr)
	timeout := flags.Duration("timeout", 30*time.Second, "stop the read after `duration`")
	pack := flags.Int("pack", 0, "read battery pack `n` instead of the station")
	fields := flags.String("fields", "", "read only these comma-separated `names`")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(flags.Output(), usage) // stderr is the only place to report to
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return command{}, err
	}
	a := flags.Args()
	if len(a) == 1 && a[0] == "models" {
		return command{models: true}, nil
	}
	known := slices.ContainsFunc(modbus.Models(), func(m modbus.Model) bool { return len(a) == 2 && m.ID == a[0] })
	packSet := false
	flags.Visit(func(f *flag.Flag) { packSet = packSet || f.Name == "pack" })
	if len(a) != 2 || !known || *timeout <= 0 || packSet && *pack < 1 || *fields != "" && *pack != 0 {
		return command{}, errors.New(usage)
	}
	cmd := command{model: a[0], host: a[1], pack: *pack, timeout: *timeout}
	if *fields != "" {
		cmd.fields = strings.Split(*fields, ",")
	}
	return cmd, nil
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	cmd, err := parse(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	if cmd.models {
		var b strings.Builder
		for _, m := range modbus.Models() {
			fmt.Fprintf(&b, "%s\t%s\n", m.ID, strings.Join(m.Products, ", "))
		}
		_, err := io.WriteString(stdout, b.String())
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, cmd.timeout)
	defer cancel()
	conn, err := modbus.Dial(ctx, cmd.host, cmd.model)
	if errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("%w\n%s", err, refusedHint)
	}
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }() // the read's own result is what matters

	var rs []modbus.Reading
	if cmd.pack > 0 {
		rs, err = conn.Pack(ctx, cmd.pack)
	} else {
		rs, err = conn.Read(ctx, cmd.fields...)
	}
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, format(rs))
	return err
}

// format prints one line per reading, leaving serial numbers out.
func format(rs []modbus.Reading) string {
	var b strings.Builder
	for _, r := range rs {
		if strings.HasSuffix(r.Name, "serial") {
			continue
		}
		value := r.Text
		if value == "" {
			// Scaled values carry float noise (5572 × 0.1); six decimals is
			// finer than any register's scale.
			value = strconv.FormatFloat(math.Round(r.Value*1e6)/1e6, 'f', -1, 64)
		}
		if r.Unit != "" {
			value += " " + r.Unit
		}
		fmt.Fprintf(&b, "%s: %s\n", r.Name, value)
	}
	return b.String()
}
