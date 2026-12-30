// Package service embeds the Tourian robot platform in the agent CLI.
package apis

import (
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/vlumi/tourian/config"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/episode"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/episode/lerobot"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/episode/mcap"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/hub"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/motherbrain"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/motherbrain/policy"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/motherbrain/script"
	"gofr.dev/pkg/gofr"
)

// The simulator observes at this rate, which becomes the dataset's frame rate.
const observationsPerSecond = 20

type options struct {
	addr       string
	data       string
	dataset    string
	policyURLs []string
	origins    string
}

func NewCommand() *cobra.Command {
	opts := options{
		addr:    ":8080",
		data:    "data",
		dataset: "tourian",
	}
	cmd := &cobra.Command{
		Use:   "capture",
		Short: "Run the Tourian robot capture platform",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return run(opts)
		},
	}

	flags := cmd.PersistentFlags()
	flags.StringVar(&opts.addr, "addr", opts.addr, "HTTP listen address (GoFr binds all interfaces on this port)")
	flags.StringVar(&opts.data, "data", opts.data, "directory for recordings, configuration, and TLS files")
	flags.StringArrayVar(&opts.policyURLs, "policy", nil, "policy or script server URL; may be repeated")
	flags.StringVar(&opts.origins, "origins", "", "additional browser origins allowed, comma-separated")

	return cmd
}

func run(opts options) error {
	httpPort, err := addressPort(opts.addr)
	if err != nil {
		return fmt.Errorf("invalid --addr: %w", err)
	}
	h := hub.New()
	if opts.origins != "" {
		h.Origins = strings.Split(opts.origins, ",")
	}

	episodes := filepath.Join(opts.data, "episodes")
	sinks := []episode.Sink{episode.NewJSONL(episodes)}
	if opts.dataset != "" {
		sinks = append(sinks, lerobot.New(filepath.Join(opts.data, "lerobot", opts.dataset), observationsPerSecond))
		sinks = append(sinks, mcap.New(filepath.Join(opts.data, "mcap")))
	}

	configs := config.NewStore(filepath.Join(opts.data, "config"), time.Now)
	recorder := episode.NewRecorder(h, time.Now, sinks...).WithConfigs(configs)
	h.AddTap(recorder.Tap)
	recorded := make(chan struct{})

	controllers := []motherbrain.Controller{script.Square{}}
	for _, u := range opts.policyURLs {
		controllers = append(controllers, policy.New(u))
	}
	arbiter := motherbrain.NewArbiter(h, time.Now, controllers...)
	h.AddTap(arbiter.Tap)
	h.Admit = arbiter.Admit

	handler := newHandler(h, episodes, configs)
	for key, value := range map[string]string{
		"HTTP_PORT":      strconv.Itoa(httpPort),
		"GOFR_TELEMETRY": "false",
		"METRICS_PORT":   "0",
	} {
		if err := setEnvironment(key, value); err != nil {
			return err
		}
	}

	app := gofr.New()
	app.UseMiddleware(tourianMiddleware(handler))

	registerRobotRoutes(app, h)
	mock := registerMockRoutes(app, opts.data)

	app.OnStart(func(gofrCtx *gofr.Context) error {
		ctx := gofrCtx.Context
		go func() {
			defer close(recorded)
			recorder.Run(ctx)
		}()
		go arbiter.Run(ctx)

		log.Printf("tourian listening on %s; the console at http://localhost:%s, phones at %s", opts.addr, port(opts.addr, "8080"), h.LANURL)
		log.Printf("mock backend on %s%s; %s", h.LANURL, "/api/v1", mock.describe())
		return nil
	})
	app.Run()
	// An episode under way is closed on the way out, which can take a while with a video to encode.
	select {
	case <-recorded:
	case <-time.After(30 * time.Second):
		log.Printf("tourian: giving up on closing the episodes")
	}
	return nil
}

func setEnvironment(key, value string) error {
	if err := os.Setenv(key, value); err != nil {
		return fmt.Errorf("set %s: %w", key, err)
	}
	return nil
}

func addressPort(addr string) (int, error) {
	_, rawPort, err := net.SplitHostPort(addr)
	if err != nil {
		return 0, err
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("port must be between 1 and 65535")
	}
	return port, nil
}

// Where a phone reaches the platform on the local network: over http, where a first visit needs no trust, and over https where it serves one.

func port(addr, fallback string) string {
	if _, p, err := net.SplitHostPort(addr); err == nil && p != "" {
		return p
	}
	return fallback
}
