package main

import (
	"fmt"

	"github.com/dop251/goja"
)

func main() {
	vm := goja.New()

	value, err := vm.RunString(`
		const a = 10;
		const b = 20;

		a + b;
	`)

	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println("Result:", value)
}
