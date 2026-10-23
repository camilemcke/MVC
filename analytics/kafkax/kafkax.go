
package kafkax

import (
    "context"
    "errors"
    "log"
    "time"

    "github.com/segmentio/kafka-go"
)

type Handler func(ctx context.Context, msg kafka.Message) error

func Consume(ctx context.Context, brokers []string, topic, groupID string, handle Handler) error {
    reader := kafka.NewReader(kafka.ReaderConfig{
        Brokers:     brokers,
        Topic:       topic,
        GroupID:     groupID,
        StartOffset: kafka.FirstOffset,
        MinBytes:    1,
        MaxBytes:    10e6,
    })
    defer reader.Close()

    for {
        msg, err := reader.FetchMessage(ctx)
        if err != nil {
            if errors.Is(err, context.Canceled) {
                return nil
            }
            return err
        }

        if err := processWithRetry(ctx, handle, msg, 3); err != nil {
            log.Printf("Error processing message: %v", err)
        }

        if err := reader.CommitMessages(ctx, msg); err != nil {
            return err
        }
    }
}

func processWithRetry(ctx context.Context, h Handler, msg kafka.Message, attempts int) error {
    var err error

    for i := 1; i <= attempts; i++ {
        if err = h(ctx, msg); err == nil {
            return nil
        }

        log.Printf("Attempt %d/%d failed: %v", i, attempts, err)

        select {
        case <-ctx.Done():
            return ctx.Err()
        case <-time.After(time.Duration(i) * 500 * time.Millisecond):
        }
    }

    return err
}
