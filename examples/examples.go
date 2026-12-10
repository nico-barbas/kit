package examples

import "embed"

var (
	//go:embed all:starter
	StarterTemplate embed.FS
)
