package checkers

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// RedisChecker implements a PING check via a hand-rolled RESP client —
// PING/PONG is simple enough that pulling in a full Redis client library
// isn't worth it.
type RedisChecker struct{}

func (c *RedisChecker) Type() graph.DependencyType { return graph.TypeRedis }

func (c *RedisChecker) Check(ctx context.Context, b provisioning.Binding, pollInterval time.Duration) (graph.Health, error) {
	addr := fmt.Sprintf("%s:%d", b.Host, b.HostPort)

	return pollUntilHealthy(ctx, pollInterval, func(ctx context.Context) error {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", addr)
		if err != nil {
			return err
		}
		defer conn.Close()
		if deadline, ok := ctx.Deadline(); ok {
			conn.SetDeadline(deadline)
		} else {
			conn.SetDeadline(time.Now().Add(5 * time.Second))
		}

		r := bufio.NewReader(conn)

		if password := b.Credentials["password"]; password != "" {
			if err := respCommand(conn, r, "AUTH", password); err != nil {
				return fmt.Errorf("redis AUTH: %w", err)
			}
		}
		return respCommand(conn, r, "PING")
	})
}

// respCommand sends a RESP array command and expects a "+OK" or "+PONG"
// simple-string reply.
func respCommand(conn net.Conn, r *bufio.Reader, args ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := conn.Write([]byte(b.String())); err != nil {
		return err
	}
	line, err := r.ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "+") {
		return fmt.Errorf("unexpected reply: %s", strings.TrimSpace(line))
	}
	return nil
}
