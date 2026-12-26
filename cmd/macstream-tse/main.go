// Command macstream-tse exports recorded data without starting a vehicle session.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"macstream/internal/tse"
)

func export(in io.Reader, out io.Writer) error {
	e, err := tse.Read(in)
	if err != nil {
		return err
	}
	if len(e.Captures) == 0 && len(e.Health) == 0 {
		return fmt.Errorf("event has no supported recordings or Health Checks")
	}
	return json.NewEncoder(out).Encode(e)
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: macstream-tse FILE.tse | -")
		os.Exit(2)
	}
	f := os.Stdin
	if os.Args[1] != "-" {
		var err error
		f, err = os.Open(os.Args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer f.Close()
	}
	if err := export(f, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
