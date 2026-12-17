package source

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/kelos-dev/agora"
)

// AgoraSource watches a dedicated mailbox for deliveries from trusted handles.
type AgoraSource struct {
	client         *agora.Client
	allowedSenders []string
}

func NewAgoraSource(client *agora.Client, allowedSenders []string) (*AgoraSource, error) {
	if client == nil || len(allowedSenders) == 0 {
		return nil, errors.New("Agora requires a client and at least one allowed sender")
	}
	return &AgoraSource{client: client, allowedSenders: allowedSenders}, nil
}

// AgoraDelivery keeps the mailbox credential and lease out of template variables.
type AgoraDelivery struct {
	delivery agora.Delivery
	client   *agora.Client
}

// Discover leaves untrusted messages and work beyond the spawner's limits unclaimed.
func (s *AgoraSource) Discover(ctx context.Context) ([]WorkItem, error) {
	const pageSize = 50
	var items []WorkItem
	var after int64
	for {
		page, err := s.client.Inbox(ctx, after, pageSize)
		if err != nil {
			return nil, err
		}
		for _, d := range page {
			msg := d.Message
			if d.LeaseExpiresAt != nil || !slices.Contains(s.allowedSenders, msg.Sender) {
				continue
			}
			items = append(items, WorkItem{
				ID:    d.ID,
				Kind:  "Agora",
				Title: "Agora message from " + msg.Sender + ": " + msg.Body,
				Body:  msg.Body,
				Agora: &AgoraDelivery{delivery: d, client: s.client},
			})
		}
		if len(page) < pageSize {
			return items, nil
		}
		after = page[len(page)-1].Message.Sequence
	}
}

// Accept leases a delivery and acknowledges it only after store succeeds.
// Pass nil when the Task for this delivery is already stored. A delivery
// claimed by another receiver is skipped.
func (d *AgoraDelivery) Accept(ctx context.Context, store func() error) error {
	lease, err := d.client.Receive(ctx, agora.ReceiveRequest{DeliveryID: d.delivery.ID})
	if err != nil || lease == nil {
		return err
	}
	if lease.ID != d.delivery.ID || lease.Message.ID != d.delivery.Message.ID || lease.Token == "" {
		return fmt.Errorf("invalid lease for Agora delivery %s", d.delivery.ID)
	}
	if store != nil {
		if err := store(); err != nil {
			return err
		}
	}
	return d.client.Ack(ctx, lease.ID, lease.Token)
}
