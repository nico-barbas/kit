This is a small work-in-progress CLI for using the `kit` library with ease. It covers most of the day-to-day use.

It is not required to use `kit-cly` to use `kit`. Most of what it does can be done manually, but it is strongly advised to do so. If you only use one of the tools exposed by the `kit-cli`, please use `fetchjs`.

The philosophy behind all those tool, like the rest of `kit` is "small, optional and unintrusive"

## Getting started

The library requires Go 1.26+

## Install kit-cli

``` sh
go install github.com/nico-barbas/kit/cmd/kit-cli@latest
```

This puts `kit-cli` in your `$GOPATH/bin` or `GOBIN` which needs to be in your `PATH`.
It is only needed to create projects

Inside a project, run: `go tool kit-cli [tool] [args]`


# Tools

## New
Very small tool that automate new project creation and remove much of the boilerplate. It simply copies `examples/starter` and setup the go module. After that you are ready to go!

To use it after installing, run:

``` sh
go run kit-cli new [path-to-project-dir] [project-module-name]
cd [path-to-project-dir] && go mod tidy
```

Without installing, use: 

```sh
go run github.com/nico-barbas/kit/cmd/kit-cli@latest new [path-to-project-dir] [project-module-name]`
cd [path-to-project-dir] && go mod tidy
```

## FetchJS

It is what project set up with the cli use for managing JS dependencies without having to bring the entire Node toolchain. You can, of course, if you desire, use any other toolchain to handle those dependencies.

To use it inside your project, run:
`go run kit-cli fetchjs [path-to-lockfile]`

