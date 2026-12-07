// Command terraform-provider-edge serves the Takoform Edge Forms 1.0.0
// (edge.forms.takoform.com) OpenTofu/Terraform provider plugin over Protocol 6.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/takos-inc/terraform-provider-edge/internal/provider"
)

// version is overridden at build time with -ldflags "-X main.version=<v>".
var version = "dev"

func main() {
	var debug bool
	var showVersion bool
	flag.BoolVar(&debug, "debug", false, "run the provider with support for debuggers like delve")
	flag.BoolVar(&showVersion, "version", false, "print the embedded provider version and exit")
	flag.Parse()
	if showVersion {
		fmt.Println(version)
		return
	}

	opts := providerserver.ServeOpts{
		Address: "registry.terraform.io/takos-inc/edge",
		Debug:   debug,
	}

	if err := providerserver.Serve(context.Background(), provider.New(version), opts); err != nil {
		log.Fatal(err.Error())
	}
}
