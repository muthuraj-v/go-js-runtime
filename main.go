package main

import (
	"fmt"

	"go-js-runtime/engine"
)

func main() {
	js := engine.New()

	res, err := js.Run(`
		const a = 10;
		const b = 20;
		console.log(a+b);
	`, "<eval>")

	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Print(res.Output)
	if res.Value != "" {
		fmt.Println("Result:", res.Value)
	}
}