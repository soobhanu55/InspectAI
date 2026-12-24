// Command bridge forwards camera frames from MQTT to the Redis stream the inspection workers read.
//
// It is a drop-in replacement for backend/streaming/mqtt_bridge.py with one difference in delivery: a frame is
// acknowledged to the MQTT broker only after Redis has stored it, and the MQTT session survives a restart. A Redis
// outage or a bridge restart therefore delays frames instead of losing them (up to the broker's queue limit).
package main

import (
	"context"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/redis/go-redis/v9"
)

const (
	topicFilter = "factory/+/+/frames"
	stream      = "inspectai:frames"
	group       = "inspectors"
	maxLen      = 10_000
	readyAddr   = ":9109" // opens once the subscription is active; the Kubernetes readiness probe connects to it
)

// readyPort keeps the listener reachable. Without a reference the garbage collector closes the socket minutes later,
// and Kubernetes then marks a working bridge as not ready.
var readyPort net.Listener

func openReadyPort(addr string) (err error) {
	readyPort, err = net.Listen("tcp", addr)
	return err
}

type bridge struct {
	ctx                 context.Context
	store               func(context.Context, frame) error
	retryDelay          time.Duration
	forwarded, rejected atomic.Int64
}

// onMessage blocks until the frame is stored, so frames keep their order and a Redis outage pushes back on MQTT.
func (b *bridge) onMessage(_ mqtt.Client, m mqtt.Message) {
	f, err := decodeFrame(m.Payload())
	if err != nil { // a bad publisher must not be able to stop the line: count it, drop it
		b.rejected.Add(1)
		slog.Warn("mqtt_message_rejected", "topic", m.Topic(), "reason", err)
		m.Ack()
		return
	}
	for {
		if err = b.store(b.ctx, f); err == nil {
			b.forwarded.Add(1)
			m.Ack()
			return
		}
		slog.Error("redis_publish_failed", "frame_id", f.ID, "error", err)
		select {
		case <-b.ctx.Done(): // not acknowledged: the broker sends it again after the restart
			return
		case <-time.After(b.retryDelay):
		}
	}
}

func redisStore(r *redis.Client) func(context.Context, frame) error {
	return func(ctx context.Context, f frame) error {
		return r.XAdd(ctx, &redis.XAddArgs{Stream: stream, MaxLen: maxLen, Values: f.streamValues()}).Err()
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func fatal(msg string, err error) {
	slog.Error(msg, "error", err)
	os.Exit(1)
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	ro, err := redis.ParseURL(env("REDIS_URL", "redis://localhost:6379/0"))
	if err != nil {
		fatal("bad REDIS_URL", err)
	}
	r := redis.NewClient(ro)
	defer r.Close()
	// Create the consumer group up front, as the Python bridge does. An existing group (BUSYGROUP) is fine.
	for {
		err := r.XGroupCreateMkStream(ctx, stream, group, "0").Err()
		if err == nil || redis.HasErrorPrefix(err, "BUSYGROUP") {
			break
		}
		slog.Warn("waiting_for_redis", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}

	u, err := url.Parse(env("MQTT_URL", "mqtt://localhost:1883"))
	if err != nil {
		fatal("bad MQTT_URL", err)
	}
	b := &bridge{ctx: ctx, store: redisStore(r), retryDelay: time.Second}
	o := mqtt.NewClientOptions().
		AddBroker("tcp://" + u.Host).
		SetClientID(env("MQTT_CLIENT_ID", "mqtt-bridge")).
		SetCleanSession(false).
		SetAutoAckDisabled(true).
		SetConnectRetry(true).
		SetMaxReconnectInterval(30 * time.Second).
		SetDefaultPublishHandler(b.onMessage) // frames queued while we were away can arrive before we subscribe
	if u.User != nil {
		pw, _ := u.User.Password()
		o.SetUsername(u.User.Username()).SetPassword(pw)
	}
	ready := sync.OnceFunc(func() {
		if err := openReadyPort(readyAddr); err != nil {
			slog.Error("ready_port_failed", "error", err)
		}
	})
	o.SetOnConnectHandler(func(c mqtt.Client) {
		t := c.Subscribe(topicFilter, 1, b.onMessage)
		t.Wait()
		slog.Info("mqtt_connected", "subscribe_error", t.Error())
		if t.Error() == nil {
			ready()
		}
	})
	c := mqtt.NewClient(o)
	c.Connect()
	<-ctx.Done()
	c.Disconnect(500)
	slog.Info("stopped", "forwarded", b.forwarded.Load(), "rejected", b.rejected.Load())
}
