package main

import (
	"fmt"
	"js-runtime/engine"
)

func main() {
	js := engine.New()

	result, err := js.Run(`
		const a = 10;
		const b = 20;
		console.log(a+b);
	`)

	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println("Result:", result)
}
