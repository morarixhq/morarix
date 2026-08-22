package checkers

import (
	"context"
	"fmt"
	"time"

	kafka "github.com/segmentio/kafka-go"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// healthCheckTopic is a Morarix-internal, throwaway topic used purely to
// prove the broker can accept a produce and serve it back on consume —
// never anything the target service's own topics would use.
const healthCheckTopic = "_morarix_healthcheck"

// KafkaChecker implements a produce+consume round trip against a
// throwaway topic — proves the broker is actually accepting traffic, not
// just that its port is open.
type KafkaChecker struct{}

func (c *KafkaChecker) Type() graph.DependencyType { return graph.TypeKafka }

func (c *KafkaChecker) Check(ctx context.Context, b provisioning.Binding, pollInterval time.Duration) (graph.Health, error) {
	addr := fmt.Sprintf("%s:%d", b.Host, b.HostPort)

	return pollUntilHealthy(ctx, pollInterval, func(ctx context.Context) error {
		conn, err := kafka.DialContext(ctx, "tcp", addr)
		if err != nil {
			return fmt.Errorf("dialing broker: %w", err)
		}
		defer conn.Close()

		partitionConn, err := kafka.DialLeader(ctx, "tcp", addr, healthCheckTopic, 0)
		if err != nil {
			return fmt.Errorf("dialing partition leader (topic auto-create pending?): %w", err)
		}
		defer partitionConn.Close()

		payload := []byte(fmt.Sprintf("morarix-healthcheck-%d", time.Now().UnixNano()))
		if _, err := partitionConn.WriteMessages(kafka.Message{Value: payload}); err != nil {
			return fmt.Errorf("producing: %w", err)
		}

		partitionConn.SetReadDeadline(time.Now().Add(5 * time.Second))
		batch := partitionConn.ReadBatch(1, 1<<20)
		defer batch.Close()
		buf := make([]byte, len(payload))
		if _, err := batch.Read(buf); err != nil {
			return fmt.Errorf("consuming: %w", err)
		}
		return nil
	})
}
