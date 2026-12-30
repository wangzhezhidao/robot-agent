package pubsub

import "gofr.dev/pkg/gofr/datasource/pubsub"

var Publisher pubsub.Publisher

func Init(p pubsub.Publisher) {
	Publisher = p
}
