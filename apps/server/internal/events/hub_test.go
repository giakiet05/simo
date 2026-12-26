package events

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestHubMergesChangesAndIsolatesUsers(t *testing.T) {
	hub := NewHub()
	mine, other := uuid.New(), uuid.New()
	first, second := hub.Subscribe(mine), hub.Subscribe(other)
	defer second.Close()
	hub.Publish(mine, "wallets", "transactions")
	hub.Publish(mine, "transactions")
	<-first.Ready()
	assert.Equal(t, []string{"transactions", "wallets"}, first.Take())
	assert.Empty(t, second.Take())
	first.Close()
	hub.Publish(mine, "wallets")
	assert.NotContains(t, hub.subscribers, mine)
}
