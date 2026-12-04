package main

// version 是构建时经 -ldflags "-X main.version=..." 注入的产品版本，未注入时为 dev。
var version = "dev"
