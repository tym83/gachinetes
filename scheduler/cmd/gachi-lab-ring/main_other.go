//go:build !js

package main

import (
	"fmt"
	"io"
	"os"
)

// main answers one request, for trying the engine without a browser.
func main() {
	in, err := io.ReadAll(os.Stdin)
	if err == nil {
		var out string
		if out, err = reply(string(in)); err == nil {
			fmt.Println(out)
			return
		}
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
