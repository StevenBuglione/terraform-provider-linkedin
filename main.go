package main

import (
	"context"
	"flag"
	"log"

	"github.com/StevenBuglione/terraform-provider-linkedin/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
)

var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with debugger support")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/StevenBuglione/linkedin",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err.Error())
	}
}
