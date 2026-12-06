package mail_test

import (
	"fmt"

	"github.com/dnlaxe/pyeonhee/backend/internal/mail"
)

func ExampleNew() {
	sender, err := mail.New(mail.Config{})
	if err != nil {
		panic(err)
	}

	_, isNop := sender.(mail.Nop)
	fmt.Println(isNop)
	// Output: true
}
