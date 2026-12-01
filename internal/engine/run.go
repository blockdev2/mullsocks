package engine

import (
	"context"
	"fmt"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"
)

func newContext() context.Context {
	// Same bootstrap as sing-box's own cmd/run.
	return include.Context(service.ContextWith(context.Background(), deprecated.NewStderrManager(log.StdLogger())))
}

// Check parses a generated config with sing-box's own parser.
func Check(raw []byte) error {
	_, err := json.UnmarshalExtendedContext[option.Options](newContext(), raw)
	return err
}

// Run starts sing-box with raw config, calls ready once the TUN is up, and
// blocks until ctx is cancelled. Close() tears down routes and WFP filters.
func Run(ctx context.Context, raw []byte, ready func()) error {
	bctx := newContext()
	opts, err := json.UnmarshalExtendedContext[option.Options](bctx, raw)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	bctx, cancel := context.WithCancel(service.ExtendContext(bctx))
	defer cancel()
	inst, err := box.New(box.Options{Context: bctx, Options: opts})
	if err != nil {
		return fmt.Errorf("create engine: %w", err)
	}
	if err := inst.Start(); err != nil {
		inst.Close()
		return fmt.Errorf("start engine: %w", err)
	}
	ready()
	<-ctx.Done()
	return inst.Close()
}
