package photo_test

import (
	"fmt"

	"github.com/dnlaxe/pyeonhee/backend/internal/photo"
)

func ExampleSpec_Validate() {
	spec := photo.Spec{
		ContentType:   "image/webp",
		ContentLength: 1024,
	}
	ext, msg := spec.Validate()
	fmt.Println(ext, msg == "")
	// Output: webp true
}
