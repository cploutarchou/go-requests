package examples

import (
	"context"

	requests "github.com/cploutarchou/go-requests"
)

// session is for all requests. You can use it from many goroutines.
var session = requests.NewSession(
	requests.WithHeader("Accept", "application/json"),
	requests.WithHeader("User-Agent", "go-requests"),
	requests.WithRetry(requests.RetryPolicy{MaxRetries: 3}),
)

func findPetsByTagWithSession(ctx context.Context, tag string) (PetsTags, error) {
	res, err := session.Get(ctx, baseURL+"/pet/findByTags", requests.WithParam("tags", tag))
	if err != nil {
		return nil, err
	}
	if err := res.RaiseForStatus(); err != nil {
		return nil, err
	}
	var pets PetsTags
	if err := res.JSON(&pets); err != nil {
		return nil, err
	}
	return pets, nil
}

func placePetOrderWithSession(ctx context.Context, item Order) (*Order, error) {
	res, err := session.Post(ctx, baseURL+"/store/order", requests.WithJSON(item))
	if err != nil {
		return nil, err
	}
	if err := res.RaiseForStatus(); err != nil {
		return nil, err
	}
	var order Order
	if err := res.JSON(&order); err != nil {
		return nil, err
	}
	return &order, nil
}
