package botcheck_test

import (
	"context"
	"fmt"

	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
)

func ExampleNew() {
	checker, err := botcheck.New(botcheck.Config{
		Provider:     "mock",
		MockPassword: "open-sesame",
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(checker.Verify(context.Background(), "open-sesame") == nil)
	// Output: true
}
