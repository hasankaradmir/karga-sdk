package resource_test

import (
	"fmt"
	"log"

	"github.com/hasankaradmir/karga-sdk/resource"
)

// Decode checks a resource document as a package renders it; Spec has the kind's type.
func ExampleDecode() {
	r, err := resource.Decode([]byte(`apiVersion: karga.io/v1alpha1
kind: Workload
metadata: {name: web}
spec: {image: nginx:1.27, ports: [{name: http, containerPort: 80}]}
`))
	if err != nil {
		log.Fatal(err)
	}
	w := r.Spec.(*resource.WorkloadSpec)
	fmt.Println(r.Kind, r.Metadata.Name, w.Image, w.Ports[0].Protocol)
	// Output: Workload web nginx:1.27 tcp
}
