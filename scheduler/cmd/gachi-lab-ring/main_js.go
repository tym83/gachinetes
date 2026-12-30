//go:build js

package main

import "syscall/js"

// main offers gachinetesRing(request) to the page: JSON in, JSON out, or an
// Error.
func main() {

	js.Global().Set("gachinetesRing", js.FuncOf(func(_ js.Value, args []js.Value) any {
		out, err := reply(args[0].String())
		if err != nil {
			return js.Global().Get("Error").New(err.Error())
		}
		return out
	}))
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("gachinetes-ring-ready"))
	select {}
}
