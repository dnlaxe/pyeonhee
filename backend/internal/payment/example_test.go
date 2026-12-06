package payment_test

import (
	"context"
	"fmt"

	"github.com/dnlaxe/pyeonhee/backend/internal/payment"
)

func ExampleNew() {
	provider, err := payment.New(payment.Config{Provider: "mock"})
	if err != nil {
		panic(err)
	}

	err = provider.Confirm(context.Background(), payment.ConfirmRequest{
		PaymentKey: "mock_12345",
		OrderID:    "order_1",
		Amount:     5000,
	})
	fmt.Println(err == nil)
	// Output: true
}
