package packages_test

import (
	"fmt"
	"log"

	"github.com/hasankaradmir/karga-sdk/packages"
)

// Render a package as karga-server does, without a server: what `karga template` prints.
func ExampleRender() {
	p, err := packages.Load("../examples/redis")
	if err != nil {
		log.Fatal(err)
	}
	m, err := packages.Render(p, packages.Options{ReleaseName: "cache",
		Values: packages.ValueSources{Sets: packages.Sets("image.tag=7.4")}})
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range m.Resources() {
		fmt.Println(r.Kind, r.Metadata.Name)
	}
	// Output:
	// Config redis-config
	// Network redis-network
	// Service redis
	// Volume redis-data
	// Workload redis
}
