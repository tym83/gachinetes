//go:build !js

package main

import (
	"bufio"
	"fmt"
	"os"
)

// main answers requests line by line, for trying the engine without a browser.
func main() {
	l := &labs{}
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		out, err := l.answer(in.Text())
		if err != nil {
			out = err.Error()
		}
		fmt.Fprintln(os.Stdout, out)
	}
}
