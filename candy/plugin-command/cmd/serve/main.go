// Command serve runs the plugin as a process of its own, on the descriptors core hands it (D-PROTO-2).
package main

import (
	command "github.com/opencharly/plugin-command/candy/plugin-command"
	"github.com/opencharly/spec/transport"
)

func main() { transport.Main(command.NewServer(), command.CLIMain) }
