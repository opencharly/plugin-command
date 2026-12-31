// Command serve runs the plugin as a process of its own, on the descriptors core hands it.
package main

import (
	command "github.com/opencharly/plugin-command"
	"github.com/opencharly/spec/transport"
)

func main() { transport.Serve(command.NewServer()) }
