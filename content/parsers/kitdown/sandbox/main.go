package main

import (
	"fmt"
	"log"

	"github.com/nico-barbas/kit/content/parsers/kitdown"
)

const source = `# hello world`

func main() {
	roots, err := kitdown.Parse(source)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(roots)
}
