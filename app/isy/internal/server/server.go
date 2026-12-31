// Package server wires Atreus HTTP and gRPC servers for app/isy.
package server

import "github.com/google/wire"

// ProviderSet is the Wire provider set for the server layer.
var ProviderSet = wire.NewSet(NewHTTPServer, NewGRPCServer)
