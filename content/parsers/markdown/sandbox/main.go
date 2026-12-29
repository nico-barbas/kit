package main

import (
	"fmt"
	"log"

	"github.com/nico-barbas/kit/content/parsers/markdown"
)

const source = `> ah *hello* world
> > b
> c`

func main() {
	roots, err := markdown.Parse(source)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(roots)
}
