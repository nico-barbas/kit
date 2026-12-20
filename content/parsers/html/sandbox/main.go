package main

import (
	"fmt"
	"log"

	"github.com/nico-barbas/kit/content/parsers/html"
)

var source = "<h1>Test</h1><p>Hello world</p>"

func main() {
	nodes, err := html.Parse(source)

	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(nodes)
}
